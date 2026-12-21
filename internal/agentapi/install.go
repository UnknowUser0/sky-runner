package agentapi

import (
	"io/fs"
	"net/http"
)

// Installer menyajikan skrip pemasang host agent di GET /install/{name}.
// Isinya publik (sama dengan di repo), jadi tanpa autentikasi; token join
// tidak pernah ada di dalam file ini.
type Installer struct {
	Files fs.FS
	Names map[string]string // nama di URL -> path di Files
}

func (in *Installer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := in.Names[r.PathValue("name")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(in.Files, p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(b)
}
