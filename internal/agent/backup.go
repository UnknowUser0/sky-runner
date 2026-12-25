package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/UnknowUser0/sky-runner/internal/s3"
)

// Cadangan sandbox: disknya dipotong per chunkSize, tiap potongan bernama sha256 isinya. Yang sudah ada di
// cadangan sebelumnya tidak diunggah lagi, dan yang kosong dilewati. Isinya berpindah langsung antara host dan
// bucket lewat alamat bertanda tangan dari controller.

// chunkSize tidak boleh diubah: cadangan yang sudah ada dibaca dengan ukuran ini.
const chunkSize = 64 << 20

// backupRetry: jeda sebelum cadangan yang gagal dicoba lagi.
const backupRetry = time.Minute

// Backup adalah isi satu cadangan. ImageURL hanya terisi saat memulihkan.
type Backup struct {
	ImageVersion string   `json:"image_version"`
	Size         int64    `json:"size"`
	Chunks       []string `json:"chunks"` // sha256 berurutan; "" = potongan kosong
	ImageURL     string   `json:"image_url,omitempty"`
}

func (c *HTTPClient) chunkURL(ctx context.Context, path, chunk string) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	_, err := c.post(ctx, path, map[string]string{"chunk": chunk}, &out)
	return out.URL, err
}

// UploadURL kosong bila potongan ini sudah ada di cadangan.
func (c *HTTPClient) UploadURL(ctx context.Context, id, chunk string) (string, error) {
	return c.chunkURL(ctx, "/agent/v1/vms/"+id+"/backup/chunk", chunk)
}

func (c *HTTPClient) DownloadURL(ctx context.Context, id, chunk string) (string, error) {
	return c.chunkURL(ctx, "/agent/v1/vms/"+id+"/restore/chunk", chunk)
}

func (c *HTTPClient) SaveBackup(ctx context.Context, id string, b Backup) error {
	_, err := c.post(ctx, "/agent/v1/vms/"+id+"/backup", b, nil)
	return err
}

func (c *HTTPClient) BackupFailed(ctx context.Context, id, reason string) error {
	_, err := c.post(ctx, "/agent/v1/vms/"+id+"/backup", map[string]string{"error": reason}, nil)
	return err
}

func (c *HTTPClient) RestoreInfo(ctx context.Context, id string) (b Backup, err error) {
	_, err = c.post(ctx, "/agent/v1/vms/"+id+"/restore", struct{}{}, &b)
	return b, err
}

// backupWorkers: potongan yang dikerjakan bersamaan dalam satu cadangan. Tiap pekerja menampung satu potongan
// terkompresi di RAM (paling banyak chunkSize), jadi jumlahnya dibatasi.
func backupWorkers(cpus int) int { return min(4, max(1, cpus/2)) }

// backupJob: cadangan yang sedang berjalan. Satu pada satu waktu, supaya tidak mengganggu VM lain.
type backupJob struct {
	id     string
	cancel context.CancelFunc
	done   chan struct{}
}

// startBackup memulai cadangan pertama di ids yang bisa dikerjakan sekarang.
func (m *Manager) startBackup(parent context.Context, ids []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.backup != nil || parent.Err() != nil {
		return
	}
	for _, id := range ids {
		if m.vms[id] != nil || time.Now().Before(m.backupAfter[id]) {
			continue
		}
		ctx, cancel := context.WithCancel(parent)
		j := &backupJob{id: id, cancel: cancel, done: make(chan struct{})}
		m.backup = j
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			defer close(j.done)
			defer cancel()
			started := time.Now()
			err := m.runBackup(ctx, id)
			m.mu.Lock()
			m.backup = nil
			delete(m.backupAfter, id)
			if err != nil && ctx.Err() == nil {
				m.backupAfter[id] = time.Now().Add(backupRetry)
			}
			m.mu.Unlock()
			switch {
			case err == nil:
				m.Log.Info("sandbox dicadangkan", "vm", id, "lama", time.Since(started).Round(time.Second))
			case ctx.Err() != nil: // sandbox dibangunkan atau agent berhenti; diulang setelah tidur lagi
			default:
				m.Log.Warn("cadangan sandbox gagal, dicoba lagi", "vm", id, "err", err)
				if err := m.Ctrl.BackupFailed(ctx, id, err.Error()); err != nil {
					m.Log.Warn("laporan cadangan gagal", "vm", id, "err", err)
				}
			}
		}()
		return
	}
}

// stopBackup menghentikan cadangan id dan menunggunya: disknya akan segera dipakai atau dihapus.
func (m *Manager) stopBackup(id string) {
	m.mu.Lock()
	j := m.backup
	m.mu.Unlock()
	if j != nil && j.id == id {
		j.cancel()
		<-j.done
	}
}

