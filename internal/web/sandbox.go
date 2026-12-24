package web

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/relay"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/coder/websocket"
)

func (c *Console) registerSandboxes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/sandboxes", c.authed(c.sandboxesAdmin))
	mux.Handle("PUT /api/v1/sandboxes/settings", c.authed(c.sandboxSettingsPut))
	mux.Handle("DELETE /api/v1/sandboxes/{id}", c.authed(c.sandboxStop(func(*http.Request) int64 { return 0 })))

	mux.Handle("GET /api/v1/me/sandboxes", c.authedAny(c.sandboxes))
	mux.Handle("POST /api/v1/me/sandboxes", c.authedAny(c.sandboxCreate))
	mux.Handle("DELETE /api/v1/me/sandboxes/{id}", c.authedAny(c.sandboxStop(func(r *http.Request) int64 { return c.user(r).ID })))
	mux.Handle("POST /api/v1/me/sandboxes/{id}/extend", c.authedAny(c.sandboxExtend))
	mux.Handle("GET /api/v1/me/sandboxes/{id}/terminal", c.authedAny(c.sandboxTerminal))
	mux.Handle("POST /api/v1/me/sandboxes/{id}/ports/{port}", c.authedAny(c.sandboxPort("open")))
	mux.Handle("DELETE /api/v1/me/sandboxes/{id}/ports/{port}", c.authedAny(c.sandboxPort("close")))
}

// guestError: penolakan dari dalam sandbox (mis. Cloudflare tidak menjawab).
type guestError string

func (e guestError) Error() string { return string(e) }

// sandboxRefusal: penolakan wajar yang alasannya ditampilkan apa adanya ke pengguna.
func sandboxRefusal(err error) bool {
	if _, ok := errors.AsType[guestError](err); ok {
		return true
	}
	return slices.ContainsFunc([]error{store.ErrSandboxOff, store.ErrSandboxQuota, store.ErrSandboxBusy, store.ErrSandboxLimit,
		store.ErrSandboxHost, store.ErrSandboxName, store.ErrSandboxTime, store.ErrSandboxSize, relay.ErrOffline, relay.ErrSessions, relay.ErrRefused},
		func(e error) bool { return errors.Is(err, e) })
}

// --- admin ---------------------------------------------------------------------------

func (c *Console) sandboxesAdmin(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	p, err := c.A.SandboxesPage(ctx, query(r))
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (c *Console) sandboxSettingsPut(w http.ResponseWriter, r *http.Request) {
	var in store.SandboxSettings
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.SetSandboxSettings(ctx, in); err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// --- pengguna ------------------------------------------------------------------------

func (c *Console) sandboxes(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	cfg, err := c.A.SandboxSettings(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	u := c.user(r)
	admin := u.Role == "admin"
	sizes := cfg.SizesFor(admin)
	l, err := c.A.UserSandboxes(ctx, u.ID)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": append([]store.Sandbox{}, l...), "enabled": cfg.Enabled() && len(sizes) > 0,
		"per_user": cfg.PerUser, "max_hours": cfg.MaxHours, "max_ports": store.MaxSandboxPorts,
		"sizes": sizes, "hours": cfg.Hours, "forever": admin})
}

func (c *Console) sandboxCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Size  string `json:"size"`
		Hours int    `json:"hours"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	b, err := c.A.CreateSandbox(ctx, c.user(r).ID, strings.TrimSpace(in.Name), in.Size, in.Hours)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (c *Console) sandboxExtend(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hours int `json:"hours"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.ExtendSandbox(ctx, c.user(r).ID, r.PathValue("id"), in.Hours); err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *Console) sandboxStop(owner func(*http.Request) int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := timeout(r)
		defer cancel()
		if err := c.A.StopSandbox(ctx, owner(r), r.PathValue("id")); err != nil {
			c.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// ownSandbox: sandbox pengguna ini yang sudah siap; jawaban error sudah ditulis bila nil.
func (c *Console) ownSandbox(w http.ResponseWriter, r *http.Request, userID int64) *store.Sandbox {
	ctx, cancel := timeout(r)
	defer cancel()
	b, err := c.A.UserSandbox(ctx, userID, r.PathValue("id"))
	if err == nil && (b.Status != store.VMRunning || c.Relay == nil) {
		err = relay.ErrRefused
	}
	if err != nil {
		c.fail(w, err)
		return nil
	}
	return b
}

// trycloudflare: guest tidak dipercaya, jadi alamat yang ia kirim hanya diterima bila bentuknya ini.
var trycloudflare = regexp.MustCompile(`^https://[a-z0-9]+(-[a-z0-9]+)+\.trycloudflare\.com$`)

type guestReply struct {
	HostKey string              `json:"host_key"`
	User    string              `json:"user"` // kosong dari image sebelum v0.6.2
	Ports   []store.SandboxPort `json:"ports"`
	Error   string              `json:"error"`
}

// guest mengirim satu perintah ke dalam sandbox dan menunggu satu jawaban.
func (c *Console) guest(ctx context.Context, b *store.Sandbox, req map[string]any) (*guestReply, error) {
	conn, err := c.Relay.Open(ctx, b.HostID, b.ID, relay.PortControl)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if d, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(d)
	}
	line, _ := json.Marshal(req)
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return nil, relay.ErrRefused
	}
	var out guestReply
	raw, err := bufio.NewReader(io.LimitReader(conn, 16<<10)).ReadBytes('\n')
	if err != nil || json.Unmarshal(raw, &out) != nil {
		return nil, relay.ErrRefused
	}
	if out.Error != "" {
		return nil, guestError(clip(out.Error))
	}
	return &out, nil
}

