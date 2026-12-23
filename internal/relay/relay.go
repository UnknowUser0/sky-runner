// Package relay menyambungkan browser atau CLI ke sandbox. Host tidak menerima koneksi masuk, jadi
// agent-lah yang membuka WebSocket: satu untuk perintah, dan satu lagi untuk tiap sesi yang diminta.
// Isi sesi hanya diteruskan, tidak pernah dibaca atau dicatat.
package relay

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Port vsock di dalam sandbox (lihat cmd/sky-guest/sandbox.go).
const (
	PortTerminal = 7001
	PortControl  = 7002
	PortSSH      = 7022
)

// ValidPort: hanya port ini yang boleh dibuka lewat relay.
func ValidPort(p int) bool { return p == PortTerminal || p == PortControl || p == PortSSH }

var (
	ErrOffline  = errors.New("Host sandbox sedang tidak terhubung. Coba lagi sebentar lagi.")
	ErrSessions = errors.New("Terlalu banyak sesi terbuka di sandbox ini. Tutup salah satu dulu.")
	ErrRefused  = errors.New("Sandbox tidak menjawab. Coba lagi sebentar lagi.")
)

const (
	maxSessions = 16         // per sandbox
	bytesPerSec = 12_500_000 // 100 Mbit/s per sandbox, dua arah digabung
	openTimeout = 10 * time.Second
	pingEvery   = 30 * time.Second
)

// request dikirim controller ke agent; Error hanya diisi pada balasan agent yang gagal menyambung ke VM.
type request struct {
	Session string `json:"session"`
	VM      string `json:"vm,omitempty"`
	Port    int    `json:"port,omitempty"`
	Error   string `json:"error,omitempty"`
}

type waiter struct {
	host string
	ch   chan net.Conn // ditutup tanpa isi bila agent gagal
}

type usage struct {
	sessions int
	limit    limiter
}

// Hub ada di controller. shortcut: keadaannya di memori, jadi hanya untuk satu controller; pindahkan
// ke pub/sub bila controller lebih dari satu.
type Hub struct {
	Log *slog.Logger

	mu      sync.Mutex
	hosts   map[string]*websocket.Conn
	waiting map[string]waiter
	vms     map[string]*usage
}

func NewHub(log *slog.Logger) *Hub {
	return &Hub{Log: log, hosts: map[string]*websocket.Conn{}, waiting: map[string]waiter{}, vms: map[string]*usage{}}
}

// Open meminta agent host itu membuka satu sesi ke port di dalam VM.
func (h *Hub) Open(ctx context.Context, hostID, vm string, port int) (net.Conn, error) {
	if !ValidPort(port) {
		return nil, errors.New("port relay tidak dikenal")
	}
	id := rand.Text()
	w := waiter{host: hostID, ch: make(chan net.Conn, 1)}
	h.mu.Lock()
	ctl := h.hosts[hostID]
	u := h.vms[vm]
	if u == nil {
		u = &usage{}
	}
	if ctl == nil || u.sessions >= maxSessions {
		h.mu.Unlock()
		if ctl == nil {
			return nil, ErrOffline
		}
		return nil, ErrSessions
	}
	u.sessions++
	h.vms[vm] = u
	h.waiting[id] = w
	h.mu.Unlock()

	release := sync.OnceFunc(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if u.sessions--; u.sessions == 0 {
			delete(h.vms, vm)
		}
	})
	fail := func(err error) (net.Conn, error) {
		h.mu.Lock()
		delete(h.waiting, id)
		h.mu.Unlock()
		// Agent bisa saja menyambung tepat saat kita menyerah.
		select {
		case c, ok := <-w.ch:
			if ok {
				c.Close()
			}
		default:
		}
		release()
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	b, _ := json.Marshal(request{Session: id, VM: vm, Port: port})
	if err := ctl.Write(ctx, websocket.MessageText, b); err != nil {
		return fail(ErrOffline)
	}
	select {
	case c, ok := <-w.ch:
		if !ok {
			return fail(ErrRefused)
		}
		return &session{Conn: c, limit: &u.limit, release: release}, nil
	case <-ctx.Done():
		return fail(ErrRefused)
	}
}

// take mengambil sesi yang menunggu; hanya sekali, dan hanya oleh host yang diminta.
func (h *Hub) take(id, hostID string) (waiter, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	w, ok := h.waiting[id]
	if !ok || w.host != hostID {
		return waiter{}, false
	}
	delete(h.waiting, id)
	return w, true
}

// Control melayani koneksi perintah dari agent sampai putus.
func (h *Hub) Control(w http.ResponseWriter, r *http.Request, hostID string) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	h.mu.Lock()
	old := h.hosts[hostID]
	h.hosts[hostID] = c
	h.mu.Unlock()
	if old != nil {
		old.CloseNow() // agent menyambung ulang sebelum koneksi lamanya ketahuan mati
	}
	defer func() {
		h.mu.Lock()
		if h.hosts[hostID] == c {
			delete(h.hosts, hostID)
		}
		h.mu.Unlock()
	}()
	stop := KeepAlive(c)
	defer stop()
	for {
		_, b, err := c.Read(context.Background())
		if err != nil {
			return
		}
		var m request
		if json.Unmarshal(b, &m) != nil || m.Error == "" {
			continue
		}
		if wt, ok := h.take(m.Session, hostID); ok {
			h.Log.Warn("agent gagal menyambung ke sandbox", "host", hostID, "err", m.Error)
			close(wt.ch)
		}
	}
}

