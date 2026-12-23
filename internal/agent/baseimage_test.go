package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/UnknowUser0/sky-runner/internal/images"
)

// fakeRelease menyajikan layout aset rilis: SHA256SUMS + file.
type fakeRelease struct {
	files map[string][]byte
	gets  atomic.Int32
}

func (f *fakeRelease) set(kernel, rootfs string) {
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write([]byte(rootfs))
	w.Close()
	f.files = map[string][]byte{"vmlinux": []byte(kernel), "rootfs.ext4.gz": gz.Bytes(), "software-list.txt": []byte("pkgs")}
	var sums bytes.Buffer
	for _, n := range []string{"vmlinux", "rootfs.ext4.gz", "software-list.txt"} {
		s := sha256.Sum256(f.files[n])
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(s[:]), n)
	}
	f.files["SHA256SUMS"] = sums.Bytes()
}

func (f *fakeRelease) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.gets.Add(1)
	b, ok := f.files[filepath.Base(r.URL.Path)]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Write(b)
}

func TestSyncBaseImage(t *testing.T) {
	rel := &fakeRelease{}
	rel.set("kernel-1", "rootfs-1")
	srv := httptest.NewTLSServer(rel)
	defer srv.Close()
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(dir, n)); return string(b) }

	changed, err := SyncBaseImage(ctx, srv.Client(), dir, images.Files("amd64", images.LinuxX64), BaseImage{"v1", srv.URL + "/v1"}, log)
	if err != nil || !changed || read("vmlinux") != "kernel-1" || read("rootfs.ext4") != "rootfs-1" || InstalledBaseImage(dir) != "v1" {
		t.Fatalf("sinkron pertama: changed=%v err=%v rootfs=%q", changed, err, read("rootfs.ext4"))
	}
	if fi, _ := os.Stat(filepath.Join(dir, "rootfs.ext4")); fi.Mode().Perm() != 0o444 {
		t.Fatalf("mode rootfs = %v", fi.Mode().Perm())
	}

	before := rel.gets.Load()
	if changed, err := SyncBaseImage(ctx, srv.Client(), dir, images.Files("amd64", images.LinuxX64), BaseImage{"v1", srv.URL + "/v1"}, log); err != nil || changed || rel.gets.Load() != before {
		t.Fatalf("versi sama tidak boleh mengunduh ulang: changed=%v err=%v", changed, err)
	}

	// Rilis rusak: checksum tidak cocok, image lama tetap terpasang.
	rel.set("kernel-2", "rootfs-2")
	rel.files["vmlinux"] = []byte("disusupi")
	if _, err := SyncBaseImage(ctx, srv.Client(), dir, images.Files("amd64", images.LinuxX64), BaseImage{"v2", srv.URL + "/v2"}, log); err == nil {
		t.Fatal("checksum salah harus ditolak")
	}
	if read("vmlinux") != "kernel-1" || InstalledBaseImage(dir) != "v1" {
		t.Fatalf("image lama harus utuh: %q %q", read("vmlinux"), InstalledBaseImage(dir))
	}

	rel.set("kernel-2", "rootfs-2")
	if changed, err := SyncBaseImage(ctx, srv.Client(), dir, images.Files("amd64", images.LinuxX64), BaseImage{"v2", srv.URL + "/v2"}, log); err != nil || !changed {
		t.Fatalf("versi baru: %v %v", changed, err)
	}
	if read("rootfs.ext4") != "rootfs-2" || read("rootfs.ext4.prev") != "rootfs-1" || InstalledBaseImage(dir) != "v2" {
		t.Fatalf("penukaran versi salah")
	}
	if m, _ := filepath.Glob(filepath.Join(dir, ".dl-*")); len(m) != 0 {
		t.Fatalf("direktori sementara tertinggal: %v", m)
	}

	if _, err := SyncBaseImage(ctx, srv.Client(), dir, images.Files("amd64", images.LinuxX64), BaseImage{"v3", "http://contoh/v3"}, log); err == nil {
		t.Fatal("URL non-https harus ditolak")
	}
	if _, err := SyncBaseImage(ctx, srv.Client(), t.TempDir(), nil, BaseImage{}, log); err == nil {
		t.Fatal("tanpa versi dan tanpa image lokal harus error")
	}
}
