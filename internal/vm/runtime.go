//go:build linux

package vm

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/images"
	"github.com/UnknowUser0/sky-runner/internal/relay"
)

// JITPort adalah port vsock tempat guest mengambil JIT config (lihat sky-guest).
const JITPort = 7000

// Config adalah konfigurasi Runtime Firecracker.
type Config struct {
	StateDir       string         // /var/lib/sky-runner: images/<image>/, jailer/, logs/
	Mounts         func() []Mount // disk yang terpasang saat ini; nil = hanya disk utama
	FirecrackerBin string         // nama file-nya menentukan path chroot jailer
	JailerBin      string
	UIDBase        int
	MaxVMs         int
	Subnet         netip.Prefix
	Uplink         string
	DNS            []string
	Deny, Allow    []string
	CgroupParent   string // relatif ke /sys/fs/cgroup, diisi oleh PrepareCgroup
}

// Firecracker mengimplementasikan agent.Runtime.
type Firecracker struct {
	cfg   Config
	slots *Slots

	mu    sync.Mutex
	procs map[string]*proc
}

type proc struct {
	cmd    *exec.Cmd
	exited chan struct{}
	slot   Slot
	dir    string // direktori kerja di disk VM ini (StateDirOn)
}

var _ agent.Runtime = (*Firecracker)(nil)

func New(cfg Config) (*Firecracker, error) {
	s, err := NewSlots(cfg.Subnet, cfg.UIDBase, cfg.MaxVMs)
	if err != nil {
		return nil, err
	}
	return &Firecracker{cfg: cfg, slots: s, procs: map[string]*proc{}}, nil
}

// stateDirs: direktori kerja di semua disk yang bisa memuat VM.
func (f *Firecracker) stateDirs() []string {
	out := []string{f.cfg.StateDir}
	if f.cfg.Mounts != nil {
		for _, m := range f.cfg.Mounts() {
			if m.Path != "" && m.Problem == "" {
				out = append(out, StateDirOn(f.cfg.StateDir, m.Path))
			}
		}
	}
	return out
}

// dirOf adalah direktori kerja disk tempat VM id berada.
func (f *Firecracker) dirOf(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p := f.procs[id]; p != nil {
		return p.dir
	}
	return f.cfg.StateDir
}

// vmDir adalah <chroot_base>/<nama exec>/<id>, chroot = vmDir/root (layout jailer).
func (f *Firecracker) vmDir(dir, id string) string {
	return filepath.Join(dir, "jailer", filepath.Base(f.cfg.FirecrackerBin), id)
}
func (f *Firecracker) root(id string) string { return filepath.Join(f.vmDir(f.dirOf(id), id), "root") }

// pins memuat hard link base image untuk VM yang chroot-nya di disk lain. Tetap ada selama disknya ada, supaya
// sandbox yang tidur bangun dengan image yang sama walau image itu sudah diperbarui.
func (f *Firecracker) pins(id string) string { return filepath.Join(f.cfg.StateDir, "image-pins", id) }

// run menjalankan perintah host dan menyertakan output saat gagal.
func run(stdin string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return nil
}

// Prepare: firewall baru, cgroup, dan pembersihan semua sisa VM dari proses agent
// sebelumnya (VM tidak bisa diambil alih lintas restart, lihat docs/limitations.md). Disk sandbox
// disimpan; controller yang meminta penghapusannya bila memang sudah tidak ada.
func (f *Firecracker) Prepare(ctx context.Context) error {
	for _, p := range []string{"images", "jailer", "logs"} {
		if err := os.MkdirAll(filepath.Join(f.cfg.StateDir, p), 0o750); err != nil {
			return err
		}
	}
	// Agent sebelum v0.10.0 menyalin image ke tiap disk. VM memegang hard link sendiri, jadi salinannya boleh dihapus.
	for _, dir := range f.stateDirs()[1:] {
		if err := os.RemoveAll(filepath.Join(dir, "images")); err != nil {
			return err
		}
	}
	// Base image untuk sandbox yang pernah dipulihkan di sini (agent.ImageVersions).
	old, _ := filepath.Glob(filepath.Join(f.cfg.StateDir, "images", "*@*"))
	for _, dir := range old {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	f.cleanupOrphans()

	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1"), 0o644); err != nil {
		return fmt.Errorf("aktifkan ip_forward: %w", err)
	}
	rules, err := RenderFirewall(FirewallConfig{Uplink: f.cfg.Uplink, Subnet: f.cfg.Subnet, Deny: f.cfg.Deny, Allow: f.cfg.Allow})
	if err != nil {
		return err
	}
	if err := run(rules, "nft", "-f", "-"); err != nil {
		return err
	}
	allowDockerForward()
	return nil
}

