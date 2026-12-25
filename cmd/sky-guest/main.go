//go:build linux

// Command sky-guest adalah init (PID 1) di dalam microVM.
//
// Tahap 1 (dijalankan kernel sebagai init=/sbin/sky-guest):
//
//	rootfs /dev/vda read-only + scratch /dev/vdb -> overlayfs -> pivot_root
//
// Tahap 2 (di root overlay): mount sistem, jaringan, dockerd milik VM, ambil JIT
// config lewat vsock, jalankan runner sebagai user "runner", lalu reboot.
// Firecracker keluar saat guest reboot (boot arg reboot=k), dan agent di host
// menghapus semua sumber daya VM.
package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	jitPort   = 7000 // sama dengan vm.JITPort di agent
	hostCID   = 2    // VMADDR_CID_HOST
	runnerUID = 1001
	runnerGID = 1001
	runnerDir = "/opt/actions-runner" // di luar home, supaya tidak terlihat di sandbox
	// Folder kerja job tetap di lokasi lama: isi actions/cache disimpan relatif terhadapnya.
	workDir = "/home/runner/actions-runner/_work"
	jobHook = "/opt/sky-runner/job-started.sh"
)

func logf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "sky-guest: "+format+"\n", a...)
}

// fatal: tidak ada gunanya VM hidup tanpa runner. Reboot supaya Firecracker keluar
// dan agent membersihkan; job akan dilaporkan gagal oleh controller.
func fatal(format string, a ...any) {
	logf("FATAL: "+format, a...)
	shutdown()
}

func shutdown() {
	unix.Sync()
	_ = unix.Reboot(unix.LINUX_REBOOT_CMD_RESTART)
	select {} // PID 1 tidak boleh keluar (kernel panic)
}

func mount(src, target, fstype string, flags uintptr, data string) {
	if err := os.MkdirAll(target, 0o755); err != nil {
		fatal("mkdir %s: %v", target, err)
	}
	if err := unix.Mount(src, target, fstype, flags, data); err != nil && !(fstype == "devtmpfs" && err == unix.EBUSY) { // kernel dengan DEVTMPFS_MOUNT sudah memasangnya
		fatal("mount %s -> %s (%s): %v", src, target, fstype, err)
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "stage2" {
		stage2()
		return
	}
	if isEmulator() {
		emulate()
		return
	}
	stage1()
}

// stage1 membuat root writable sementara di atas rootfs read-only.
// Semua perubahan job (apt install, file build) masuk ke scratch disk VM ini.
func stage1() {
	mount("proc", "/proc", "proc", 0, "")
	mount("devtmpfs", "/dev", "devtmpfs", 0, "")
	mount("/dev/vdb", "/scratch", "ext4", unix.MS_NOATIME, "")
	// Rootfs dipasang lagi (read-only) sebagai lower layer yang bersih dari mount lain.
	mount("/dev/vda", "/lower", "ext4", unix.MS_RDONLY, "")
	for _, d := range []string{"/scratch/upper", "/scratch/work", "/scratch/docker"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fatal("mkdir %s: %v", d, err)
		}
	}
	mount("overlay", "/newroot", "overlay", 0, "lowerdir=/lower,upperdir=/scratch/upper,workdir=/scratch/work")
	// Docker overlay2 tidak bisa di atas overlayfs: data-root langsung di ext4 scratch.
	mount("/scratch/docker", "/newroot/var/lib/docker", "", unix.MS_BIND, "")

	if err := os.MkdirAll("/newroot/oldroot", 0o700); err != nil {
		fatal("mkdir oldroot: %v", err)
	}
	if err := unix.PivotRoot("/newroot", "/newroot/oldroot"); err != nil {
		fatal("pivot_root: %v", err)
	}
	if err := os.Chdir("/"); err != nil {
		fatal("chdir: %v", err)
	}
	_ = unix.Unmount("/oldroot", unix.MNT_DETACH)
	_ = os.Remove("/oldroot")
	if err := unix.Exec("/sbin/sky-guest", []string{"/sbin/sky-guest", "stage2"}, os.Environ()); err != nil {
		fatal("exec stage2: %v", err)
	}
}