// Session menerima WebSocket satu sesi dari agent.
func (h *Hub) Session(w http.ResponseWriter, r *http.Request, hostID, id string) {
	wt, ok := h.take(id, hostID)
	if !ok {
		http.Error(w, "sesi tidak dikenal", http.StatusNotFound)
		return
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		close(wt.ch)
		return
	}
	wt.ch <- NetConn(c)
}

// session membatasi laju dan melepas jatah sesi saat ditutup.
type session struct {
	net.Conn
	limit   *limiter
	release func()
}

func (s *session) Read(b []byte) (int, error) {
	n, err := s.Conn.Read(b)
	s.limit.wait(n)
	return n, err
}

func (s *session) Write(b []byte) (int, error) {
	s.limit.wait(len(b))
	return s.Conn.Write(b)
}

func (s *session) Close() error {
	defer s.release()
	return s.Conn.Close()
}

// limiter membagi satu laju ke semua sesi sebuah sandbox; boleh menumpuk paling banyak 1/4 detik.
type limiter struct {
	mu   sync.Mutex
	next time.Time
}

func (l *limiter) wait(n int) {
	const burst = time.Second / 4
	l.mu.Lock()
	now := time.Now()
	if l.next.Before(now.Add(-burst)) {
		l.next = now.Add(-burst)
	}
	l.next = l.next.Add(time.Duration(n) * time.Second / bytesPerSec)
	d := l.next.Sub(now)
	l.mu.Unlock()
	if d > 0 {
		time.Sleep(d)
	}
}

// KeepAlive mengirim ping supaya proxy tidak menutup koneksi yang diam, dan supaya koneksi yang mati
// ketahuan. Harus ada yang sedang membaca dari c.
func KeepAlive(c *websocket.Conn) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		t := time.NewTicker(pingEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			pctx, done := context.WithTimeout(ctx, pingEvery/2)
			err := c.Ping(pctx)
			done()
			if err != nil && ctx.Err() == nil {
				c.CloseNow()
				return
			}
		}
	}()
	return cancel
}

type wsConn struct {
	net.Conn
	stop func()
}

func (w wsConn) Close() error { w.stop(); return w.Conn.Close() }

// NetConn: WebSocket sebagai aliran byte, dengan ping berkala.
func NetConn(c *websocket.Conn) net.Conn {
	return wsConn{websocket.NetConn(context.Background(), c, websocket.MessageBinary), KeepAlive(c)}
}

// Pipe meneruskan byte dua arah sampai salah satu sisi selesai, lalu menutup keduanya.
func Pipe(a, b io.ReadWriteCloser) {
	done := make(chan struct{}, 2)
	cp := func(dst io.Writer, src io.Reader) { _, _ = io.Copy(dst, src); done <- struct{}{} }
	go cp(a, b)
	go cp(b, a)
	<-done
	a.Close()
	b.Close()
	<-done
}

// Dialer membuka WebSocket ke controller (agent.HTTPClient.Dial).
type Dialer func(ctx context.Context, path string) (*websocket.Conn, error)

// Serve berjalan di agent: menjaga koneksi perintah dan membuka sesi yang diminta controller.
func Serve(ctx context.Context, dial Dialer, open func(ctx context.Context, vm string, port int) (net.Conn, error), log *slog.Logger) {
	const first = time.Second
	backoff, quiet := first, false
	for ctx.Err() == nil {
		dctx, cancel := context.WithTimeout(ctx, openTimeout)
		c, err := dial(dctx, "/agent/v1/control")
		cancel()
		if err != nil {
			if !quiet && ctx.Err() == nil {
				log.Warn("koneksi sandbox ke controller gagal, dicoba terus", "err", err)
				quiet = true // controller lama tidak mengenal sandbox; jangan memenuhi log
			}
			select {
			case <-ctx.Done():
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff, quiet = first, false
		serveControl(ctx, c, dial, open, log)
	}
}

func serveControl(ctx context.Context, c *websocket.Conn, dial Dialer, open func(context.Context, string, int) (net.Conn, error), log *slog.Logger) {
	defer c.CloseNow()
	stop := KeepAlive(c)
	defer stop()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m request
		if json.Unmarshal(b, &m) != nil || !ValidPort(m.Port) {
			continue
		}
		go func() {
			octx, cancel := context.WithTimeout(ctx, openTimeout)
			defer cancel()
			vm, err := open(octx, m.VM, m.Port)
			if err != nil {
				b, _ := json.Marshal(request{Session: m.Session, Error: err.Error()})
				_ = c.Write(octx, websocket.MessageText, b)
				return
			}
			ws, err := dial(octx, "/agent/v1/sessions/"+m.Session)
			if err != nil {
				vm.Close()
				log.Warn("sesi sandbox gagal dibuka", "vm", m.VM, "err", err)
				return
			}
			Pipe(NetConn(ws), vm)
		}()
	}
}
