package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/UnknowUser0/sky-runner/internal/images"
)

// DiskMirror menyalin image dari disk utama ke disk lain yang dipilih admin. Tiap disk butuh salinan
// sendiri karena rootfs VM adalah hard link, yang tidak bisa menyeberang filesystem.
type DiskMirror struct {
	Main string // direktori images/ di disk utama
	Log  *slog.Logger

	mu   sync.Mutex
	busy bool
	errs map[string]string
}

const sourceFile = ".source" // isi: imageSig asalnya

// imageSig mengenali isi image; "" bila tidak lengkap. Waktu ubah ikut dihitung karena image yang
// dipasang manual tidak punya versi.
func imageSig(dir string) string {
	st, err := os.Stat(filepath.Join(dir, "rootfs.ext4"))
	if err != nil || !HasBaseImage(dir) {
		return ""
	}
	return fmt.Sprintf("%s %d %d", InstalledBaseImage(dir), st.Size(), st.ModTime().Unix())
}

func mirrored(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, sourceFile))
	if err != nil || !HasBaseImage(dir) {
		return ""
	}
	return string(b)
}

// Ready: semua image di disk utama sudah ada di dir dengan isi yang sama.
func (d *DiskMirror) Ready(dir string) bool {
	any := false
	for _, id := range images.All {
		if sig := imageSig(filepath.Join(d.Main, id)); sig != "" {
			if mirrored(filepath.Join(dir, id)) != sig {
				return false
			}
			any = true
		}
	}
	return any
}

// Err adalah kegagalan salin terakhir ke dir, "" bila tidak ada.
func (d *DiskMirror) Err(dir string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.errs[dir]
}

// Sync menyamakan image di dirs yang dipilih, dan menghapusnya dari yang tidak. Langsung kembali;
// salinan berjalan di belakang, satu putaran pada satu waktu.
func (d *DiskMirror) Sync(ctx context.Context, dirs, selected []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.busy {
		return
	}
	d.busy = true
	go func() {
		errs := map[string]string{}
		for _, dir := range dirs {
			if err := d.sync(ctx, dir, slices.Contains(selected, dir)); err != nil && ctx.Err() == nil {
				d.Log.Error("menyiapkan image di disk lain gagal, dicoba lagi", "dir", dir, "err", err)
				errs[dir] = err.Error()
			}
		}
		d.mu.Lock()
		d.busy, d.errs = false, errs
		d.mu.Unlock()
	}()
}

func (d *DiskMirror) sync(ctx context.Context, dir string, selected bool) error {
	if !selected {
		// VM yang masih berjalan memegang hard link sendiri, jadi tidak terganggu.
		return os.RemoveAll(dir)
	}
	var errs []error
	for _, id := range images.All {
		src, dst := filepath.Join(d.Main, id), filepath.Join(dir, id)
		sig := imageSig(src)
		if sig == "" {
			if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
				errs = append(errs, os.RemoveAll(dst))
			}
			continue
		}
		if mirrored(dst) == sig {
			continue
		}
		d.Log.Info("menyalin image ke disk lain", "image", id, "dir", dir)
		if err := copyImage(ctx, src, dst, sig); err != nil {
			errs = append(errs, err)
			continue
		}
		d.Log.Info("image siap di disk lain", "image", id, "dir", dir)
	}
	return errors.Join(errs...)
}

func copyImage(ctx context.Context, src, dst, sig string) error {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return err
	}
	if left, _ := filepath.Glob(filepath.Join(parent, ".cp-*")); left != nil { // sisa agent yang mati di tengah salinan
		for _, p := range left {
			_ = os.RemoveAll(p)
		}
	}
	tmp, err := os.MkdirTemp(parent, ".cp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	files, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, f := range files {
		if !f.Type().IsRegular() || strings.HasPrefix(f.Name(), ".") || strings.HasSuffix(f.Name(), ".prev") {
			continue
		}
		if err := copyFile(ctx, filepath.Join(src, f.Name()), filepath.Join(tmp, f.Name())); err != nil {
			return err
		}
	}
	if imageSig(src) != sig {
		return errors.New("image diperbarui saat sedang disalin")
	}
	if err := os.WriteFile(filepath.Join(tmp, sourceFile), []byte(sig), 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func copyFile(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o444)
	if err != nil {
		return err
	}
	// Per potongan, supaya salinan beberapa GB berhenti saat agent berhenti.
	for err == nil && ctx.Err() == nil {
		_, err = io.CopyN(out, in, 64<<20)
	}
	if errors.Is(err, io.EOF) {
		err = out.Sync() // salinan yang belum tertulis tidak boleh ditandai siap
	} else if err == nil {
		err = ctx.Err()
	}
	return errors.Join(err, out.Close())
}