func stage2() {
	mount("proc", "/proc", "proc", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "")
	mount("sysfs", "/sys", "sysfs", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "")
	mount("devtmpfs", "/dev", "devtmpfs", unix.MS_NOSUID, "")
	mount("devpts", "/dev/pts", "devpts", unix.MS_NOSUID|unix.MS_NOEXEC, "gid=5,mode=620,ptmxmode=666")
	mount("tmpfs", "/dev/shm", "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=1777")
	mount("tmpfs", "/run", "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=755")
	mount("tmpfs", "/tmp", "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=1777")
	mount("cgroup2", "/sys/fs/cgroup", "cgroup2", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "")
	_ = os.Symlink("/proc/self/fd", "/dev/fd")
	_ = unix.Sethostname([]byte("sky-runner"))
	// Nama host harus resolve, kalau tidak setiap sudo menunggu dan mengeluh.
	if !cmdlineFlag(sandboxFlag) { // sandbox menulis miliknya sendiri, sekali
		_ = os.WriteFile("/etc/hosts", []byte("127.0.0.1 localhost sky-runner\n::1 localhost\n"), 0o644)
	}

	r := newReaper()
	go r.loop()

	network(r)
	emulated := cmdlineFlag(emulatedFlag)
	dockerWait := 20 * time.Second
	if emulated {
		dockerWait = 3 * time.Minute
	}
	allowFork := cmdlineFlag("sky.allow_fork=1")

	dockerd := exec.Command("/usr/bin/dockerd")
	// PID 1 tidak punya PATH; dockerd mencari docker-proxy dan iptables lewat PATH.
	dockerd.Env = append(os.Environ(), "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	if lf := logFile("/var/log/dockerd.log"); lf != nil {
		dockerd.Stdout, dockerd.Stderr = lf, lf
	}
	if dexit, err := r.start(dockerd); err != nil {
		logf("dockerd tidak bisa dijalankan: %v (job tanpa Docker tetap jalan)", err)
	} else if !waitDocker(dexit, dockerWait) {
		// Jangan menahan runner: job tanpa Docker tetap jalan. Log dockerd ke konsol untuk diagnosis.
		b, _ := os.ReadFile("/var/log/dockerd.log")
		if len(b) > 1500 {
			b = b[len(b)-1500:]
		}
		logf("docker tidak siap; log dockerd:\n%s", b)
	}
	_ = os.Chown("/var/run/docker.sock", 0, dockerGID())

	if cmdlineFlag(sandboxFlag) {
		sandbox(r) // tidak pernah kembali; host yang mematikan VM
	}

	var cfg string
	var err error
	if emulated {
		// Tidak ada vsock ke host dari dalam emulasi; microVM pembungkus menaruhnya di disk ini.
		var b []byte
		b, err = os.ReadFile(jitDisk)
		cfg = strings.TrimSpace(string(b))
	} else {
		cfg, err = fetchJIT(60 * time.Second)
	}
	if err != nil {
		fatal("ambil JIT config: %v", err)
	}
	logf("JIT config diterima, menjalankan runner")
	args := []string{runnerDir + "/run.sh", "--jitconfig"}
	dir := runnerDir
	extra := []string{"ACTIONS_RUNNER_HOOK_JOB_STARTED=" + jobHook, "SKY_ALLOW_FORK=" + map[bool]string{true: "1", false: "0"}[allowFork]}
	if isForge(cfg) {
		var files map[string]any
		if args, extra, files, err = forgeRunner(cfg); err == nil {
			err = writeForgeFiles(files)
		}
		if err != nil {
			fatal("siapkan runner: %v", err)
		}
		dir = "/home/runner"
	} else if c, err := withWorkDir(cfg, workDir); err == nil {
		args = append(args, c)
	} else {
		args = append(args, cfg)
		logf("folder kerja tidak bisa diatur, memakai bawaan runner: %v", err) // jangan cetak cfg: berisi kredensial
	}

	env := []string{
		"HOME=/home/runner", "USER=runner", "LANG=C.UTF-8",
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(env, extra...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{
		Uid: runnerUID, Gid: runnerGID, Groups: []uint32{uint32(dockerGID())},
	}}
	done, err := r.start(cmd)
	if err != nil {
		fatal("start runner: %v", err)
	}
	status := <-done
	logf("runner selesai (exit %d), mematikan VM", status.ExitStatus())
	shutdown()
}

// network: kernel sudah mengatur eth0 lewat boot arg ip=; sisanya lo dan DNS.
func network(r *reaper) {
	if done, err := r.start(exec.Command("/usr/sbin/ip", "link", "set", "lo", "up")); err == nil {
		<-done
	}
	// /proc/net/pnp berisi "nameserver x.x.x.x" dari boot arg ip=.
	if b, err := os.ReadFile("/proc/net/pnp"); err == nil {
		var out strings.Builder
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "nameserver ") && !strings.HasSuffix(sc.Text(), " 0.0.0.0") {
				out.WriteString(sc.Text() + "\n")
			}
		}
		_ = os.Remove("/etc/resolv.conf") // bisa berupa symlink systemd-resolved di image
		_ = os.WriteFile("/etc/resolv.conf", []byte(out.String()), 0o644)
	}
}

