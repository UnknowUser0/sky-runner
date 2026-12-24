//go:build linux

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Mode sandbox: VM milik pengguna konsol. Host menyambung lewat vsock; tidak ada yang mendengarkan
// di jaringan VM.
const (
	// Sama dengan internal/relay; tidak diimpor karena build image hanya menyalin folder ini.
	portTerminal = 7001
	portControl  = 7002
	portSSH      = 7022

	sandboxFlag  = "sky.sandbox=1"
	skyDir       = "/run/sky"
	replayBytes  = 256 << 10
	slowClient   = 10 * time.Second // tab yang tidak membaca selama ini diputus, supaya shell tidak ikut macet
	maxFrame     = 32 << 10
	sshdConfText = `HostKey /run/sky/host_key
AuthorizedKeysFile /run/sky/authorized_keys
AllowUsers runner sbx_*
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
UsePAM no
UseDNS no
PidFile none
PrintMotd no
ClientAliveInterval 30
Subsystem sftp internal-sftp
SetEnv PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin LANG=C.UTF-8 USER=runner LOGNAME=runner
`
)

// client adalah satu koneksi vsock (net.Pipe di test).
type client interface {
	io.ReadWriteCloser
	SetWriteDeadline(time.Time) error
}

// sandbox menyiapkan SSH lalu melayani host sampai VM dimatikan.
func sandbox(r *reaper) {
	_ = unix.Sethostname([]byte("sandbox"))
	// Sekali saja: setelah bangun dari tidur, isinya bisa sudah diubah pengguna.
	if b, _ := os.ReadFile("/etc/hosts"); !strings.Contains(string(b), "sandbox") {
		_ = os.WriteFile("/etc/hosts", []byte("127.0.0.1 localhost sandbox\n::1 localhost\n"), 0o644)
	}
	for _, d := range []string{skyDir, "/run/sshd"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fatal("siapkan %s: %v", d, err)
		}
	}
	// Kunci host dibuat di sini, bukan di image, supaya tiap VM punya kuncinya sendiri.
	gen, err := r.start(exec.Command("/usr/bin/ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "sandbox", "-f", skyDir+"/host_key"))
	if err != nil {
		fatal("buat kunci host: %v", err)
	}
	if ws := <-gen; ws.ExitStatus() != 0 {
		fatal("ssh-keygen keluar dengan kode %d", ws.ExitStatus())
	}
	if err := os.WriteFile(skyDir+"/sshd_config", []byte(sshdConfText), 0o644); err != nil {
		fatal("tulis sshd_config: %v", err)
	}
	term := &terminal{start: r.start, shell: loginShell}
	ctl := &control{dir: skyDir, etc: "/etc", tunnels: &tunnels{start: r.start, live: published, bin: "/usr/local/bin/cloudflared", home: skyDir + "/tunnel"}, halt: func() { term.hangup(); haltAll(10 * time.Second) }}
	go listenVsock(portTerminal, func(c *os.File) { term.serve(c) })
	go listenVsock(portSSH, func(c *os.File) { sshd(r, c) })
	logf("sandbox siap")
	listenVsock(portControl, func(c *os.File) { ctl.serve(c) })
}

func listenVsock(port uint32, serve func(*os.File)) {
	fd, err := unix.Socket(unix.AF_VSOCK, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err == nil {
		if err = unix.Bind(fd, &unix.SockaddrVM{CID: unix.VMADDR_CID_ANY, Port: port}); err == nil {
			err = unix.Listen(fd, 32)
		}
	}
	if err != nil {
		fatal("vsock port %d: %v", port, err)
	}
	for {
		// Nonblocking supaya Go memakai poller: batas waktu tulis berlaku dan Close membangunkan Read.
		c, _, err := unix.Accept4(fd, unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK)
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go serve(os.NewFile(uintptr(c), "vsock"))
	}
}

// sshd melayani satu koneksi, seperti inetd.
func sshd(r *reaper, c *os.File) {
	defer c.Close()
	cmd := exec.Command("/usr/sbin/sshd", "-i", "-f", skyDir+"/sshd_config")
	cmd.Stdin, cmd.Stdout = c, c
	done, err := r.start(cmd)
	if err != nil {
		logf("sshd: %v", err)
		return
	}
	<-done
}

func loginShell() *exec.Cmd {
	cmd := exec.Command("/bin/bash", "-l")
	cmd.Dir = "/home/runner"
	cmd.Env = []string{"HOME=/home/runner", "USER=runner", "LOGNAME=runner", "SHELL=/bin/bash", "TERM=xterm-256color",
		"LANG=C.UTF-8", "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: runnerUID, Gid: runnerGID, Groups: []uint32{uint32(dockerGID())}}}
	return cmd
}

// terminal adalah satu shell yang tetap hidup saat semua tab ditutup. Semua tab melihat shell yang sama.
type terminal struct {
	start func(*exec.Cmd) (<-chan unix.WaitStatus, error)
	shell func() *exec.Cmd

	mu      sync.Mutex
	ptm     *os.File
	replay  []byte
	clients map[client]bool
}

func (t *terminal) serve(c client) {
	defer c.Close()
	ptm, err := t.attach(c)
	if err != nil {
		fmt.Fprintf(c, "shell tidak bisa dijalankan: %v\r\n", err)
		return
	}
	defer func() {
		t.mu.Lock()
		delete(t.clients, c)
		t.mu.Unlock()
	}()
	// Bingkai masukan: jenis (1 byte), panjang (2 byte), isi.
	in := bufio.NewReader(c)
	head, body := make([]byte, 3), make([]byte, maxFrame)
	for {
		if _, err := io.ReadFull(in, head); err != nil {
			return
		}
		n := int(binary.BigEndian.Uint16(head[1:]))
		if n > maxFrame {
			return
		}
		if _, err := io.ReadFull(in, body[:n]); err != nil {
			return
		}
		switch {
		case head[0] == 'd':
			if _, err := ptm.Write(body[:n]); err != nil {
				return
			}
		case head[0] == 'r' && n == 4:
			_ = ioctl(ptm, func(fd int) error {
				return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Col: binary.BigEndian.Uint16(body), Row: binary.BigEndian.Uint16(body[2:])})
			})
		default:
			return
		}
	}
}

// attach menyalakan shell bila belum ada, memutar ulang keluaran terakhir, lalu mendaftarkan c.
func (t *terminal) attach(c client) (*os.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ptm == nil {
		if err := t.spawn(); err != nil {
			return nil, err
		}
	}
	_ = c.SetWriteDeadline(time.Now().Add(slowClient))
	if _, err := c.Write(t.replay); err != nil {
		return nil, err
	}
	t.clients[c] = true
	return t.ptm, nil
}

// hangup menutup terminal: shell interaktif mengabaikan SIGTERM, tetapi berhenti saat terminalnya hilang.
func (t *terminal) hangup() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ptm != nil {
		t.ptm.Close()
	}
}

