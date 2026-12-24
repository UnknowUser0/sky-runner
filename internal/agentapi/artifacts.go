package agentapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/images"
)

// Artifacts menyajikan binary sky-agent ke installer host agent, supaya host
// agent tidak butuh Docker atau toolchain build, dan versi agent selalu yang
// cocok dengan controller. Base image VM TIDAK lewat sini: setiap agent mengunduhnya
// sendiri dari rilis (lihat BaseImage).
type Artifacts struct {
	AgentBinary string // path sky-agent (x86) di dalam image controller; versi ARM di sebelahnya, akhiran -arm64

	mu    sync.Mutex
	cache map[string]fileSum
}

type fileSum struct {
	size    int64
	modTime time.Time
	sha256  string
}

// ArtifactInfo adalah satu baris manifest.
type ArtifactInfo struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Nama yang boleh diunduh; allowlist sekaligus mencegah path traversal.
var artifactNames = []string{"sky-agent", "sky-agent-arm64"}

func (a *Artifacts) path(name string) string {
	switch name {
	case "sky-agent":
		return a.AgentBinary
	case "sky-agent-arm64":
		return a.AgentBinary + "-arm64"
	}
	return ""
}

// sum menghitung sha256 sekali per versi file (ukuran + mtime).
func (a *Artifacts) sum(name string) (ArtifactInfo, error) {
	p := a.path(name)
	if p == "" {
		return ArtifactInfo{}, os.ErrNotExist
	}
	fi, err := os.Stat(p)
	if err != nil {
		return ArtifactInfo{}, err
	}
	if !fi.Mode().IsRegular() {
		return ArtifactInfo{}, os.ErrNotExist
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if c, ok := a.cache[name]; ok && c.size == fi.Size() && c.modTime.Equal(fi.ModTime()) {
		return ArtifactInfo{Name: name, Size: c.size, SHA256: c.sha256}, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return ArtifactInfo{}, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ArtifactInfo{}, err
	}
	if a.cache == nil {
		a.cache = map[string]fileSum{}
	}
	c := fileSum{size: fi.Size(), modTime: fi.ModTime(), sha256: hex.EncodeToString(h.Sum(nil))}
	a.cache[name] = c
	return ArtifactInfo{Name: name, Size: c.size, SHA256: c.sha256}, nil
}

// authInstaller menerima token host (srh_) atau join token yang masih berlaku (srj_).
// Join token tidak dipakai habis di sini; ia baru dipakai saat register.
func (a *API) authInstaller(next http.HandlerFunc) http.Handler {
	host := a.auth(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !strings.HasPrefix(tok, "srj_") {
			host.ServeHTTP(w, r)
			return
		}
		ok, err := a.Store.JoinTokenValid(r.Context(), tok)
		if err != nil {
			a.Log.Error("cek join token", "err", err)
		}
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	})
}

func (a *API) artifactManifest(w http.ResponseWriter, r *http.Request) {
	out := []ArtifactInfo{}
	for _, n := range artifactNames {
		info, err := a.Artifacts.sum(n)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			a.Log.Error("manifest artefak", "name", n, "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		out = append(out, info)
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (a *API) artifactFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	info, err := a.Artifacts.sum(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.Error(w, "artefak tidak ada", http.StatusNotFound)
			return
		}
		a.Log.Error("artefak", "name", name, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	f, err := os.Open(a.Artifacts.path(name))
	if err != nil {
		http.Error(w, "artefak tidak ada", http.StatusNotFound)
		return
	}
	defer f.Close()
	// Longgarkan write timeout server untuk unduhan biner (puluhan MB, link lambat).
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Sky-SHA256", info.SHA256)
	w.Header().Set("Cache-Control", "no-store")
	fi, _ := f.Stat()
	http.ServeContent(w, r, name, fi.ModTime(), f)
}

// BaseImage adalah versi base image VM yang harus dipakai semua host agent.
type BaseImage struct {
	Version string `json:"version"`
	URL     string `json:"url"`
}

// baseImage memberi tahu agent versi base image dan lokasi unduhannya. Agent
// mengunduh sendiri dan menyimpannya; unduhan hanya terjadi bila versi berubah.
func (a *API) baseImage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.Base)
}

// images menerima keadaan image di host dan menjawab image mana yang harus ada di sana.
func (a *API) images(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Images []images.Status `json:"images"`
	}
	if !decode(w, r, &req) {
		return
	}
	wanted, err := a.Store.ReportHostImages(r.Context(), hostID(r), req.Images)
	if err != nil {
		a.storeError(w, "laporan image", err)
		return
	}
	disks, err := a.Store.HostDisks(r.Context(), hostID(r))
	if err != nil {
		a.storeError(w, "disk host", err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		BaseImage
		Wanted []string `json:"wanted"`
		Disks  []string `json:"disks"` // untuk agent sebelum v0.10.0, yang menyalin image ke tiap disk
	}{a.Base, wanted, disks})
}
