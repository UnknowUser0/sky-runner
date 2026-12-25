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
	"sync"

	"github.com/UnknowUser0/sky-runner/internal/images"
)

// BaseImage adalah versi base image VM yang diminta controller. URL adalah
// direktori berisi SHA256SUMS dan file di images.Files (layout aset GitHub Release
// sky-runner). Version kosong = controller tidak
// mengatur base image (build dev); agent memakai yang sudah ada di disk.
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
func SyncBaseImage(ctx context.Context, hc *http.Client, dir string, files []images.File, want BaseImage, log *slog.Logger) (bool, error) {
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
	log.Info("mengunduh base image", "image", filepath.Base(dir), "version", want.Version, "url", base)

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

	for _, f := range files {
		want, ok := sums[f.Remote]
		if !ok {
			return false, fmt.Errorf("SHA256SUMS tidak memuat %s", f.Remote)
		}
		if err := download(ctx, hc, base+"/"+f.Remote, filepath.Join(tmp, f.Local), want, strings.HasSuffix(f.Remote, ".gz")); err != nil {
			return false, fmt.Errorf("%s: %w", f.Remote, err)
		}
	}
	// Versi dihapus dulu: bila proses mati di tengah penukaran, sinkron
	// berikutnya mengulang dari awal alih-alih percaya pada campuran file.
	if err := os.Remove(filepath.Join(dir, versionFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, f := range files {
		dst := filepath.Join(dir, f.Local)
		if _, err := os.Stat(dst); err == nil {
			_ = os.Remove(dst + ".prev")
			if err := os.Link(dst, dst+".prev"); err != nil {
				return false, err
			}
		}
		if err := os.Rename(filepath.Join(tmp, f.Local), dst); err != nil {
			return false, err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, versionFile), []byte(want.Version+"\n"), 0o644); err != nil {
		return false, err
	}
	log.Info("base image terpasang", "image", filepath.Base(dir), "version", want.Version)
	return true, nil
}

// ImageVersions menyediakan base image untuk sandbox yang dipulihkan dari cadangan host lain.
type ImageVersions struct {
	HTTP *http.Client
	Dir  string // sama dengan ImageKeeper.Dir
	Arch string
	Log  *slog.Logger
	mu   sync.Mutex
}

// Get mengembalikan direktori base image id versi want: yang terpasang bila versinya sama, atau salinan di
// <id>@<versi> yang diunduh sekali. Runtime menghapus salinan itu saat agent mulai; VM memegang hard link sendiri.
func (v *ImageVersions) Get(ctx context.Context, id string, want BaseImage) (string, error) {
	files := images.Files(v.Arch, id)
	if files == nil || want.Version == "" || filepath.Base(want.Version) != want.Version {
		return "", errors.New("tidak bisa dijalankan di host ini")
	}
	if dir := filepath.Join(v.Dir, id); InstalledBaseImage(dir) == want.Version && HasBaseImage(dir) {
		return dir, nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	dir := filepath.Join(v.Dir, id+"@"+want.Version)
	_, err := SyncBaseImage(ctx, v.HTTP, dir, files, want, v.Log)
	return dir, err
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
