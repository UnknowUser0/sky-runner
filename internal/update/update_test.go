package update

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.9", true},
		{"v0.10.0", "v0.9.0", true}, // bandingkan angka, bukan teks
		{"v1.0.0", "1.0.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.2.0", "dev", false}, // build dev tidak diberi tahu
		{"v0.2.0-rc1", "v0.1.0", false},
		{"rusak", "v0.1.0", false},
	} {
		if got := Newer(tc.latest, tc.current); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v", tc.latest, tc.current, got)
		}
	}
}

func TestChecker(t *testing.T) {
	body := `{"tag_name":"v0.3.0","name":"sky-runner v0.3.0","body":"## Perubahan\n- konsol web","html_url":"https://github.com/o/r/releases/tag/v0.3.0","published_at":"2026-12-20T10:00:00Z"}`
	status := http.StatusOK
	notModified := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") == "Bearer tok" {
			w.Header().Set("ETag", `"a"`)
			if r.Header.Get("If-None-Match") == `"a"` {
				notModified++
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	defer srv.Close()
	c := &Checker{Repo: "o/r", Current: "v0.2.0", APIBase: srv.URL, Interval: time.Hour,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	if s := c.Status(); s.Available || s.Latest != nil {
		t.Fatalf("sebelum cek: %+v", s)
	}
	c.Check(context.Background())
	s := c.Status()
	if !s.Available || s.Latest.Version != "v0.3.0" || s.Latest.Notes == "" || s.Err != "" || s.Current != "v0.2.0" {
		t.Fatalf("setelah cek: %+v", s)
	}

	// Gagal berikutnya: hasil lama tetap, error dicatat.
	status = http.StatusInternalServerError
	c.Check(context.Background())
	if s := c.Status(); !s.Available || s.Err == "" {
		t.Fatalf("setelah gagal: %+v", s)
	}

	// Tautan rilis di luar github.com diganti tautan baku.
	status = http.StatusOK
	body = `{"tag_name":"v0.3.1","html_url":"https://evil.example/x","published_at":"2026-12-21T10:00:00Z"}`
	c.Check(context.Background())
	if u := c.Status().Latest.URL; u != "https://github.com/o/r/releases/tag/v0.3.1" {
		t.Fatalf("url = %q", u)
	}

	// Belum berubah: 304 dengan ETag dan token, hasil lama tetap, dan pemberitahuan hanya sekali per versi.
	told := 0
	c.Token = func(context.Context) (string, error) { return "tok", nil }
	c.OnNew = func(context.Context, Release) error {
		if told++; told == 1 {
			return io.ErrUnexpectedEOF // gagal pertama kali: dicoba lagi
		}
		return nil
	}
	for range 4 {
		c.Check(context.Background())
	}
	if s := c.Status(); notModified != 3 || told != 2 || s.Err != "" || s.Latest.Version != "v0.3.1" || c.anon {
		t.Fatalf("304=%d told=%d anon=%v %+v", notModified, told, c.anon, s)
	}

	var nilChecker *Checker
	if s := nilChecker.Status(); s.Available {
		t.Fatal("checker nil harus aman")
	}
}
