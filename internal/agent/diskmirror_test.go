package agent

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiskMirror(t *testing.T) {
	main, disk := filepath.Join(t.TempDir(), "images"), filepath.Join(t.TempDir(), "images")
	d := &DiskMirror{Main: main, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	src := filepath.Join(main, "linux-x64")
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(filepath.Join(src, name))
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sync := func(selected ...string) {
		t.Helper()
		d.Sync(context.Background(), []string{disk}, selected)
		for range 200 {
			d.mu.Lock()
			busy := d.busy
			d.mu.Unlock()
			if !busy {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("salinan tidak selesai")
	}
	if d.Ready(disk) {
		t.Fatal("tanpa image tidak boleh siap")
	}
	write("vmlinux", "k1")
	write("rootfs.ext4", "r1")
	write("rootfs.ext4.prev", "lama")
	write(versionFile, "v1")
	sync(disk)
	if b, _ := os.ReadFile(filepath.Join(disk, "linux-x64", "rootfs.ext4")); string(b) != "r1" || !d.Ready(disk) || d.Err(disk) != "" {
		t.Fatalf("%q %v %q", b, d.Ready(disk), d.Err(disk))
	}
	if exists := func(p string) bool { _, err := os.Stat(p); return err == nil }; exists(filepath.Join(disk, "linux-x64", "rootfs.ext4.prev")) {
		t.Fatal("versi lama ikut tersalin")
	}
	write("rootfs.ext4", "r2 baru")
	write(versionFile, "v2")
	if d.Ready(disk) {
		t.Fatal("image lama dianggap siap")
	}
	sync(disk)
	if b, _ := os.ReadFile(filepath.Join(disk, "linux-x64", "rootfs.ext4")); string(b) != "r2 baru" || !d.Ready(disk) {
		t.Fatalf("%q", b)
	}
	sync() // tidak dipilih lagi
	if _, err := os.Stat(disk); !os.IsNotExist(err) {
		t.Fatal("salinan tidak dihapus")
	}
}