func (c *Console) sandboxPort(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		port, err := strconv.Atoi(r.PathValue("port"))
		if err != nil || port < 1 || port > 65535 {
			jsonErr(w, http.StatusBadRequest, "Port harus antara 1 dan 65535.")
			return
		}
		b := c.ownSandbox(w, r, c.user(r).ID)
		if b == nil {
			return
		}
		// Alamat baru bisa makan hampir semenit; tetap di bawah proxy_read_timeout 60 detik.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
		ctx, cancel := context.WithTimeout(r.Context(), 56*time.Second)
		defer cancel()
		rep, err := c.guest(ctx, b, map[string]any{"op": op, "port": port})
		if err == nil && (len(rep.Ports) > store.MaxSandboxPorts || slices.ContainsFunc(rep.Ports, func(p store.SandboxPort) bool {
			return p.Port < 1 || p.Port > 65535 || !trycloudflare.MatchString(p.URL)
		})) {
			err = relay.ErrRefused
		}
		if err == nil {
			err = c.A.SetSandboxPorts(ctx, b.ID, rep.Ports)
		}
		if err != nil {
			c.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ports": append([]store.SandboxPort{}, rep.Ports...)})
	}
}

func (c *Console) sandboxTerminal(w http.ResponseWriter, r *http.Request) {
	u, tok := c.user(r), c.token(r)
	if r.Header.Get("Origin") == "" {
		jsonErr(w, http.StatusForbidden, "origin ditolak")
		return
	}
	// WebSocket tidak tunduk pada CORS, jadi Origin wajib diperiksa di sini.
	c.sameOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := c.ownSandbox(w, r, u.ID)
		if b == nil {
			return
		}
		c.session(w, r, b, relay.PortTerminal, func(ctx context.Context) error {
			_, err := c.A.SessionUser(ctx, tok)
			return err
		})
	})).ServeHTTP(w, r)
}

// session menyambungkan WebSocket ke satu port di dalam sandbox sampai salah satu sisi selesai.
// valid diperiksa berkala: logout, akun nonaktif, atau token yang dicabut menutup sesi yang terbuka.
func (c *Console) session(w http.ResponseWriter, r *http.Request, b *store.Sandbox, port int, valid func(context.Context) error) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // Origin sudah diperiksa pemanggil
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	vm, err := c.Relay.Open(ctx, b.HostID, b.ID, port)
	if err != nil {
		_ = ws.Close(websocket.StatusTryAgainLater, err.Error()) // browser hanya bisa membaca alasan dari sini
		return
	}
	conn := relay.NetConn(ws)
	go func() {
		every := c.recheck
		if every == 0 {
			every = 30 * time.Second
		}
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			qctx, done := context.WithTimeout(ctx, 10*time.Second)
			err := valid(qctx)
			done()
			if errors.Is(err, store.ErrNotFound) { // database yang sedang sibuk tidak memutus sesi
				vm.Close()
				conn.Close()
				return
			}
		}
	}()
	relay.Pipe(conn, vm)
}
