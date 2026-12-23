package agent

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/images"
)

// RemoveAfter: jeda sebelum image yang tidak dipilih lagi dihapus dari disk, supaya
// admin yang berubah pikiran tidak perlu mengunduh ulang.
const RemoveAfter = time.Hour

const removeFile = ".remove-at" // isi: waktu hapus (RFC 3339); bertahan lewat restart agent

// WantedImages adalah jawaban controller atas laporan image.
type WantedImages struct {
	BaseImage
	Wanted []string `json:"wanted"`
	Disks  []string `json:"disks"` // disk yang dipilih admin; nil = controller belum mengenalnya
}

// Images melaporkan image di host ini dan mengambil daftar yang dipilih admin.
func (c *HTTPClient) Images(ctx context.Context, have []images.Status) (WantedImages, error) {
	var out WantedImages
	_, err := c.post(ctx, "/agent/v1/images", map[string]any{"images": have}, &out)
	var se *StatusError
	if errors.As(err, &se) && se.Code == http.StatusNotFound {
		// Controller di-rollback ke versi yang hanya mengenal satu image.
		out.Wanted = []string{images.Default}
		out.BaseImage, err = c.BaseImage(ctx)
	}
	return out, err
}

// ImageKeeper menjaga isi Dir/<image> sesuai pilihan admin: mengunduh yang dipilih
// dan menghapus yang sudah satu jam tidak dipilih. Satu unduhan sekaligus.
type ImageKeeper struct {
	Ctrl interface {
		Images(context.Context, []images.Status) (WantedImages, error)
	}
	HTTP *http.Client
	Dir  string
	Arch string // GOARCH host
	Log  *slog.Logger
	// OnDisks dipanggil dengan disk yang dipilih admin, tiap kali controller menjawab.
	OnDisks func(ctx context.Context, selected []string)

	// Hanya disentuh goroutine Run.
	busy   string // image yang sedang diunduh
	cancel context.CancelFunc
	fails  map[string]failure
	now    func() time.Time // diganti test
}

type failure struct {
	msg   string
	retry time.Time
}

type result struct {
	id  string
	err error
}

func (k *ImageKeeper) path(id string) string { return filepath.Join(k.Dir, id) }

// adopt memindahkan image dari layout lama (langsung di Dir) ke Dir/linux-x64.
func (k *ImageKeeper) adopt() error {
	dst := k.path(images.Default)
	if _, err := os.Stat(filepath.Join(k.Dir, "vmlinux")); err != nil {
		return nil
	}
	if err := os.MkdirAll(dst, 0o750); err != nil {
		return err
	}
	// vmlinux terakhir: bila terputus di tengah, start berikutnya melanjutkan.
	for _, f := range []string{"software-list.txt", "software-list.txt.prev", "rootfs.ext4.prev", "vmlinux.prev", "rootfs.ext4", versionFile, "vmlinux"} {
		if err := os.Rename(filepath.Join(k.Dir, f), filepath.Join(dst, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (k *ImageKeeper) status() []images.Status {
	out := []images.Status{}
	for _, id := range images.All {
		s := images.Status{ID: id, Downloading: k.busy == id, Error: k.fails[id].msg}
		if HasBaseImage(k.path(id)) {
			s.Version = cmp.Or(InstalledBaseImage(k.path(id)), "lokal") // dipasang manual
			s.RemoveAt = k.removeAt(id)
		}
		if s.Version != "" || s.Downloading || s.Error != "" {
			out = append(out, s)
		}
	}
	return out
}

func (k *ImageKeeper) removeAt(id string) *time.Time {
	b, err := os.ReadFile(filepath.Join(k.path(id), removeFile))
	if err != nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	if err != nil {
		return nil
	}
	return &t
}

// Run melapor tiap every (dan segera setelah unduhan selesai) sampai ctx selesai.
func (k *ImageKeeper) Run(ctx context.Context, every time.Duration) {
	if err := k.adopt(); err != nil {
		k.Log.Error("memindahkan image lama gagal", "err", err)
	}
	done := make(chan result, 1)
	for ctx.Err() == nil {
		// Tanpa jawaban controller tidak ada yang diunduh atau dihapus.
		if want, err := k.Ctrl.Images(ctx, k.status()); err != nil {
			k.Log.Warn("laporan image gagal", "err", err)
		} else {
			if want.Disks != nil && k.OnDisks != nil {
				k.OnDisks(ctx, want.Disks)
			}
			if k.apply(ctx, want, done) {
				continue // keadaan berubah: laporkan sekarang
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(every):
		case r := <-done:
			k.finish(ctx, r)
		}
	}
	if k.cancel != nil {
		k.cancel()
	}
}

func (k *ImageKeeper) finish(ctx context.Context, r result) {
	k.cancel()
	k.busy, k.cancel = "", nil
	delete(k.fails, r.id)
	if r.err != nil && !errors.Is(r.err, context.Canceled) {
		k.Log.Error("unduh image gagal, dicoba lagi 1 menit", "image", r.id, "err", r.err)
		if k.fails == nil {
			k.fails = map[string]failure{}
		}
		k.fails[r.id] = failure{r.err.Error(), k.time().Add(time.Minute)}
	}
}

func (k *ImageKeeper) time() time.Time {
	if k.now != nil {
		return k.now()
	}
	return time.Now()
}

// apply menyamakan disk dengan pilihan admin; true bila keadaan yang dilaporkan berubah.
func (k *ImageKeeper) apply(ctx context.Context, want WantedImages, done chan<- result) (changed bool) {
	for _, id := range images.All {
		dir, marker := k.path(id), filepath.Join(k.path(id), removeFile)
		if slices.Contains(want.Wanted, id) {
			if os.Remove(marker) == nil {
				changed = true // dipilih lagi sebelum satu jam
			}
			have := InstalledBaseImage(dir)
			current := HasBaseImage(dir) && (want.Version == "" || have == want.Version)
			if current || k.busy != "" || k.time().Before(k.fails[id].retry) {
				continue
			}
			files := images.Files(k.Arch, id)
			if files == nil {
				continue // controller sudah menolaknya; jaga-jaga
			}
			dctx, cancel := context.WithCancel(ctx)
			k.busy, k.cancel, changed = id, cancel, true
			go func() {
				_, err := SyncBaseImage(dctx, k.HTTP, dir, files, want.BaseImage, k.Log)
				done <- result{id, err}
			}()
			continue
		}
		if _, ok := k.fails[id]; ok {
			delete(k.fails, id)
			changed = true
		}
		if k.busy == id {
			k.cancel() // sisa unduhan dibersihkan SyncBaseImage; hasilnya lewat done
			continue
		}
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		at := k.removeAt(id)
		switch {
		case HasBaseImage(dir) && at == nil:
			t := k.time().Add(RemoveAfter).UTC()
			if err := os.WriteFile(marker, []byte(t.Format(time.RFC3339)), 0o644); err != nil {
				k.Log.Error("menjadwalkan hapus image gagal", "image", id, "err", err)
				continue
			}
			k.Log.Info("image tidak dipilih lagi, dihapus nanti", "image", id, "at", t)
			changed = true
		case at == nil || !k.time().Before(*at): // sisa unduhan yang dibatalkan, atau waktunya habis
			// VM yang masih berjalan memegang hard link sendiri, jadi tidak terganggu.
			if err := os.RemoveAll(dir); err != nil {
				k.Log.Error("hapus image gagal", "image", id, "err", err)
				continue
			}
			k.Log.Info("image dihapus", "image", id)
			changed = true
		}
	}
	return changed
}
