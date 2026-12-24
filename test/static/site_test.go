package static

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Situs proyek (site/): tautan lokal harus ada, tanpa skrip selain site.js dan tanpa aset pihak ketiga,
// dan tiap halaman Inggris punya pasangan Indonesia dengan jumlah bagian yang sama.
func TestSite(t *testing.T) {
	const root = "../../site"
	ref := regexp.MustCompile(`(href|src)="([^"]+)"`)
	asset := regexp.MustCompile(`<(script|iframe|(img|source)[^>]*src="(https?:)?//|link rel="(stylesheet|icon)"[^>]*href="(https?:)?//)`)
	own := regexp.MustCompile(`<script src="(\./|(\.\./)+)site\.js"></script>`)
	pages := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(p, ".html") {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		html := string(raw)
		rel, _ := filepath.Rel(root, p)
		pages[filepath.ToSlash(rel)] = html
		if m := asset.FindString(own.ReplaceAllString(html, "")); m != "" {
			t.Errorf("%s: skrip atau aset luar: %s", rel, m)
		}
		for _, m := range ref.FindAllStringSubmatch(html, -1) {
			u := m[2]
			if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "#") {
				continue
			}
			f := filepath.Join(filepath.Dir(p), u)
			if strings.HasSuffix(u, "/") {
				f = filepath.Join(f, "index.html")
			}
			if _, err := os.Stat(f); err != nil || strings.HasPrefix(u, "/") {
				t.Errorf("%s: tautan rusak atau tidak relatif: %s", rel, u)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("tidak ada halaman di site/")
	}
	for name, html := range pages {
		if strings.HasPrefix(name, "id/") {
			continue
		}
		if pages["id/"+name] == "" {
			t.Errorf("%s: versi id tidak ada", name)
		}
		if a, b := strings.Count(html, "<section>"), strings.Count(pages["id/"+name], "<section>"); a != b {
			t.Errorf("%s: %d bagian, versi id %d", name, a, b)
		}
	}
}
