package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type rig struct {
	hub  *Hub
	srv  *httptest.Server
	mu   sync.Mutex
	ctl  *websocket.Conn // koneksi perintah terakhir dari sisi agent
	stop func()
}

// newRig: controller tiruan dan agent sungguhan (Serve) yang "VM"-nya mengembalikan apa yang dikirim.
func newRig(t *testing.T) *rig {
	log := slog.New(slog.DiscardHandler)
	r := &rig{hub: NewHub(log)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /agent/v1/control", func(w http.ResponseWriter, q *http.Request) { r.hub.Control(w, q, q.Header.Get("Host-Id")) })
	mux.HandleFunc("GET /agent/v1/sessions/{id}", func(w http.ResponseWriter, q *http.Request) {
		r.hub.Session(w, q, q.Header.Get("Host-Id"), q.PathValue("id"))
	})
	r.srv = httptest.NewServer(mux)
	ctx, cancel := context.WithCancel(context.Background())
	r.stop = cancel
	t.Cleanup(func() { cancel(); r.srv.CloseClientConnections(); r.srv.Close() })
	go Serve(ctx, func(ctx context.Context, path string) (*websocket.Conn, error) {
		c, err := r.dial(ctx, "h-1", path)
		if err == nil && strings.HasSuffix(path, "control") {
			r.mu.Lock()
			r.ctl = c
			r.mu.Unlock()
		}
		return c, err
	}, func(_ context.Context, vm string, _ int) (net.Conn, error) {
		if vm == "sb-mati" {
			return nil, errors.New("VM tidak dikenal")
		}
		a, b := net.Pipe()
		go func() { _, _ = io.Copy(b, b); b.Close() }()
		return a, nil
	}, log)
	r.wait(t)
	return r
}

func (r *rig) dial(ctx context.Context, host, path string) (*websocket.Conn, error) {
	c, _, err := websocket.Dial(ctx, r.srv.URL+path, &websocket.DialOptions{HTTPHeader: http.Header{"Host-Id": {host}}})
	return c, err
}

func (r *rig) wait(t *testing.T) {
	t.Helper()
	for range 500 {
		r.hub.mu.Lock()
		ok := r.hub.hosts["h-1"] != nil
		r.hub.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("agent tidak tersambung")
}

func echo(t *testing.T, c net.Conn, n int) {
	t.Helper()
	want := make([]byte, n)
	_, _ = rand.Read(want)
	go func() { _, _ = c.Write(want) }()
	got := make([]byte, n)
	if _, err := io.ReadFull(c, got); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("byte tidak utuh: %v", err)
	}
}

func TestSessionBytes(t *testing.T) {
	r, ctx := newRig(t), context.Background()
	c, err := r.hub.Open(ctx, "h-1", "sb-a", PortTerminal)
	if err != nil {
		t.Fatal(err)
	}
	echo(t, c, 1<<20)
	c.Close()
	start := time.Now()
	if _, err := r.hub.Open(ctx, "h-lain", "sb-a", PortTerminal); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	if _, err := r.hub.Open(ctx, "h-1", "sb-mati", PortTerminal); !errors.Is(err, ErrRefused) {
		t.Fatal(err)
	}
	if _, err := r.hub.Open(ctx, "h-1", "sb-a", 22); err == nil {
		t.Fatal("port di luar daftar harus ditolak")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("kegagalan harus cepat diketahui")
	}
	if len(r.hub.vms) != 0 || len(r.hub.waiting) != 0 {
		t.Fatalf("jatah sesi bocor: %v %v", r.hub.vms, r.hub.waiting)
	}
}

func TestSessionLimitAndOwner(t *testing.T) {
	r, ctx := newRig(t), context.Background()
	var open []net.Conn
	for range maxSessions {
		c, err := r.hub.Open(ctx, "h-1", "sb-a", PortSSH)
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, c)
	}
	if _, err := r.hub.Open(ctx, "h-1", "sb-a", PortSSH); !errors.Is(err, ErrSessions) {
		t.Fatal(err)
	}
	if c, err := r.hub.Open(ctx, "h-1", "sb-b", PortSSH); err != nil {
		t.Fatal("sandbox lain tidak boleh ikut terbatas")
	} else {
		c.Close()
	}
	open[0].Close()
	open[0].Close() // ditutup dua kali tidak mengurangi jatah dua kali
	c, err := r.hub.Open(ctx, "h-1", "sb-a", PortSSH)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range append(open[1:], c) {
		x.Close()
	}

	// Host lain tidak bisa mengambil sesi yang bukan untuknya.
	r.hub.mu.Lock()
	r.hub.waiting["rahasia"] = waiter{host: "h-1", ch: make(chan net.Conn, 1)}
	r.hub.mu.Unlock()
	if _, err := r.dial(ctx, "h-2", "/agent/v1/sessions/rahasia"); err == nil {
		t.Fatal("sesi diambil host lain")
	}
	if _, err := r.dial(ctx, "h-1", "/agent/v1/sessions/ngawur"); err == nil {
		t.Fatal("sesi tak dikenal diterima")
	}
}

// Koneksi agent putus sesaat: sesi baru jalan lagi tanpa ada yang di-restart.
func TestSessionDropAndReconnect(t *testing.T) {
	r, ctx := newRig(t), context.Background()
	r.mu.Lock()
	r.ctl.CloseNow()
	r.ctl = nil
	r.mu.Unlock()
	for range 300 {
		if c, err := r.hub.Open(ctx, "h-1", "sb-a", PortTerminal); err == nil {
			echo(t, c, 1000)
			c.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("agent tidak menyambung ulang")
}

func TestLimiter(t *testing.T) {
	var l limiter
	start := time.Now()
	for range 10 {
		l.wait(bytesPerSec / 20) // setengah detik lalu lintas, seperempatnya boleh menumpuk
	}
	if d := time.Since(start); d < 200*time.Millisecond || d > 900*time.Millisecond {
		t.Fatalf("laju = %v", d)
	}
}