func (m *Manager) runBackup(ctx context.Context, id string) error {
	path, version, err := m.RT.Disk(id)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	b := Backup{ImageVersion: version, Size: fi.Size()}
	b.Chunks = make([]string, (b.Size+chunkSize-1)/chunkSize)
	n := backupWorkers(runtime.NumCPU())
	// Wadah dipakai ulang dan sudah seukuran satu potongan: yang tumbuh sendiri memakai RAM berkali lipat.
	bufs := make(chan *bytes.Buffer, n)
	for range n {
		bufs <- bytes.NewBuffer(make([]byte, 0, chunkSize+1<<20))
	}
	defer debug.FreeOSMemory() // wadahnya langsung kembali ke sistem
	var sent sync.Map
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(n)
	for i := range b.Chunks {
		off := int64(i) * chunkSize
		part := io.NewSectionReader(f, off, min(chunkSize, b.Size-off))
		if hole(f, off, off+part.Size()) {
			continue
		}
		g.Go(func() error {
			sum, err := hashChunk(gctx, part)
			if err != nil {
				return err
			}
			b.Chunks[i] = sum
			if _, dup := sent.LoadOrStore(sum, true); sum == "" || dup {
				return nil
			}
			gz := <-bufs
			defer func() { bufs <- gz }()
			return m.upload(gctx, id, sum, part, gz)
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	return m.Ctrl.SaveBackup(ctx, id, b)
}

// hole: tidak ada data di [from, to) berkas sparse ini. Kalau tidak bisa dipastikan, isinya dibaca biasa.
func hole(f *os.File, from, to int64) bool {
	const seekData = 3 // SEEK_DATA di Linux
	next, err := f.Seek(from, seekData)
	return (err == nil && next >= to) || errors.Is(err, syscall.ENXIO)
}

// hashChunk mengembalikan sha256 isi r, atau "" bila semuanya nol.
func hashChunk(ctx context.Context, r io.Reader) (string, error) {
	h, buf, zero := sha256.New(), make([]byte, blockSize), true
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, err := io.ReadFull(r, buf)
		zero = zero && isZero(buf[:n])
		h.Write(buf[:n])
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	if zero {
		return "", nil
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// blockSize: satuan baca, dan satuan bagian kosong yang tidak ditulis saat memulihkan.
const blockSize = 64 << 10

var zeros [blockSize]byte

func isZero(b []byte) bool { return bytes.Equal(b, zeros[:len(b)]) }

func (m *Manager) upload(ctx context.Context, id, sum string, part *io.SectionReader, gz *bytes.Buffer) error {
	gz.Reset() // S3 menuntut Content-Length, jadi hasil kompresinya ditampung dulu
	return retry(ctx, func() error {
		u, err := m.Ctrl.UploadURL(ctx, id, sum)
		if err != nil || u == "" {
			return err
		}
		if gz.Len() == 0 {
			zw, _ := gzip.NewWriterLevel(gz, gzip.BestSpeed)
			if _, err := io.Copy(zw, io.NewSectionReader(part, 0, part.Size())); err != nil {
				return err
			}
			if err := zw.Close(); err != nil {
				return err
			}
		}
		resp, err := m.object(ctx, http.MethodPut, u, bytes.NewReader(gz.Bytes()))
		if err != nil {
			return err
		}
		return resp.Body.Close()
	})
}

// object memanggil alamat bertanda tangan. Alamatnya tidak pernah ikut di pesan kesalahan.
func (m *Manager) object(ctx context.Context, method, u string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, s3.HideURL(err)
	}
	resp, err := m.Objects.Do(req)
	if err != nil {
		return nil, fmt.Errorf("penyimpanan cadangan: %w", s3.HideURL(err))
	}
	if resp.StatusCode/100 != 2 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, s3.StatusError(method, resp.Status, b)
	}
	return resp, nil
}

// retry mencoba tiga kali; penolakan controller (4xx) tidak diulang.
func retry(ctx context.Context, f func() error) (err error) {
	for i := range 3 {
		if i > 0 {
			sleep(ctx, time.Duration(i)*2*time.Second)
		}
		if err = f(); err == nil || ctx.Err() != nil {
			return err
		}
		if se, ok := errors.AsType[*StatusError](err); ok && se.Code < 500 {
			return err
		}
	}
	return err
}

// restore menyiapkan disk sandbox s dari cadangannya. Base image-nya versi yang dipakai sandbox itu, yang bisa
// berbeda dari yang terpasang di host ini.
func (m *Manager) restore(ctx context.Context, s Spec) error {
	b, err := m.Ctrl.RestoreInfo(ctx, s.ID)
	if err != nil {
		return err
	}
	dir, err := m.Image(ctx, s.Image, BaseImage{Version: b.ImageVersion, URL: b.ImageURL})
	if err != nil {
		return fmt.Errorf("base image %s: %w", b.ImageVersion, err)
	}
	if err := m.RT.Destroy(s.ID); err != nil { // sisa percobaan sebelumnya
		return err
	}
	path, err := m.RT.Restore(s, dir)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Truncate(b.Size); err != nil {
		return err
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for i, sum := range b.Chunks {
		if sum != "" {
			g.Go(func() error {
				off := int64(i) * chunkSize
				return retry(gctx, func() error { return m.download(gctx, s.ID, sum, f, off, min(chunkSize, b.Size-off)) })
			})
		}
	}
	if err := g.Wait(); err != nil {
		return err
	}
	return f.Sync()
}

func (m *Manager) download(ctx context.Context, id, sum string, f *os.File, off, size int64) error {
	u, err := m.Ctrl.DownloadURL(ctx, id, sum)
	if err != nil {
		return err
	}
	resp, err := m.object(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	h, buf, n := sha256.New(), make([]byte, blockSize), int64(0)
	for {
		k, err := io.ReadFull(zr, buf)
		if n+int64(k) > size {
			return errors.New("potongan cadangan lebih besar dari seharusnya")
		}
		h.Write(buf[:k])
		if !isZero(buf[:k]) { // disknya tetap sparse
			if _, err := f.WriteAt(buf[:k], off+n); err != nil {
				return err
			}
		}
		n += int64(k)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != sum {
		return errors.New("isi potongan cadangan tidak cocok dengan checksum-nya")
	}
	return nil
}