func cmdlineFlag(flag string) bool {
	b, _ := os.ReadFile("/proc/cmdline")
	for _, f := range strings.Fields(string(b)) {
		if f == flag {
			return true
		}
	}
	return false
}

func dockerGID() int {
	f, err := os.Open("/etc/group")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), ":")
		if len(p) >= 3 && p[0] == "docker" {
			var gid int
			fmt.Sscan(p[2], &gid)
			return gid
		}
	}
	return 0
}

// withWorkDir mengganti WorkFolder di JIT config: base64(JSON nama file -> base64 isi file).
func withWorkDir(cfg, dir string) (string, error) {
	files := map[string]string{}
	settings := map[string]json.RawMessage{}
	b, err := base64.StdEncoding.DecodeString(cfg)
	if err == nil {
		err = json.Unmarshal(b, &files)
	}
	if err == nil {
		b, err = base64.StdEncoding.DecodeString(files[".runner"])
	}
	if err == nil {
		err = json.Unmarshal(b, &settings)
	}
	if err != nil {
		return "", fmt.Errorf("format JIT config tidak dikenal")
	}
	for k := range settings {
		if strings.EqualFold(k, "WorkFolder") {
			delete(settings, k)
		}
	}
	settings["WorkFolder"], _ = json.Marshal(dir)
	b, _ = json.Marshal(settings)
	files[".runner"] = base64.StdEncoding.EncodeToString(b)
	b, _ = json.Marshal(files)
	return base64.StdEncoding.EncodeToString(b), nil
}

// fetchJIT menyambung ke host lewat vsock; agent mengirim config lalu menutup koneksi.
func fetchJIT(timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		cfg, err := readVsock()
		if err == nil && cfg != "" {
			return cfg, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("timeout: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func readVsock() (string, error) {
	fd, err := unix.Socket(unix.AF_VSOCK, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return "", err
	}
	f := os.NewFile(uintptr(fd), "vsock")
	defer f.Close()
	if err := unix.Connect(fd, &unix.SockaddrVM{CID: hostCID, Port: jitPort}); err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// waitDocker menunggu docker.sock; berhenti lebih awal bila dockerd sudah mati.
func waitDocker(exited <-chan unix.WaitStatus, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, err := os.Stat("/var/run/docker.sock"); err == nil {
			return true
		}
		select {
		case <-exited:
			return false
		case <-time.After(200 * time.Millisecond):
		}
	}
	return false
}

func logFile(p string) *os.File {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return nil
	}
	return f
}

// reaper: sebagai PID 1 kita wajib memungut semua proses yatim (zombie). Proses
// yang kita jalankan sendiri ditunggu lewat channel, bukan cmd.Wait, supaya tidak
// berebut wait4 dengan loop ini.
type reaper struct {
	mu      sync.Mutex
	waiters map[int]chan unix.WaitStatus
}

func newReaper() *reaper { return &reaper{waiters: map[int]chan unix.WaitStatus{}} }

func (r *reaper) loop() {
	for {
		var ws unix.WaitStatus
		pid, err := unix.Wait4(-1, &ws, 0, nil)
		if err != nil {
			time.Sleep(100 * time.Millisecond) // ECHILD: belum ada anak
			continue
		}
		r.mu.Lock()
		ch, ok := r.waiters[pid]
		delete(r.waiters, pid)
		r.mu.Unlock()
		if ok {
			ch <- ws
		}
	}
}

// start menjalankan cmd dan mengembalikan channel status keluarnya.
func (r *reaper) start(cmd *exec.Cmd) (<-chan unix.WaitStatus, error) {
	ch := make(chan unix.WaitStatus, 1)
	// Lock dipegang selama Start supaya status anak yang sangat cepat keluar tidak hilang.
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	r.waiters[cmd.Process.Pid] = ch
	return ch, nil
}
