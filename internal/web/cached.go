package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/cache"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// cacheTTL: umur jawaban bila perubahannya tidak terdeteksi (tidak ada pelanggan SSE yang membuat hub bekerja).
const cacheTTL = 5 * time.Second

var tenantTopics = []string{"tenants", "jobs", "settings"}

// cached menjawab dari Cache, atau menjalankan f lalu menyimpannya sampai salah satu topik berubah atau cacheTTL
// lewat. who: ID pengguna bila isinya milik satu pengguna, 0 bila sama untuk semua yang boleh memanggilnya.
func (c *Console) cached(w http.ResponseWriter, r *http.Request, who int64, topics []string, f func(context.Context) (any, error)) {
	c.cachedFor(w, r, cacheTTL, who, topics, f)
}

func (c *Console) cachedFor(w http.ResponseWriter, r *http.Request, ttl time.Duration, who int64, topics []string, f func(context.Context) (any, error)) {
	ctx, cancel := timeout(r)
	defer cancel()
	key := strconv.FormatInt(who, 10) + " " + r.URL.Path + "?" + r.URL.Query().Encode()
	b, err := c.Cache.Get(ctx, key, ttl, topics, func(ctx context.Context) ([]byte, error) {
		v, err := f(ctx)
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	})
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, json.RawMessage(b))
}

// bumpWriter membatalkan cache tepat sebelum jawaban sebuah perubahan dikirim, jadi permintaan
// berikutnya dari browser yang sama selalu melihat hasilnya.
type bumpWriter struct {
	http.ResponseWriter
	c *cache.Cache
}

func (b *bumpWriter) WriteHeader(code int) {
	b.c.Bump()
	b.ResponseWriter.WriteHeader(code)
}

// Unwrap membuat http.ResponseController (batas waktu, flush) sampai ke koneksi aslinya.
func (b *bumpWriter) Unwrap() http.ResponseWriter { return b.ResponseWriter }

// clip: teks pencarian dari alamat, dibatasi supaya tidak menjadi query yang mahal.
func clip(s string) string {
	r := []rune(strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")))
	return string(r[:min(len(r), 100)])
}

func query(r *http.Request) store.Query {
	q := r.URL.Query()
	n, _ := strconv.Atoi(q.Get("page"))
	return store.Query{Q: clip(q.Get("q")), Sort: q.Get("sort"), Role: clip(q.Get("role")), Page: n}
}

// liveFilter: owner atau repo adalah blok yang dipilih di peta; by menentukan pengelompokannya.
func liveFilter(r *http.Request) store.LiveFilter {
	q := r.URL.Query()
	f := store.LiveFilter{Group: "owner", Q: clip(q.Get("q")), Page: query(r).Page}
	if q.Get("by") == "repo" {
		f.Group = "repo"
	}
	f.Pick = clip(q.Get(f.Group))
	return f
}
