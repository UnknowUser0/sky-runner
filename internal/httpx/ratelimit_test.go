package httpx

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, time.Minute)
	t0 := time.Unix(1000, 0)
	if !l.Allow("a", t0) || !l.Allow("a", t0) || l.Allow("a", t0) {
		t.Fatal("request ketiga di jendela yang sama harus ditolak")
	}
	if !l.Allow("b", t0) {
		t.Fatal("IP lain punya kuota sendiri")
	}
	if !l.Allow("a", t0.Add(time.Minute)) {
		t.Fatal("jendela baru harus mereset hitungan")
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		remote, xff, want string
	}{
		{"172.20.0.5:4444", "", "172.20.0.5"},
		// Dari proxy tepercaya: entri paling kanan yang bukan proxy, bukan yang dipalsukan klien.
		{"172.20.0.5:4444", "6.6.6.6, 203.0.113.9", "203.0.113.9"},
		{"127.0.0.1:1", "203.0.113.9, 10.0.0.7", "203.0.113.9"},
		// Koneksi langsung dari internet: header diabaikan.
		{"198.51.100.4:1", "1.2.3.4", "198.51.100.4"},
		// Semua entri privat (jaringan internal): pakai yang paling kiri.
		{"10.0.0.2:1", "192.168.1.9, 10.0.0.3", "192.168.1.9"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(r); got != c.want {
			t.Errorf("remote %s xff %q: dapat %s, mau %s", c.remote, c.xff, got, c.want)
		}
	}
	if err := SetTrustedProxies("bukan-cidr"); err == nil {
		t.Fatal("CIDR salah harus ditolak")
	}
}
