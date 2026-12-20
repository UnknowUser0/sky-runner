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
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "172.20.0.5:4444"
	if ClientIP(r) != "172.20.0.5" {
		t.Fatal(ClientIP(r))
	}
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if ClientIP(r) != "203.0.113.9" {
		t.Fatal("harus mengambil entri terakhir (ditambahkan Caddy), bukan yang dipalsukan klien")
	}
}