// allowDockerForward: Docker memasang policy DROP di chain FORWARD iptables, yang
// juga menjatuhkan trafik VM yang sudah kita izinkan. DOCKER-USER adalah tempat
// resmi untuk pengecualian. Filter sebenarnya tetap di tabel nftables kita
// (prioritas lebih awal). Perlu dicek ulang di setiap versi Docker.
func allowDockerForward() {
	if run("", "iptables", "-n", "-L", "DOCKER-USER") != nil {
		return // tidak ada Docker/iptables di host ini
	}
	for _, rule := range [][]string{
		{"-i", "srh+", "-j", "ACCEPT"},
		{"-o", "srh+", "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"},
	} {
		if run("", "iptables", append([]string{"-C", "DOCKER-USER"}, rule...)...) != nil {
			_ = run("", "iptables", append([]string{"-I", "DOCKER-USER"}, rule...)...)
		}
	}
}

func (f *Firecracker) cleanupOrphans() {
	ids := map[string]bool{}
	for _, dir := range f.stateDirs() {
		if es, err := os.ReadDir(filepath.Dir(f.vmDir(dir, "x"))); err == nil {
			for _, e := range es {
				ids[e.Name()] = true
			}
		}
	}
	if es, err := os.ReadDir(f.pins("")); err == nil {
		for _, e := range es {
			ids[e.Name()] = true
		}
	}
	if es, err := os.ReadDir("/var/run/netns"); err == nil {
		for _, e := range es {
			ids[e.Name()] = true
		}
	}
	if f.cfg.CgroupParent != "" {
		if es, err := os.ReadDir(filepath.Join("/sys/fs/cgroup", f.cfg.CgroupParent)); err == nil {
			for _, e := range es {
				if e.IsDir() {
					ids[e.Name()] = true
				}
			}
		}
	}
	for id := range ids {
		switch {
		case !ValidID(id):
		case f.keepsDisk(id):
			_ = f.stop(id)
		default:
			_ = f.Destroy(id)
		}
	}
}

// scratchName adalah disk tulis VM di dalam chroot-nya; semua isi sandbox ada di sana.
const scratchName = "scratch.ext4"

// keepsDisk: sandbox yang disknya tersimpan di salah satu disk yang terpasang.
func (f *Firecracker) keepsDisk(id string) bool {
	return strings.HasPrefix(id, "sb-") && slices.ContainsFunc(f.stateDirs(), func(dir string) bool {
		_, err := os.Stat(filepath.Join(f.vmDir(dir, id), "root", scratchName))
		return err == nil
	})
}

// imageVersionFile, di vmDir (di luar chroot): versi base image yang dipakai sandbox ini.
const imageVersionFile = "image-version"

// Disk mencari disk sandbox yang tidur di semua disk yang terpasang.
func (f *Firecracker) Disk(id string) (path, imageVersion string, err error) {
	if !ValidID(id) {
		return "", "", fmt.Errorf("id VM tidak valid: %q", id)
	}
	for _, dir := range f.stateDirs() {
		path = filepath.Join(f.vmDir(dir, id), "root", scratchName)
		if !exists(path) {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(f.vmDir(dir, id), imageVersionFile)); err == nil {
			return path, string(b), nil
		}
		// Dibuat agent sebelum v0.11.0: versinya hanya diketahui selama image-nya masih yang terpasang.
		link := filepath.Join(f.pins(id), "rootfs.ext4")
		if !exists(link) {
			link = filepath.Join(f.vmDir(dir, id), "root", "rootfs.ext4")
		}
		for _, img := range images.All {
			if v := f.versionOf(filepath.Join(f.cfg.StateDir, "images", img), link); v != "" {
				return path, v, nil
			}
		}
		return "", "", errors.New("versi base image sandbox ini tidak diketahui, jadi tidak bisa dicadangkan")
	}
	return "", "", errors.New("disk sandbox tidak ditemukan")
}