// haltAll menghentikan semua program sebelum host mematikan VM, lalu menulis semuanya ke disk. dockerd
// ikut menghentikan container-nya. Hanya untuk PID 1.
func haltAll(wait time.Duration) {
	_ = unix.Kill(-1, unix.SIGTERM)
	for end := time.Now().Add(wait); time.Now().Before(end) && programs() > 0; {
		time.Sleep(100 * time.Millisecond)
	}
	_ = unix.Kill(-1, unix.SIGKILL)
	for range 20 { // yang tersisa bisa masih menulis sampai benar-benar mati
		if programs() == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	unix.Sync()
}

// programs menghitung proses selain PID 1. Thread kernel dan zombie tidak punya exe.
func programs() (n int) {
	exes, _ := filepath.Glob("/proc/[0-9]*/exe")
	for _, p := range exes {
		if _, err := os.Readlink(p); err == nil && p != "/proc/1/exe" {
			n++
		}
	}
	return n
}

// spawn dipanggil dengan mu terkunci.
func (t *terminal) spawn() error {
	ptm, pts, err := openPTY()
	if err != nil {
		return err
	}
	defer pts.Close()
	cmd := t.shell()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = pts, pts, pts
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid, cmd.SysProcAttr.Setctty = true, true
	if cr := cmd.SysProcAttr.Credential; cr != nil {
		_ = pts.Chown(int(cr.Uid), 5) // 5 = tty
	}
	done, err := t.start(cmd)
	if err != nil {
		ptm.Close()
		return err
	}
	t.ptm, t.replay, t.clients = ptm, nil, map[client]bool{}
	go func() {
		<-done
		time.Sleep(200 * time.Millisecond) // keluaran terakhir; proses latar bisa menahan pty terbuka
		ptm.Close()
	}()
	go t.pump(ptm)
	return nil
}

// pump menyalin keluaran shell ke semua tab. Tulisannya bergantian, jadi keluaran deras menunggu
// tab yang lambat, bukan memenuhi memori.
func (t *terminal) pump(ptm *os.File) {
	buf := make([]byte, 32<<10)
	for {
		n, err := ptm.Read(buf)
		t.mu.Lock()
		if n > 0 {
			t.replay = append(t.replay, buf[:n]...)
			if over := len(t.replay) - replayBytes; over > 0 {
				// Mulai dari awal baris supaya tidak memotong karakter atau warna di tengah.
				if nl := bytes.IndexByte(t.replay[over:], '\n'); nl >= 0 {
					over += nl + 1
				}
				t.replay = append(make([]byte, 0, replayBytes+len(buf)), t.replay[over:]...)
			}
			for c := range t.clients {
				_ = c.SetWriteDeadline(time.Now().Add(slowClient))
				if _, err := c.Write(buf[:n]); err != nil {
					c.Close()
					delete(t.clients, c)
				}
			}
		}
		if err != nil {
			for c := range t.clients {
				_ = c.SetWriteDeadline(time.Now().Add(slowClient))
				_, _ = io.WriteString(c, "\r\n[shell selesai]\r\n")
				c.Close()
			}
			t.ptm, t.clients = nil, nil
			t.mu.Unlock()
			return
		}
		t.mu.Unlock()
	}
}

// ioctl lewat SyscallConn: File.Fd() mengembalikan file ke mode blocking.
func ioctl(f *os.File, do func(fd int) error) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var ierr error
	if err := rc.Control(func(fd uintptr) { ierr = do(int(fd)) }); err != nil {
		return err
	}
	return ierr
}

