package agent

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/images"
)

// Siklus lengkap: layout lama diadopsi, image baru diunduh, yang tidak dipilih
// dihapus setelah satu jam, dan memilihnya lagi membatalkan penghapusan.
func TestImageKeeper(t *testing.T) {
	rel := &fakeRelease{}
	rel.set("kernel", "rootfs")
	srv := httptest.NewTLSServer(rel)
	defer srv.Close()
	dir := t.TempDir()
	for f, s := range map[string]string{"vmlinux": "k0", "rootfs.ext4": "r0", versionFile: "v1"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	k := &ImageKeeper{HTTP: srv.Client(), Dir: dir, Arch: "amd64", now: func() time.Time { return now },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ctx := context.Background()
	done := make(chan result, 1)
	apply := func(version string, wanted ...string) bool {
		return k.apply(ctx, WantedImages{BaseImage: BaseImage{version, srv.URL}, Wanted: wanted}, done)
	}
	state := func() images.Status {
		t.Helper()
		s := k.status()
		if len(s) != 1 || s[0].ID != images.LinuxX64 {
			t.Fatalf("status = %+v", s)
		}
		return s[0]
	}

	if err := k.adopt(); err != nil {
		t.Fatal(err)
	}
	if s := state(); s.Version != "v1" || apply("v1", images.LinuxX64) {
		t.Fatalf("image lama harus dipakai tanpa unduh ulang: %+v", s)
	}

	// Tidak dipilih: dijadwalkan, bertahan 59 menit, dibatalkan saat dipilih lagi.
	if !apply("v1") || state().RemoveAt == nil {
		t.Fatal("harus dijadwalkan untuk dihapus")
	}
	now = now.Add(59 * time.Minute)
	if apply("v1") || state().Version != "v1" {
		t.Fatal("belum satu jam: image harus tetap ada")
	}
	if !apply("v1", images.LinuxX64) || state().RemoveAt != nil {
		t.Fatal("dipilih lagi: penghapusan harus batal")
	}

	// Timer mulai dari nol lagi, lalu image dihapus.
	apply("v1")
	now = now.Add(59 * time.Minute)
	apply("v1")
	if state().Version != "v1" {
		t.Fatal("timer lama tidak boleh terpakai")
	}
	now = now.Add(2 * time.Minute)
	if !apply("v1") || len(k.status()) != 0 {
		t.Fatal("setelah satu jam image harus terhapus")
	}

	// Dipilih lagi: diunduh. Gagal unduh dicatat dan tidak langsung diulang.
	rel.files["vmlinux"] = []byte("disusupi")
	if !apply("v2", images.LinuxX64) || !state().Downloading {
		t.Fatal("harus mengunduh")
	}
	k.finish(ctx, <-done)
	if state().Error == "" || state().Version != "" || apply("v2", images.LinuxX64) {
		t.Fatalf("unduhan gagal: %+v", state())
	}
	rel.set("kernel", "rootfs")
	now = now.Add(2 * time.Minute)
	apply("v2", images.LinuxX64)
	k.finish(ctx, <-done)
	if s := state(); s.Version != "v2" || s.Error != "" || s.Downloading {
		t.Fatalf("setelah unduh ulang: %+v", s)
	}

	// Dibatalkan di tengah unduhan: tidak ada sisa di disk.
	if err := os.RemoveAll(k.path(images.LinuxX64)); err != nil {
		t.Fatal(err)
	}
	apply("v2", images.LinuxX64)
	apply("v2")
	r := <-done
	k.finish(ctx, r)
	apply("v2")
	if r.err != nil { // sempat selesai sebelum dibatalkan: boleh, akan dihapus lewat timer
		if _, err := os.Stat(k.path(images.LinuxX64)); !os.IsNotExist(err) {
			t.Fatalf("sisa unduhan: %v", err)
		}
	}
}
