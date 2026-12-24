// Package update memeriksa rilis sky-runner terbaru di GitHub secara berkala,
// supaya konsol web bisa menampilkan pemberitahuan pembaruan. Hanya membaca
// endpoint publik; tidak mengunduh atau memasang apa pun.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Release adalah ringkasan rilis dari API GitHub.
type Release struct {
	Version     string    `json:"version"`      // tag, mis. v0.2.0
	Name        string    `json:"name"`         // judul rilis
	Notes       string    `json:"notes"`        // isi catatan rilis (markdown mentah)
	URL         string    `json:"url"`          // halaman rilis di github.com
	PublishedAt time.Time `json:"published_at"` // waktu terbit
}

// Status adalah hasil pemeriksaan terakhir.
type Status struct {
	Current   string    `json:"current"`
	Latest    *Release  `json:"latest"`
	Available bool      `json:"available"` // Latest lebih baru dari Current
	CheckedAt time.Time `json:"checked_at"`
	Err       string    `json:"err"`
}

// Checker memeriksa GET {APIBase}/repos/{Repo}/releases/latest. Endpoint ini
// tidak memuat pre-release atau draft.
//
// GitHub hanya mengirim webhook rilis ke pemilik repo, jadi pemasangan lain harus bertanya. Dengan
// token, jawaban "belum berubah" (304) tidak dihitung ke batas API, jadi aman tiap Interval. Tanpa
// token batasnya 60 request/jam per IP, jadi memakai anonInterval.
type Checker struct {
	Repo     string // owner/nama
	Current  string // versi controller yang berjalan
	APIBase  string // default https://api.github.com
	HTTP     *http.Client
	Interval time.Duration
	Log      *slog.Logger
	// Token (opsional) dipakai sebagai Authorization ke APIBase.
	Token func(context.Context) (string, error)
	// OnNew dipanggil saat ada versi yang lebih baru dari Current, diulang sampai tidak error.
	OnNew func(context.Context, Release) error

	mu     sync.RWMutex
	status Status

	// Hanya disentuh goroutine yang memanggil Check.
	etag, told string
	anon       bool
}

const anonInterval = 5 * time.Minute

// Status mengembalikan salinan hasil terakhir (aman dipanggil bersamaan).
func (c *Checker) Status() Status {
	if c == nil {
		return Status{}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	s := c.status
	s.Current = c.Current
	return s
}

// Run memeriksa segera, lalu setiap Interval, sampai ctx selesai.
func (c *Checker) Run(ctx context.Context) {
	for {
		c.Check(ctx)
		wait := c.Interval
		if c.anon || c.Status().Err != "" {
			wait = max(wait, anonInterval)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Check menjalankan satu pemeriksaan dan menyimpan hasilnya.
func (c *Checker) Check(ctx context.Context) {
	rel, err := c.fetch(ctx)
	c.record(rel, err)
	if s := c.Status(); c.OnNew != nil && s.Available && s.Latest.Version != c.told {
		if err := c.OnNew(ctx, *s.Latest); err == nil {
			c.told = s.Latest.Version
		} else if c.Log != nil {
			c.Log.Warn("notifikasi pembaruan gagal", "err", err)
		}
	}
}

func (c *Checker) record(rel *Release, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status.CheckedAt = time.Now()
	if err != nil {
		// Hasil terakhir yang berhasil tetap dipakai; error hanya dicatat.
		c.status.Err = err.Error()
		if c.Log != nil {
			c.Log.Warn("cek pembaruan gagal", "err", err)
		}
		return
	}
	c.status.Err = ""
	if rel == nil { // belum berubah
		return
	}
	c.status.Latest = rel
	c.status.Available = Newer(rel.Version, c.Current)
	if c.status.Available && c.Log != nil {
		c.Log.Info("pembaruan tersedia", "current", c.Current, "latest", rel.Version)
	}
}

// fetch mengembalikan nil bila rilis terbaru belum berubah sejak pemeriksaan sebelumnya.
func (c *Checker) fetch(ctx context.Context) (*Release, error) {
	base := c.APIBase
	if base == "" {
		base = "https://api.github.com"
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/repos/"+c.Repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "sky-runner-update-check")
	if c.etag != "" {
		req.Header.Set("If-None-Match", c.etag)
	}
	c.anon = true
	if c.Token != nil {
		if tok, err := c.Token(ctx); err == nil {
			req.Header.Set("Authorization", "Bearer "+tok)
			c.anon = false
		}
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && c.etag != "" {
		return nil, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("belum ada rilis di %s", c.Repo)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub menjawab %s", resp.Status)
	}
	var r struct {
		TagName     string    `json:"tag_name"`
		Name        string    `json:"name"`
		Body        string    `json:"body"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return nil, err
	}
	if _, ok := parse(r.TagName); !ok {
		return nil, fmt.Errorf("tag rilis tidak dikenali: %q", r.TagName)
	}
	c.etag = resp.Header.Get("ETag")
	// Hanya tautan ke github.com yang ditampilkan di konsol.
	if !strings.HasPrefix(r.HTMLURL, "https://github.com/") {
		r.HTMLURL = "https://github.com/" + c.Repo + "/releases/tag/" + r.TagName
	}
	return &Release{Version: r.TagName, Name: r.Name, Notes: r.Body, URL: r.HTMLURL, PublishedAt: r.PublishedAt}, nil
}

// parse membaca "v1.2.3" atau "1.2.3"; akhiran pre-release/build ("-rc1",
// "+abc") membuat versi dianggap tidak valid untuk perbandingan.
func parse(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Newer: latest lebih baru dari current. Versi current yang bukan semver rilis
// (mis. "dev") tidak pernah dianggap tertinggal, supaya build pengembangan tidak
// memunculkan pemberitahuan.
func Newer(latest, current string) bool {
	l, ok1 := parse(latest)
	c, ok2 := parse(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}
