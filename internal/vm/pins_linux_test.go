package vm

import (
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/UnknowUser0/sky-runner/internal/agent"
)

// Satu image untuk dua filesystem, dengan mount sungguhan. Butuh root:
// go test -c ./internal/vm && sudo unshare -m ./vm.test -test.run Pins
func TestPins(t *testing.T) {
	if os.Getuid() != 0 || exec.Command("mkfs.ext4", "-V").Run() != nil {
		t.Skip("butuh root dan mkfs.ext4")
	}
	main, disk := t.TempDir(), t.TempDir()
	if err := run("", "mount", "-t", "tmpfs", "tmpfs", disk); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = run("", "umount", "-l", disk) })
	mounts := []Mount{{}, {Path: disk}}
	f, err := New(Config{StateDir: main, FirecrackerBin: "firecracker", MaxVMs: 4, UIDBase: 60000,
		Subnet: netip.MustParsePrefix("172.31.0.0/16"), Mounts: func() []Mount { return mounts }})
	if err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(main, "images", "linux-x64")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	install := func(body string) { // seperti SyncBaseImage: inode baru, lalu rename
		must(os.MkdirAll(img, 0o750))
		for _, n := range []string{"vmlinux", "rootfs.ext4"} {
			must(os.WriteFile(filepath.Join(img, "baru"), []byte(body), 0o444))
			must(os.Rename(filepath.Join(img, "baru"), filepath.Join(img, n)))
		}
		must(os.WriteFile(filepath.Join(img, ".version"), []byte(body), 0o644))
	}
	install("v1")
	const id = "sb-abcdefghabcdefgh"
	dir := StateDirOn(main, disk)
	rootfs := filepath.Join(f.vmDir(dir, id), "root", "rootfs.ext4")
	begin := func(resume bool) {
		t.Helper()
		slot, err := f.slots.Acquire(id)
		must(err)
		f.procs[id] = &proc{exited: make(chan struct{}), slot: slot, dir: dir}
		must(f.setupDisks(agent.Spec{ID: id, Image: "linux-x64", Disk: disk, DiskGiB: 1, Sandbox: true, Resume: resume}, slot))
	}
	end := func() { f.unmountPins(id); delete(f.procs, id); f.slots.Release(id) }
	see := func(want string) {
		t.Helper()
		if b, err := os.ReadFile(rootfs); err != nil || string(b) != want {
			t.Fatalf("rootfs = %q %v, mau %q", b, err, want)
		}
	}
	begin(false)
	see("v1")
	if fh, err := os.OpenFile(rootfs, os.O_WRONLY, 0); err == nil {
		fh.Close()
		t.Fatal("image bisa ditulis dari chroot")
	}
	// Jailer: mount namespace baru, lalu bind rekursif atas chroot. Image harus ikut terbawa.
	jail := exec.Command(os.Args[0], "-test.run", "TestPinsJail")
	jail.Env = append(os.Environ(), "PINS_JAIL="+filepath.Dir(rootfs))
	if out, err := jail.CombinedOutput(); err != nil || !strings.Contains(string(out), "isi=v1") {
		t.Fatalf("%v %s", err, out)
	}
	end()
	see("") // tidur: hanya titik mount yang tersisa
	install("v2")
	begin(true)
	see("v1") // image asal, bukan yang baru
	end()
	// Cadangan mencatat versi image asal, bukan yang sekarang terpasang.
	path, version, err := f.Disk(id)
	if err != nil || version != "v1" || path != filepath.Join(filepath.Dir(rootfs), scratchName) {
		t.Fatalf("%q %q %v", path, version, err)
	}
	// Dipulihkan: image versi lama diunduh ke direktori sendiri.
	must(f.Destroy(id))
	old := img + "@v1"
	must(os.MkdirAll(old, 0o750))
	for _, n := range []string{"vmlinux", "rootfs.ext4", ".version"} {
		must(os.WriteFile(filepath.Join(old, n), []byte("v1"), 0o444))
	}
	path, err = f.Restore(agent.Spec{ID: id, Image: "linux-x64", Disk: disk, Sandbox: true}, old)
	must(err)
	must(os.WriteFile(path, []byte("isi"), 0o600))
	must(os.RemoveAll(old)) // dibuang saat agent mulai; sandbox memegang hard link sendiri
	begin(true)
	see("v1")
	end()
	if path, version, err = f.Disk(id); err != nil || version != "v1" {
		t.Fatalf("%q %q %v", path, version, err)
	}

	mounts = mounts[:1] // disk terlepas
	must(f.Destroy(id))
	mounts = []Mount{{}, {Path: disk}}
	begin(true)
	see("v1")
	must(f.Destroy(id))
	if exists(f.vmDir(dir, id)) || exists(f.pins(id)) {
		t.Fatal("sisa VM tidak terhapus")
	}
	if b, _ := os.ReadFile(filepath.Join(img, "rootfs.ext4")); string(b) != "v2" {
		t.Fatalf("image utama rusak: %q", b)
	}
}

// TestPinsJail dijalankan ulang oleh TestPins: urutan syscall sama dengan jailer Firecracker (src/jailer/src/chroot.rs).
func TestPinsJail(t *testing.T) {
	root := os.Getenv("PINS_JAIL")
	if root == "" {
		t.Skip("hanya dari TestPins")
	}
	runtime.LockOSThread() // namespace milik thread ini; sengaja tidak dilepas
	for _, err := range []error{
		syscall.Unshare(syscall.CLONE_NEWNS),
		syscall.Mount("", "/", "", syscall.MS_SLAVE|syscall.MS_REC, ""),
		syscall.Mount(root, root, "", syscall.MS_BIND|syscall.MS_REC, ""),
		syscall.Chdir(root),
		syscall.Mkdir("old_root", 0o600),
		syscall.PivotRoot(".", "old_root"),
		syscall.Chdir("/"),
		syscall.Unmount("old_root", syscall.MNT_DETACH),
		syscall.Rmdir("old_root"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, _, e := syscall.RawSyscall(syscall.SYS_SETUID, 60000, 0, 0); e != 0 { // hanya thread ini
		t.Fatal(e)
	}
	fd, err := syscall.Open("/rootfs.ext4", syscall.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 8)
	n, _ := syscall.Read(fd, b)
	os.Stdout.WriteString("isi=" + string(b[:n]) + "\n")
}
