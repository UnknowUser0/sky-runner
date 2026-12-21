// Package httpx berisi middleware HTTP kecil yang dipakai controller.
package httpx

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Limiter adalah rate limit fixed-window per IP klien.
// ponytail: state di memori satu proses -> bila controller dijalankan >1 replika,
// pindahkan ke reverse proxy atau Postgres.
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

// DefaultTrustedProxies: loopback dan jaringan privat. Reverse proxy (nginx,
// Traefik di Dokploy, Caddy) biasanya menyambung dari salah satu jaringan ini,
// sedangkan klien dari internet tidak.
const DefaultTrustedProxies = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"

var trusted = mustPrefixes(DefaultTrustedProxies)

// SetTrustedProxies mengganti daftar CIDR proxy tepercaya (dipanggil sekali saat start).
// "none" = X-Forwarded-For tidak pernah dipercaya (controller langsung di internet).
// ponytail: variabel paket, bukan field -> cukup untuk satu proses controller.
func SetTrustedProxies(csv string) error {
	if strings.TrimSpace(csv) == "none" {
		trusted = nil
		return nil
	}
	p, err := ParsePrefixes(csv)
	if err != nil {
		return err
	}
	trusted = p
	return nil
}

// ParsePrefixes membaca daftar CIDR dipisah koma.
func ParsePrefixes(csv string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(csv, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, fmt.Errorf("SKY_TRUSTED_PROXIES: %q bukan CIDR", f)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func mustPrefixes(csv string) []netip.Prefix {
	p, err := ParsePrefixes(csv)
	if err != nil {
		panic(err)
	}
	return p
}

func isTrusted(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientIP mengambil IP klien. X-Forwarded-For hanya dipakai bila koneksi datang
// dari proxy tepercaya. Daftarnya dibaca dari kanan (entri yang ditambahkan proxy
// terdekat) dan entri pertama yang bukan proxy tepercaya adalah klien; entri di
// kirinya bisa dipalsukan klien.
func ClientIP(r *http.Request) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	xff := r.Header.Values("X-Forwarded-For")
	if len(xff) == 0 || !isTrusted(remote) {
		return remote
	}
	parts := strings.Split(strings.Join(xff, ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := strings.TrimSpace(parts[i])
		if ip == "" {
			continue
		}
		if !isTrusted(ip) {
			return ip
		}
		remote = ip // semua entri tepercaya: pakai yang paling kiri
	}
	return remote
}
