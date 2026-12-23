// Package cache menyimpan jawaban API yang mahal di Redis untuk waktu singkat. Redis boleh tidak ada atau mati:
// jawaban lalu disimpan di memori proses ini. Permintaan yang sama pada saat bersamaan selalu digabung.
package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	redisTimeout = 250 * time.Millisecond // lebih lambat dari ini, database lebih cepat
	retryAfter   = 5 * time.Second        // jeda sebelum Redis yang gagal dicoba lagi
	computeLimit = 25 * time.Second
	memMax       = 500 // jawaban di memori selama Redis tidak bisa dipakai
)

// Cache aman dipakai bersamaan.
type Cache struct {
	rdb   *redis.Client // nil = tanpa Redis
	log   *slog.Logger
	boot  string
	skip  atomic.Int64 // Redis tidak dipakai sampai waktu ini (UnixNano)
	group singleflight.Group

	// Versi tiap topik ikut di kunci, jadi menaikkannya membuat semua jawaban lama tidak terpakai lagi.
	// shortcut: di memori, cukup untuk satu controller; pindahkan ke Redis bila controller lebih dari satu
	mu  sync.Mutex
	all uint64
	ver map[string]uint64
	mem map[string]entry
}

type entry struct {
	b   []byte
	exp time.Time
}

// New: url kosong = tanpa Redis. Koneksi baru dibuka saat pertama dipakai.
func New(url string, log *slog.Logger) (*Cache, error) {
	c := &Cache{log: log, boot: strconv.FormatInt(time.Now().UnixNano(), 36), ver: map[string]uint64{}, mem: map[string]entry{}}
	if url == "" {
		return c, nil
	}
	o, err := redis.ParseURL(url)
	if err != nil {
		return nil, errors.New("SKY_REDIS_URL harus berbentuk redis://host:6379/0") // tanpa err: bisa memuat password
	}
	o.DialTimeout, o.ReadTimeout, o.WriteTimeout, o.PoolTimeout = redisTimeout, redisTimeout, redisTimeout, redisTimeout
	o.MaxRetries, o.DialerRetries = -1, 1
	redis.SetLogger(quiet{}) // kegagalan dicatat sekali lewat fail
	c.rdb = redis.NewClient(o)
	return c, nil
}

func (c *Cache) Close() error {
	if c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

// Bump membatalkan jawaban yang bergantung pada topik ini; tanpa topik, semuanya.
func (c *Cache) Bump(topics ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(topics) == 0 {
		c.all++
	}
	for _, t := range topics {
		c.ver[t]++
	}
}

// name: kunci di Redis. Di-hash karena key bisa memuat teks pencarian pengguna.
func (c *Cache) name(key string, topics []string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "%s %d", c.boot, c.all)
	for _, t := range topics {
		fmt.Fprintf(&b, " %s=%d", t, c.ver[t])
	}
	h := sha256.Sum256([]byte(b.String() + "\n" + key))
	return "sky:" + hex.EncodeToString(h[:16])
}

// Get mengembalikan jawaban tersimpan untuk key, atau menghitungnya dengan f. Galat tidak disimpan.
// Kunci diambil sebelum f berjalan: perubahan selagi f membaca database tidak tertutup jawaban lama.
func (c *Cache) Get(ctx context.Context, key string, ttl time.Duration, topics []string, f func(context.Context) ([]byte, error)) ([]byte, error) {
	k := c.name(key, topics)
	ch := c.group.DoChan(k, func() (any, error) {
		// Hasilnya dipakai bersama, jadi pemanggil pertama yang pergi tidak boleh membatalkannya.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), computeLimit)
		defer cancel()
		if b, ok := c.read(ctx, k); ok {
			return b, nil
		}
		b, err := f(ctx)
		if err == nil {
			c.write(ctx, k, b, ttl)
		}
		return b, err
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		if r.Err != nil {
			return nil, r.Err
		}
		return r.Val.([]byte), nil
	}
}

func (c *Cache) usable() bool { return c.rdb != nil && time.Now().UnixNano() >= c.skip.Load() }

func (c *Cache) read(ctx context.Context, k string) ([]byte, bool) {
	if c.usable() {
		b, err := c.rdb.Get(ctx, k).Bytes()
		if err == nil || errors.Is(err, redis.Nil) {
			return b, err == nil
		}
		c.fail(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.mem[k]
	return e.b, ok && time.Now().Before(e.exp)
}

func (c *Cache) write(ctx context.Context, k string, b []byte, ttl time.Duration) {
	if c.usable() {
		err := c.rdb.Set(ctx, k, b, ttl).Err()
		if err == nil {
			return
		}
		c.fail(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.mem) >= memMax {
		clear(c.mem)
	}
	c.mem[k] = entry{b, time.Now().Add(ttl)}
}

type quiet struct{}

func (quiet) Printf(context.Context, string, ...any) {}

func (c *Cache) fail(err error) {
	now := time.Now()
	last := c.skip.Swap(now.Add(retryAfter).UnixNano())
	// Selama Redis tetap mati, cukup dicatat sekali.
	if c.log != nil && now.UnixNano()-last > int64(time.Minute) {
		c.log.Warn("redis tidak bisa dipakai, cache sementara di memori", "err", err)
	}
}
