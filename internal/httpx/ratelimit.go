// Package httpx berisi middleware HTTP kecil yang dipakai controller.
package httpx

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Limiter adalah rate limit fixed-window per IP klien.
// ponytail: state di memori satu proses -> bila controller dijalankan >1 replika,
// pindahkan ke Caddy (modul caddy-ratelimit) atau Postgres.
type Limiter struct {
	Max    int
	Window time.Duration

	mu      sync.Mutex
	start   time.Time
	counter map[string]int
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{Max: max, Window: window, counter: map[string]int{}}
}

// Allow mencatat satu request dan mengembalikan false bila batas terlampaui.
func (l *Limiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.start) >= l.Window {
		l.start, l.counter = now, map[string]int{} // reset jendela, sekaligus membuang key lama
	}
	l.counter[key]++
	return l.counter[key] <= l.Max
}

// Wrap memasang limiter di depan handler.
func (l *Limiter) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(ClientIP(r), time.Now()) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "terlalu banyak request", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ClientIP mengambil IP klien. Controller hanya bisa dijangkau lewat Caddy di
// jaringan Compose, jadi entri terakhir X-Forwarded-For (yang ditambahkan Caddy)
// dapat dipercaya; entri sebelumnya bisa dipalsukan klien.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
