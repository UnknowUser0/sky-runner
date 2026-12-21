package agent

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BaseImage adalah versi base image VM yang diminta controller. URL adalah
// direktori berisi SHA256SUMS, vmlinux, rootfs.ext4.gz, dan software-list.txt
// (layout aset GitHub Release sky-runner). Version kosong = controller tidak
// mengatur base image; agent memakai yang sudah ada di disk (mis. hasil
// image-builder lokal).
type BaseImage struct {
	Version string `json:"version"`
	URL     string `json:"url"`
}

// BaseImage menanyakan versi base image yang harus dipakai host ini.
func (c *HTTPClient) BaseImage(ctx context.Context) (BaseImage, error) {
	var out BaseImage
	_, err := c.post(ctx, "/agent/v1/base-image", map[string]string{}, &out)
	return out, err
}

const versionFile = ".version"

// imageFiles: nama di rilis -> nama terpasang. rootfs dikompres gzip di rilis
// (aset rilis GitHub maksimal 2 GiB per file) dan diekstrak saat diunduh.
var imageFiles = []struct{ remote, local string }{
	{"vmlinux", "vmlinux"},
	{"rootfs.ext4.gz", "rootfs.ext4"},
	{"software-list.txt", "software-list.txt"},
}

// InstalledBaseImage membaca versi base image yang terpasang ("" bila belum ada).
func InstalledBaseImage(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, versionFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// HasBaseImage: vmlinux dan rootfs.ext4 ada di dir.
func HasBaseImage(dir string) bool {
	for _, f := range []string{"vmlinux", "rootfs.ext4"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}

// SyncBaseImage memastikan base image versi want terpasang di dir. Hanya
// mengunduh bila versinya berbeda, jadi cukup sekali per versi. Setiap file
// diverifikasi sha256 terhadap SHA256SUMS rilis sebelum dipasang; versi lama
// disimpan sebagai *.prev (hard link). VM yang sedang berjalan memegang hard
// link ke inode lama, jadi penukaran aman di tengah jalan.
func SyncBaseImage(ctx context.Context, hc *http.Client, dir string, want BaseImage, log *slog.Logger) (bool, error) {
	if want.Version == "" {
		if !HasBaseImage(dir) {
			return false, errors.New("controller tidak menetapkan versi base image dan belum ada base image lokal")
		}
		return false, nil
	}
	if InstalledBaseImage(dir) == want.Version && HasBaseImage(dir) {
		return false, nil
	}
	if !strings.HasPrefix(want.URL, "https://") {
		return false, fmt.Errorf("URL base image harus https: %q", want.URL)
	}
	base := strings.TrimRight(want.URL, "/")
	log.Info("mengunduh base image", "version", want.Version, "url", base)

	sums, err := fetchSums(ctx, hc, base+"/SHA256SUMS")
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return false, err
	}
	// Unduh ke direktori sementara di filesystem yang sama: rename atomik, dan
	// file setengah jadi tidak pernah terlihat sebagai base image.
	tmp, err := os.MkdirTemp(dir, ".dl-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(tmp)

	for _, f := range imageFiles {
		want, ok := sums[f.remote]
		if !ok {
			return false, fmt.Errorf("SHA256SUMS tidak memuat %s", f.remote)
		}
		if err := download(ctx, hc, base+"/"+f.remote, filepath.Join(tmp, f.local), want, strings.HasSuffix(f.remote, ".gz")); err != nil {
			return false, fmt.Errorf("%s: %w", f.remote, err)
		}
	}
	// Versi dihapus dulu: bila proses mati di tengah penukaran, sinkron
	// berikutnya mengulang dari awal alih-alih percaya pada campuran file.
	if err := os.Remove(filepath.Join(dir, versionFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, f := range imageFiles {
		dst := filepath.Join(dir, f.local)
		if _, err := os.Stat(dst); err == nil {
			_ = os.Remove(dst + ".prev")
			if err := os.Link(dst, dst+".prev"); err != nil {
				return false, err
			}
		}
		if err := os.Rename(filepath.Join(tmp, f.local), dst); err != nil {
			return false, err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, versionFile), []byte(want.Version+"\n"), 0o644); err != nil {
		return false, err
	}
	log.Info("base image terpasang", "version", want.Version)
	return true, nil
}

func get(ctx context.Context, hc *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

// fetchSums membaca format sha256sum: "<hex>  <nama>" per baris.
func fetchSums(ctx context.Context, hc *http.Client, url string) (map[string]string, error) {
	resp, err := get(ctx, hc, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	sums := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 64<<10))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && len(f[0]) == 64 {
			sums[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return sums, sc.Err()
}

// download menulis url ke dst (mode 0444) dan memastikan sha256 dari byte yang
// diunduh sama dengan want. Untuk .gz, hash dihitung atas data terkompresi
// (yang tercantum di SHA256SUMS) sambil diekstrak, sehingga data tidak ditulis dua kali.
func download(ctx context.Context, hc *http.Client, url, dst, want string, gz bool) error {
	resp, err := get(ctx, hc, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	h := sha256.New()
	var src io.Reader = io.TeeReader(resp.Body, h)
	if gz {
		zr, err := gzip.NewReader(src)
		if err != nil {
			return err
		}
		defer zr.Close()
		src = zr
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o444)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return err
	}
	// Habiskan sisa body (trailer gzip) supaya hash mencakup seluruh file.
	if _, err := io.Copy(io.Discard, io.TeeReader(resp.Body, h)); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("checksum tidak cocok (rilis %s, unduhan %s)", want, got)
	}
	return nil
}

// KeepBaseImage menyinkronkan base image saat start (memblokir sampai ada
// image yang bisa dipakai) lalu memeriksa ulang setiap interval.
type KeepBaseImage struct {
	Ctrl interface {
		BaseImage(context.Context) (BaseImage, error)
	}
	HTTP     *http.Client
	Dir      string
	Interval time.Duration
	Log      *slog.Logger
}

func (k *KeepBaseImage) once(ctx context.Context) error {
	want, err := k.Ctrl.BaseImage(ctx)
	if err != nil {
		return fmt.Errorf("tanya versi base image: %w", err)
	}
	_, err = SyncBaseImage(ctx, k.HTTP, k.Dir, want, k.Log)
	return err
}

// Ready memblokir sampai base image terpasang, mencoba ulang tiap 30 detik.
func (k *KeepBaseImage) Ready(ctx context.Context) error {
	for {
		err := k.once(ctx)
		if err == nil {
			return nil
		}
		k.Log.Error("base image belum siap, coba lagi 30 detik", "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(30 * time.Second):
		}
	}
}

// Loop memeriksa pembaruan versi di latar belakang sampai ctx selesai.
func (k *KeepBaseImage) Loop(ctx context.Context) {
	t := time.NewTicker(k.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := k.once(ctx); err != nil {
				k.Log.Error("pembaruan base image gagal; tetap memakai versi terpasang", "err", err)
			}
		}
	}
}
