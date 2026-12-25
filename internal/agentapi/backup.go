package agentapi

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/UnknowUser0/sky-runner/internal/s3"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// Cadangan sandbox: agent memindahkan isinya langsung ke dan dari bucket lewat alamat bertanda tangan per
// potongan. Kunci bucket tetap di sini, dan sebuah host hanya mendapat alamat untuk sandbox yang dipegangnya.
type Backups struct {
	Store  *store.Store
	Bucket *s3.Bucket
	// ImageURL: sumber base image, memuat {version}. Host pengganti mungkin memakai versi lain.
	ImageURL string

	// Satu perubahan bucket pada satu waktu per sandbox: pembuangan potongan lama tidak boleh bertemu
	// potongan baru yang belum tercatat.
	locks sync.Map
}

func (b *Backups) lock(id string) func() {
	v, _ := b.locks.LoadOrStore(id, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func objectPrefix(id string) string { return "sandboxes/" + id + "/" }

var (
	chunkHash    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	imageVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
)

// backupChunk: alamat unggah satu potongan, kosong bila potongan itu sudah ada.
func (a *API) backupChunk(w http.ResponseWriter, r *http.Request) {
	id, chunk, ok := chunkOf(w, r)
	if !ok {
		return
	}
	defer a.Backups.lock(id)()
	needed, err := a.Store.BackupNeeds(r.Context(), hostID(r), id, chunk)
	if err != nil {
		a.storeError(w, "cadangan sandbox", err)
		return
	}
	u := ""
	if needed {
		u = a.Backups.Bucket.Presign(http.MethodPut, objectPrefix(id)+chunk, store.BackupURLTTL)
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": u})
}

func chunkOf(w http.ResponseWriter, r *http.Request) (id, chunk string, ok bool) {
	var req struct {
		Chunk string `json:"chunk"`
	}
	if !decode(w, r, &req) {
		return "", "", false
	}
	if !chunkHash.MatchString(req.Chunk) {
		http.Error(w, "potongan tidak valid", http.StatusBadRequest)
		return "", "", false
	}
	return r.PathValue("id"), req.Chunk, true
}

// backupSave: semua potongan sudah terunggah, atau cadangannya gagal.
func (a *API) backupSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		store.Backup
		Error string `json:"error"`
	}
	if !decodeMax(w, r, &req, 4<<20) {
		return
	}
	ctx, id := r.Context(), r.PathValue("id")
	if req.Error != "" {
		a.Log.Warn("cadangan sandbox gagal", "host", hostID(r), "sandbox", id, "err", req.Error)
		if err := a.Store.BackupFailed(ctx, hostID(r), id, req.Error); err != nil {
			a.storeError(w, "cadangan sandbox", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	valid := imageVersion.MatchString(req.ImageVersion) && req.Size > 0 && len(req.Chunks) > 0
	for _, c := range req.Chunks {
		valid = valid && (c == "" || chunkHash.MatchString(c))
	}
	if !valid {
		http.Error(w, "cadangan tidak valid", http.StatusBadRequest)
		return
	}
	defer a.Backups.lock(id)()
	extra, err := a.Backups.Bucket.List(ctx, objectPrefix(id))
	if err != nil {
		a.Log.Error("daftar cadangan gagal", "sandbox", id, "err", err)
		http.Error(w, "penyimpanan cadangan tidak bisa dibaca", http.StatusBadGateway)
		return
	}
	have := len(extra)
	keep := map[string]bool{}
	for _, c := range req.Chunks {
		if c == "" {
			continue
		}
		k := objectPrefix(id) + c
		if !extra[k] && !keep[k] {
			if err := a.Store.BackupBroken(ctx, id, c); err != nil {
				a.storeError(w, "cadangan sandbox", err)
				return
			}
			http.Error(w, "ada potongan yang belum terunggah", http.StatusConflict)
			return
		}
		keep[k] = true
		delete(extra, k)
	}
	if err := a.Store.SaveBackup(ctx, hostID(r), id, req.Backup); err != nil {
		a.storeError(w, "cadangan sandbox", err)
		return
	}
	old := make([]string, 0, len(extra))
	for k := range extra {
		old = append(old, k)
	}
	if err := a.Backups.Bucket.Delete(ctx, old); err != nil { // dicoba lagi pada cadangan berikutnya
		a.Log.Warn("hapus potongan lama gagal", "sandbox", id, "err", err)
	}
	a.Log.Info("sandbox dicadangkan", "host", hostID(r), "sandbox", id, "potongan", len(keep), "objek", have, "dibuang", len(old))
	w.WriteHeader(http.StatusNoContent)
}

// restoreInfo: isi cadangan yang sedang dipulihkan host ini.
func (a *API) restoreInfo(w http.ResponseWriter, r *http.Request) {
	b, err := a.Store.RestoringBackup(r.Context(), hostID(r), r.PathValue("id"))
	if err != nil {
		a.storeError(w, "pulihkan sandbox", err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		store.Backup
		ImageURL string `json:"image_url"`
	}{b, strings.ReplaceAll(a.Backups.ImageURL, "{version}", b.ImageVersion)})
}

func (a *API) restoreChunk(w http.ResponseWriter, r *http.Request) {
	id, chunk, ok := chunkOf(w, r)
	if !ok {
		return
	}
	if _, err := a.Store.RestoringBackup(r.Context(), hostID(r), id); err != nil {
		a.storeError(w, "pulihkan sandbox", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": a.Backups.Bucket.Presign(http.MethodGet, objectPrefix(id)+chunk, store.BackupURLTTL)})
}

// Purge menghapus cadangan sandbox yang sudah tidak ada.
func (b *Backups) Purge(ctx context.Context) (int64, error) {
	ids, err := b.Store.BackupsToPurge(ctx)
	if err != nil {
		return 0, err
	}
	for i, id := range ids {
		found, err := b.Bucket.List(ctx, objectPrefix(id))
		if err != nil {
			return int64(i), err
		}
		keys := make([]string, 0, len(found))
		for k := range found {
			keys = append(keys, k)
		}
		if err := b.Bucket.Delete(ctx, keys); err != nil {
			return int64(i), err
		}
		if err := b.Store.BackupPurged(ctx, id); err != nil {
			return int64(i), err
		}
		b.locks.Delete(id)
	}
	return int64(len(ids)), nil
}