// versionOf: versi base image di imageDir bila link adalah rootfs-nya, "" bila bukan atau dipasang manual.
func (f *Firecracker) versionOf(imageDir, link string) string {
	a, err1 := os.Stat(filepath.Join(imageDir, "rootfs.ext4"))
	b, err2 := os.Stat(link)
	if err1 != nil || err2 != nil || !os.SameFile(a, b) {
		return ""
	}
	return agent.InstalledBaseImage(imageDir)
}

// Restore: chroot baru dengan base image dari imageDir. Disknya ditulis pemanggil, lalu dipakai Start dengan Resume.
func (f *Firecracker) Restore(s agent.Spec, imageDir string) (string, error) {
	if !ValidID(s.ID) {
		return "", fmt.Errorf("id VM tidak valid: %q", s.ID)
	}
	dir := StateDirOn(f.cfg.StateDir, s.Disk)
	if !slices.Contains(f.stateDirs(), dir) {
		return "", fmt.Errorf("disk %s tidak terpasang", s.Disk)
	}
	if err := f.linkImage(s, dir, imageDir); err != nil {
		return "", err
	}
	return filepath.Join(f.vmDir(dir, s.ID), "root", scratchName), nil
}

// Asleep membaca disk setiap kali, jadi disk yang baru dipasang lagi langsung terlihat.
func (f *Firecracker) Asleep() []string {
	var out []string
	for _, dir := range f.stateDirs() {
		found, _ := filepath.Glob(filepath.Join(f.vmDir(dir, "sb-*"), "root", scratchName))
		for _, p := range found {
			id := filepath.Base(filepath.Dir(filepath.Dir(p)))
			if _, live := f.slots.Lookup(id); !live && ValidID(id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// Sleep: guest menghentikan programnya dan menulis semua isinya ke disk, lalu VM dimatikan.
func (f *Firecracker) Sleep(id string) error {
	if !ValidID(id) {
		return fmt.Errorf("id VM tidak valid: %q", id)
	}
	var errs []error
	select {
	case <-f.Exited(id): // sudah mati sendiri
	default:
		if err := f.halt(id); err != nil {
			errs = append(errs, fmt.Errorf("guest tidak berhenti dengan rapi: %w", err))
		}
	}
	scratch := filepath.Join(f.root(id), scratchName)
	errs = append(errs, f.stop(id))
	// Firecracker menulis lewat page cache host; pastikan sampai ke disk sebelum dilaporkan aman.
	if fh, err := os.Open(scratch); err == nil {
		errs = append(errs, fh.Sync())
		fh.Close()
	}
	return errors.Join(errs...)
}

// halt meminta guest berhenti; jawabannya datang setelah semuanya tertulis.
func (f *Firecracker) halt(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := f.Dial(ctx, id, relay.PortControl)
	if err != nil {
		return err
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	_ = c.SetDeadline(deadline)
	if _, err := io.WriteString(c, `{"op":"halt"}`+"\n"); err != nil {
		return err
	}
	line, err := bufio.NewReader(io.LimitReader(c, 4<<10)).ReadString('\n')
	if err == nil && strings.TrimSpace(line) != "{}" {
		err = fmt.Errorf("jawaban guest: %s", strings.TrimSpace(line))
	}
	return err
}

// Start: slot -> netns + bridge + tap -> disk -> jailer -> konfigurasi -> InstanceStart.
func (f *Firecracker) Start(ctx context.Context, s agent.Spec) (err error) {
	if !ValidID(s.ID) {
		return fmt.Errorf("id VM tidak valid: %q", s.ID)
	}
	dir := StateDirOn(f.cfg.StateDir, s.Disk)
	// Disk yang terlepas menyisakan direktori kosong di disk sistem; VM tidak boleh ditulis ke sana.
	if !slices.Contains(f.stateDirs(), dir) {
		return fmt.Errorf("disk %s tidak terpasang", s.Disk)
	}
	slot, err := f.slots.Acquire(s.ID)
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.procs[s.ID] = &proc{exited: make(chan struct{}), slot: slot, dir: dir}
	f.mu.Unlock()
	// Bila gagal di tengah, lifecycle memanggil Destroy yang membersihkan sebagian apa pun.

	if err := f.setupNetwork(s.ID, slot, s.Sandbox); err != nil {
		return err
	}
	if err := f.setupDisks(s, slot); err != nil {
		return err
	}
	// Listener vsock harus ada sebelum guest boot: guest-initiated connect ke port
	// JITPort diteruskan Firecracker ke <uds_path>_<port> di dalam chroot.
	if err := f.startJailer(s, slot); err != nil {
		return err
	}
	sock := filepath.Join(f.root(s.ID), "api.sock")
	if err := waitFile(ctx, sock, 5*time.Second); err != nil {
		return fmt.Errorf("API socket firecracker tidak muncul: %w", err)
	}
	_, err = os.Stat(filepath.Join(f.root(s.ID), guestDisk))
	return newFCAPI(sock).configureAndStart(ctx, bootConfig{
		BootArgs: f.bootArgs(slot, s), VCPU: s.VCPU, MemoryMiB: s.MemoryMiB, CID: slot.CID, MAC: slot.MAC,
		GuestDisk: err == nil, Sandbox: s.Sandbox,
	})
}

func (f *Firecracker) bootArgs(s Slot, spec agent.Spec) string {
	dns := append(append([]string{}, f.cfg.DNS...), "", "")
	// Format ip= kernel: client:server:gw:netmask:hostname:device:autoconf:dns0:dns1
	ip := fmt.Sprintf("ip=%s::%s:255.255.255.252::eth0:off:%s:%s", s.GuestIP, s.HostIP, dns[0], dns[1])
	args := "console=ttyS0 reboot=k panic=1 pci=off random.trust_cpu=on init=/sbin/sky-guest " + ip
	if spec.AllowFork {
		args += " sky.allow_fork=1" // dibaca sky-guest, diteruskan ke hook job-started
	}
	if spec.Sandbox {
		args += " sky.sandbox=1"
	}
	return args
}

func (f *Firecracker) setupNetwork(id string, s Slot, sandbox bool) error {
	ns := id
	peer := fmt.Sprintf("srn%d", s.Index)
	cmds := [][]string{
		{"netns", "add", ns},
		{"link", "add", s.HostIface, "type", "veth", "peer", "name", peer},
		{"link", "set", peer, "netns", ns},
		{"-n", ns, "link", "set", peer, "name", "eth0"},
		// tap dimiliki uid jailer supaya firecracker (non-root) bisa membukanya.
		{"-n", ns, "tuntap", "add", "tap0", "mode", "tap", "user", fmt.Sprint(s.UID), "group", fmt.Sprint(s.GID)},
		// Bridge di dalam netns: guest dan veth host berada di L2 yang sama, tanpa
		// routing di netns. Filter dan NAT terjadi di host (tabel sky_runner).
		{"-n", ns, "link", "add", "br0", "type", "bridge"},
		{"-n", ns, "link", "set", "eth0", "master", "br0"},
		{"-n", ns, "link", "set", "tap0", "master", "br0"},
		{"-n", ns, "link", "set", "lo", "up"},
		{"-n", ns, "link", "set", "eth0", "up"},
		{"-n", ns, "link", "set", "tap0", "up"},
		{"-n", ns, "link", "set", "br0", "up"},
		{"addr", "add", s.HostIP.String() + "/30", "dev", s.HostIface},
		{"link", "set", s.HostIface, "up"},
	}
	for _, c := range cmds {
		if err := run("", "ip", c...); err != nil {
			return err
		}
	}
	return run(addVMRule(s, sandbox), "nft", "-f", "-")
}

// wakeDisk memakai lagi disk sandbox yang tidur, bersama base image yang dipakainya sejak dibuat: isi
// overlay hanya cocok dengan image itu. Sisa jailer dibuang karena jailer menolak berkas yang sudah ada.
func (f *Firecracker) wakeDisk(id string, slot Slot) error {
	root := f.root(id)
	keep := []string{"vmlinux", "rootfs.ext4", guestDisk, scratchName}
	if _, err := os.Stat(filepath.Join(root, scratchName)); err != nil {
		return fmt.Errorf("disk sandbox tidak ditemukan: %w", err)
	}
	es, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range es {
		if !slices.Contains(keep, e.Name()) {
			if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
				return err
			}
		}
	}
	if err := f.mountPins(id, root); err != nil {
		return err
	}
	if err := os.Chown(filepath.Join(root, scratchName), slot.UID, slot.GID); err != nil {
		return err
	}
	return os.Chown(root, slot.UID, slot.GID)
}

// mountPins menampilkan image di pins(id) di dalam chroot, hanya-baca. Jailer membawa mount di bawah chroot
// (MS_BIND|MS_REC). Tanpa pins (VM di disk utama, atau dari agent lama) tidak ada yang dilakukan.
func (f *Firecracker) mountPins(id, root string) error {
	es, err := os.ReadDir(f.pins(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range es {
		dst := filepath.Join(root, e.Name())
		fh, err := os.OpenFile(dst, os.O_CREATE|os.O_RDONLY, 0o444)
		if err != nil {
			return err
		}
		fh.Close()
		if err := run("", "mount", "-o", "bind,ro", filepath.Join(f.pins(id), e.Name()), dst); err != nil {
			return err
		}
	}
	return nil
}

func (f *Firecracker) unmountPins(id string) {
	es, _ := os.ReadDir(f.pins(id))
	for _, dir := range f.stateDirs()[1:] {
		for _, e := range es {
			// Gagal berarti tidak ter-mount. Bila ternyata masih, penghapusan chroot gagal dengan EBUSY dan
			// image-nya tidak tersentuh.
			if p := filepath.Join(f.vmDir(dir, id), "root", e.Name()); exists(p) {
				_ = run("", "umount", "-l", p)
			}
		}
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func (f *Firecracker) setupDisks(s agent.Spec, slot Slot) error {
	if s.Resume {
		return f.wakeDisk(s.ID, slot)
	}
	if images.Arch(s.Image) == "" { // dari controller; dipakai sebagai path
		return fmt.Errorf("image tidak dikenal: %q", s.Image)
	}
	root := f.root(s.ID)
	if err := f.linkImage(s, f.dirOf(s.ID), filepath.Join(f.cfg.StateDir, "images", s.Image)); err != nil {
		return err
	}
	if err := f.mountPins(s.ID, root); err != nil {
		return err
	}
	scratch := filepath.Join(root, scratchName)
	fh, err := os.OpenFile(scratch, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = fh.Truncate(int64(s.DiskGiB) << 30) // sparse: hanya blok yang ditulis yang memakai disk
	fh.Close()
	if err != nil {
		return err
	}
	if err := run("", "mkfs.ext4", "-q", "-F", "-L", "scratch", "-E", "lazy_itable_init=1,lazy_journal_init=1", scratch); err != nil {
		return err
	}
	if err := os.Chown(scratch, slot.UID, slot.GID); err != nil {
		return err
	}
	return os.Chown(root, slot.UID, slot.GID)
}

// linkImage membuat chroot VM s di dir dan menautkan base image dari imageDir ke sana.
func (f *Firecracker) linkImage(s agent.Spec, dir, imageDir string) error {
	root := filepath.Join(f.vmDir(dir, s.ID), "root")
	if err := os.MkdirAll(root, 0o750); err != nil {
		return err
	}
	// Hard link base image (berbagi inode, mode 0444): tanpa salinan GB per VM. Hard link tidak bisa
	// menyeberang filesystem, jadi untuk chroot di disk lain dibuat di pins lalu di-bind mount.
	links := root
	if s.Disk != "" {
		links = f.pins(s.ID)
		if err := os.MkdirAll(links, 0o750); err != nil {
			return err
		}
	}
	for _, name := range []string{"vmlinux", "rootfs.ext4", guestDisk} {
		err := os.Link(filepath.Join(imageDir, name), filepath.Join(links, name))
		if err != nil && !(name == guestDisk && errors.Is(err, os.ErrNotExist)) {
			return fmt.Errorf("hard link %s: %w", name, err)
		}
	}
	if v := f.versionOf(imageDir, filepath.Join(links, "rootfs.ext4")); v != "" && s.Sandbox {
		return os.WriteFile(filepath.Join(f.vmDir(dir, s.ID), imageVersionFile), []byte(v), 0o644)
	}
	return nil
}

func (f *Firecracker) startJailer(s agent.Spec, slot Slot) error {
	logf, err := os.OpenFile(filepath.Join(f.cfg.StateDir, "logs", s.ID+".log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	// Overhead VMM di atas memori guest, supaya memory.max tidak membunuh firecracker.
	memMax := int64(s.MemoryMiB+256) << 20
	args := []string{
		"--id", s.ID,
		"--exec-file", f.cfg.FirecrackerBin,
		"--uid", fmt.Sprint(slot.UID), "--gid", fmt.Sprint(slot.GID),
		"--chroot-base-dir", filepath.Join(f.dirOf(s.ID), "jailer"),
		"--netns", "/var/run/netns/" + s.ID,
		"--cgroup-version", "2",
		"--cgroup", fmt.Sprintf("cpu.max=%d 100000", s.VCPU*100000),
		"--cgroup", fmt.Sprintf("memory.max=%d", memMax),
		"--cgroup", "memory.swap.max=0",
		"--cgroup", "pids.max=256",
		"--resource-limit", "no-file=1024",
		"--resource-limit", fmt.Sprintf("fsize=%d", (int64(s.DiskGiB)<<30)+(1<<30)),
	}
	if f.cfg.CgroupParent != "" {
		args = append(args, "--parent-cgroup", f.cfg.CgroupParent)
	}
	args = append(args, "--", "--api-sock", "/api.sock")
	cmd := exec.Command(f.cfg.JailerBin, args...)
	// Lewat pipe + batas ukuran: guest (dengan sudo) bisa menulis tanpa henti ke serial.
	capped := newCappedWriter(logf, MaxConsoleLog)
	cmd.Stdout, cmd.Stderr = capped, capped
	// Tanpa Pdeathsig: jailer mengganti uid sebelum exec firecracker, dan kernel
	// menghapus pdeathsig saat kredensial berubah. Yang menjamin VM ikut mati saat
	// agent berhenti adalah systemd (KillMode=mixed, cgroup VM ada di bawah
	// cgroup service) plus pembersihan sisa di Prepare.
	if err := cmd.Start(); err != nil {
		logf.Close()
		return fmt.Errorf("jailer: %w", err)
	}
	f.mu.Lock()
	p := f.procs[s.ID]
	p.cmd = cmd
	f.mu.Unlock()
	go func() {
		_ = cmd.Wait()
		logf.Close()
		close(p.exited)
	}()
	return nil
}

// ServeJIT menerima tepat satu koneksi dari guest, mengirim config, lalu menutup listener.
func (f *Firecracker) ServeJIT(ctx context.Context, id, config string) error {
	path := filepath.Join(f.root(id), fmt.Sprintf("v.sock_%d", JITPort))
	slot, ok := f.slots.Lookup(id)
	if !ok {
		return errors.New("VM tidak dikenal")
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	defer ln.Close()
	// Firecracker (uid jailer) yang menyambung ke socket ini atas nama guest.
	if err := os.Chown(path, slot.UID, slot.GID); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()
	conn, err := ln.Accept()
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("guest tidak mengambil JIT config: %w", ctx.Err())
		}
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, err = io.WriteString(conn, config+"\n")
	return err
}

// Dial menyambung ke port vsock di dalam sandbox. VM job tidak pernah bisa dibuka dari luar.
func (f *Firecracker) Dial(ctx context.Context, id string, port int) (net.Conn, error) {
	if !ValidID(id) || !strings.HasPrefix(id, "sb-") || !relay.ValidPort(port) {
		return nil, errors.New("tujuan tidak valid")
	}
	if _, ok := f.slots.Lookup(id); !ok {
		return nil, errors.New("VM tidak dikenal")
	}
	return dialVsock(ctx, filepath.Join(f.root(id), "v.sock"), port)
}

// dialVsock: Firecracker meminta satu baris "CONNECT <port>" dan menjawab "OK <port host>".
func dialVsock(ctx context.Context, sock string, port int) (net.Conn, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", sock)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { c.SetDeadline(time.Unix(1, 0)) })
	line := make([]byte, 0, 32)
	if _, err = fmt.Fprintf(c, "CONNECT %d\n", port); err == nil {
		// Dibaca per byte: byte sesudah baris ini sudah milik sesi.
		for b := make([]byte, 1); len(line) < cap(line) && !bytes.HasSuffix(line, []byte("\n")); line = append(line, b[0]) {
			if _, err = c.Read(b); err != nil {
				break
			}
		}
	}
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err == nil && !bytes.HasPrefix(line, []byte("OK ")) {
		err = fmt.Errorf("jawaban vsock tidak dikenal: %q", line)
	}
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("sandbox belum menerima koneksi: %w", err)
	}
	return c, nil
}

func (f *Firecracker) Exited(id string) <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.procs[id]; ok {
		return p.exited
	}
	c := make(chan struct{})
	close(c)
	return c
}

// Destroy idempoten: setiap langkah dijalankan walau langkah lain gagal.
func (f *Firecracker) Destroy(id string) error {
	if !ValidID(id) {
		return fmt.Errorf("id VM tidak valid: %q", id)
	}
	errs := []error{f.stop(id)}
	// id sudah divalidasi regex, jadi path ini pasti di bawah chroot base.
	found := false
	for _, dir := range f.stateDirs() {
		found = found || exists(f.vmDir(dir, id))
		errs = append(errs, os.RemoveAll(f.vmDir(dir, id)))
	}
	// Disk sandbox yang sedang terlepas bisa dipasang lagi, jadi image-nya disimpan.
	if found || !strings.HasPrefix(id, "sb-") {
		errs = append(errs, os.RemoveAll(f.pins(id)))
	}
	return errors.Join(errs...)
}

// stop mematikan proses VM dan melepas cgroup, jaringan, dan slotnya. Disknya tidak disentuh.
func (f *Firecracker) stop(id string) error {
	var errs []error
	f.mu.Lock()
	p := f.procs[id]
	delete(f.procs, id)
	f.mu.Unlock()

	if p != nil && p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		select {
		case <-p.exited:
		case <-time.After(5 * time.Second):
		}
	}
	// cgroup.kill membunuh semua proses di cgroup VM (kernel >= 5.14), lalu hapus cgroup.
	if f.cfg.CgroupParent != "" {
		cg := filepath.Join("/sys/fs/cgroup", f.cfg.CgroupParent, id)
		if _, err := os.Stat(cg); err == nil {
			_ = os.WriteFile(filepath.Join(cg, "cgroup.kill"), []byte("1"), 0o644)
			var rmErr error
			for range 50 {
				if rmErr = os.Remove(cg); rmErr == nil || os.IsNotExist(rmErr) {
					rmErr = nil
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if rmErr != nil {
				errs = append(errs, fmt.Errorf("hapus cgroup: %w", rmErr))
			}
		}
	}
	f.unmountPins(id)
	if slot, ok := f.slots.Lookup(id); ok {
		_ = run(delVMRule(slot, strings.HasPrefix(id, "sb-")), "nft", "-f", "-")
	}
	// Menghapus netns ikut menghapus tap, bridge, dan pasangan veth (sisi host juga).
	if _, err := os.Stat("/var/run/netns/" + id); err == nil {
		if err := run("", "ip", "netns", "del", id); err != nil {
			errs = append(errs, err)
		}
	}
	f.slots.Release(id)
	return errors.Join(errs...)
}

func waitFile(ctx context.Context, path string, d time.Duration) error {
	deadline := time.Now().Add(d)
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return os.ErrNotExist
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