func openPTY() (ptm, pts *os.File, err error) {
	ptm, err = os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	var n int
	if err = ioctl(ptm, func(fd int) error {
		if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
			return err
		}
		var err error
		n, err = unix.IoctlGetInt(fd, unix.TIOCGPTN)
		return err
	}); err == nil {
		pts, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	}
	if err != nil {
		ptm.Close()
		return nil, nil, err
	}
	return ptm, pts, nil
}

// control menjawab satu perintah JSON per koneksi dari controller.
type control struct {
	dir     string
	etc     string
	tunnels *tunnels
	halt    func()
	mu      sync.Mutex
}

type controlReq struct {
	Op   string `json:"op"`
	Key  string `json:"key"`
	User string `json:"user"` // nama lain untuk runner; kosong dari controller sebelum v0.7.0
	Port int    `json:"port"`
}

func (k *control) serve(c client) {
	defer c.Close()
	line, err := bufio.NewReader(io.LimitReader(c, 8<<10)).ReadBytes('\n')
	if err != nil {
		return
	}
	out := map[string]any{}
	var req controlReq
	if err = json.Unmarshal(line, &req); err == nil {
		switch req.Op {
		case "ping":
		case "halt": // host mematikan VM setelah jawaban ini
			k.halt()
		case "key":
			if out["host_key"], err = k.allow(req.Key); err == nil && req.User != "" {
				out["user"] = req.User
				err = k.alias(req.User)
			}
		case "open":
			err = k.tunnels.open(req.Port)
			out["ports"] = k.tunnels.list()
		case "close":
			k.tunnels.close(req.Port)
			out["ports"] = k.tunnels.list()
		default:
			err = errors.New("perintah tidak dikenal")
		}
	}
	if err != nil {
		out = map[string]any{"error": err.Error()}
	}
	b, _ := json.Marshal(out)
	_ = c.SetWriteDeadline(time.Now().Add(slowClient))
	_, _ = c.Write(append(b, '\n'))
}

var aliasRe = regexp.MustCompile(`^sbx_[a-z0-9]{1,40}$`)

// alias membuat nama login kedua untuk user runner, supaya `ssh sbx_ID@sky-sbx` diterima sshd.
// UID-nya sama, jadi whoami, sudo, dan kepemilikan berkas tetap milik runner.
func (k *control) alias(name string) error {
	if !aliasRe.MatchString(name) {
		return errors.New("nama pengguna SSH tidak valid")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	p := filepath.Join(k.etc, "passwd")
	b, err := os.ReadFile(p)
	if err != nil || strings.Contains(string(b), "\n"+name+":") {
		return err
	}
	// Grup tambahan dicari menurut nama; tanpa ini docker menolak sesi SSH.
	g := filepath.Join(k.etc, "group")
	groups, err := os.ReadFile(g)
	if err != nil {
		return err
	}
	lines := strings.Split(string(groups), "\n")
	for i, l := range lines {
		if f := strings.Split(l, ":"); len(f) == 4 && slices.Contains(strings.Split(f[3], ","), "runner") {
			lines[i] += "," + name
		}
	}
	if err := os.WriteFile(g, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return err
	}
	line := fmt.Sprintf("%s:x:%d:%d::/home/runner:/bin/bash\n", name, runnerUID, runnerGID)
	return os.WriteFile(p, append([]byte(strings.TrimRight(string(b), "\n")+"\n"), line...), 0o644)
}

// allow memasang kunci publik CLI dan mengembalikan kunci host VM ini.
func (k *control) allow(key string) (string, error) {
	if !strings.HasPrefix(key, "ssh-ed25519 ") || strings.ContainsAny(key, "\r\n\x00") {
		return "", errors.New("kunci SSH tidak valid")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	p := filepath.Join(k.dir, "authorized_keys")
	have, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if !strings.Contains("\n"+string(have), "\n"+key+"\n") {
		if err := os.WriteFile(p, append(have, key+"\n"...), 0o644); err != nil {
			return "", err
		}
	}
	host, err := os.ReadFile(filepath.Join(k.dir, "host_key.pub"))
	return strings.TrimSpace(string(host)), err
}
