package cache

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Perilaku yang sama harus berlaku tanpa Redis, dengan Redis mati, dan dengan Redis hidup (SKY_TEST_REDIS_URL).
func TestCache(t *testing.T) {
	urls := map[string]string{"tanpa": "", "mati": "redis://127.0.0.1:1/0"}
	if u := os.Getenv("SKY_TEST_REDIS_URL"); u != "" {
		urls["hidup"] = u
	}
	for name, url := range urls {
		t.Run(name, func(t *testing.T) {
			c, err := New(url, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if name == "hidup" {
				if err := c.rdb.Ping(t.Context()).Err(); err != nil {
					t.Fatal(err)
				}
			}
			var n atomic.Int32
			get := func(key string, ttl time.Duration, topics ...string) string {
				t.Helper()
				b, err := c.Get(t.Context(), key, ttl, topics, func(context.Context) ([]byte, error) { return []byte{'a' + byte(n.Add(1)-1)}, nil })
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			step := func(what, got, want string) {
				t.Helper()
				if got != want {
					t.Fatalf("%s: dapat %q, mau %q", what, got, want)
				}
			}
			step("pertama", get("k", time.Minute, "jobs"), "a")
			step("tersimpan", get("k", time.Minute, "jobs"), "a")
			step("kunci lain", get("1 k", time.Minute, "jobs"), "b")
			c.Bump("hosts")
			step("topik lain", get("k", time.Minute, "jobs"), "a")
			c.Bump("jobs")
			step("topiknya berubah", get("k", time.Minute, "jobs"), "c")
			c.Bump()
			step("semua dibatalkan", get("k", time.Minute, "jobs"), "d")
			step("umur pendek", get("p", 60*time.Millisecond), "e")
			time.Sleep(120 * time.Millisecond)
			step("kedaluwarsa", get("p", time.Minute), "f")
			if name == "hidup" && len(c.mem) != 0 {
				t.Fatal("Redis hidup, tetapi jawaban disimpan di memori")
			}

			// Galat tidak disimpan.
			boom := errors.New("x")
			if _, err := c.Get(t.Context(), "g", time.Minute, nil, func(context.Context) ([]byte, error) { return nil, boom }); err != boom {
				t.Fatal(err)
			}
			step("setelah galat", get("g", time.Minute), "g")

			// 50 permintaan serentak = satu perhitungan, dan pemanggil yang pergi tidak menggagalkan yang lain.
			var calls atomic.Int32
			slow := func(ctx context.Context) ([]byte, error) {
				calls.Add(1)
				time.Sleep(150 * time.Millisecond)
				return []byte("s"), ctx.Err()
			}
			first, cancel := context.WithCancel(t.Context())
			go func() { time.Sleep(50 * time.Millisecond); cancel() }()
			var wg sync.WaitGroup
			wg.Go(func() { _, _ = c.Get(first, "s", time.Minute, nil, slow) })
			time.Sleep(20 * time.Millisecond)
			for range 50 {
				wg.Go(func() {
					if b, err := c.Get(t.Context(), "s", time.Minute, nil, slow); err != nil || string(b) != "s" {
						t.Errorf("serentak: %q %v", b, err)
					}
				})
			}
			wg.Wait()
			if calls.Load() != 1 {
				t.Fatalf("dihitung %d kali", calls.Load())
			}
		})
	}
	if _, err := New("bukan-url://rahasia", nil); err == nil {
		t.Fatal("alamat salah harus ditolak")
	}
}
