package web

import (
	"context"
	"crypto/rand"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/httpx"
	"github.com/UnknowUser0/sky-runner/internal/relay"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

const (
	cliLoginTTL = 10 * time.Minute
	cliLoginMax = 1000 // login yang menunggu persetujuan, semua pengguna
)

// registerCLI: /api/cli/v1 dipakai sky-sandbox-cli dan hanya menerima token CLI; token itu tidak
// berlaku di /api/v1, dan cookie sesi tidak berlaku di sini.
func (c *Console) registerCLI(mux *http.ServeMux, limit func(http.Handler) http.Handler) {
	mux.Handle("POST /api/cli/v1/login", limit(c.api(http.HandlerFunc(c.cliLogin))))
	mux.Handle("POST /api/cli/v1/login/poll", httpx.NewLimiter(120, time.Minute).Wrap(c.api(http.HandlerFunc(c.cliPoll))))
	mux.Handle("GET /api/cli/v1/sandboxes", c.cliAuth(c.cliSandboxes))
	mux.Handle("POST /api/cli/v1/sandboxes/{id}/ssh", c.cliAuth(c.cliKey))
	mux.Handle("GET /api/cli/v1/sandboxes/{id}/ssh", c.cliAuth(c.cliSSH))

	mux.Handle("GET /api/v1/me/cli", c.authedAny(c.cliDevices))
	mux.Handle("DELETE /api/v1/me/cli/{id}", c.authedAny(c.cliRevoke))
	mux.Handle("GET /api/v1/me/cli/login/{code}", c.authedAny(c.cliApprove))
	mux.Handle("POST /api/v1/me/cli/login/{code}", c.authedAny(c.cliApprove))
}

// cliLogin yang menunggu disetujui di browser.
type cliLogin struct {
	code, device, key string
	expires           time.Time
	user              int64 // 0 = belum disetujui
}

// cliLogins menyimpan login yang menunggu, dengan rahasia milik CLI sebagai kuncinya.
// shortcut: di memori satu controller, hilang saat restart; ulangi `login`.
type cliLogins struct {
	mu sync.Mutex
	m  map[string]*cliLogin
}

func (l *cliLogins) add(device, key string) (code, secret string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]*cliLogin{}
	}
	for s, p := range l.m {
		if time.Now().After(p.expires) {
			delete(l.m, s)
		}
	}
	if len(l.m) >= cliLoginMax {
		return "", "", false
	}
	code, secret = rand.Text()[:8], rand.Text()+rand.Text()
	l.m[secret] = &cliLogin{code: code, device: device, key: key, expires: time.Now().Add(cliLoginTTL)}
	return code, secret, true
}

// approve mencari login menurut kodenya; user > 0 sekaligus menyetujuinya. Login yang sudah disetujui
// tidak ditemukan lagi, jadi kode hanya berlaku sekali.
func (l *cliLogins) approve(code string, user int64) (device string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.m {
		if p.code == code && p.user == 0 && time.Now().Before(p.expires) {
			p.user = user
			return p.device, true
		}
	}
	return "", false
}

// take mengambil login yang sudah disetujui, sekali saja.
func (l *cliLogins) take(secret string) (p cliLogin, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	q := l.m[secret]
	if q == nil || time.Now().After(q.expires) {
		return p, false
	}
	if q.user != 0 {
		delete(l.m, secret)
	}
	return *q, true
}

var sshKeyRe = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]{68}$`)

func (c *Console) cliLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Device string `json:"device"`
		Key    string `json:"key"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Device = clip(in.Device); in.Device == "" || !sshKeyRe.MatchString(in.Key) {
		jsonErr(w, http.StatusBadRequest, "nama perangkat dan kunci SSH ed25519 wajib diisi")
		return
	}
	base, err := c.baseURL(r)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	code, secret, ok := c.logins.add(in.Device, in.Key)
	if !ok {
		jsonErr(w, http.StatusTooManyRequests, "terlalu banyak login yang menunggu; coba lagi nanti")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "secret": secret, "url": base + "/dashboard#/cli/" + code})
}

func (c *Console) cliPoll(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Secret string `json:"secret"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	p, known := c.logins.take(in.Secret)
	if !known {
		jsonErr(w, http.StatusGone, "login kedaluwarsa; jalankan perintah login lagi")
		return
	}
	if p.user == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"pending": true})
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	tok, err := c.A.CreateCLIToken(ctx, p.user, p.device, p.key)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok})
}

// cliApprove: GET menampilkan perangkat yang meminta masuk, POST menyetujuinya.
func (c *Console) cliApprove(w http.ResponseWriter, r *http.Request) {
	var user int64
	if r.Method == http.MethodPost {
		user = c.user(r).ID
	}
	device, ok := c.logins.approve(strings.ToUpper(r.PathValue("code")), user)
	if !ok {
		c.fail(w, store.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": device})
}

func (c *Console) cliDevices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	l, err := c.A.CLIDevices(ctx, c.user(r).ID)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": append([]store.CLIDevice{}, l...)})
}

func (c *Console) cliRevoke(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		c.fail(w, store.ErrNotFound)
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.DeleteCLIToken(ctx, c.user(r).ID, id); err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- dipakai sky-sandbox-cli ---------------------------------------------------------

type cliKey struct{}

func cliToken(r *http.Request) string {
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return tok
}

func (c *Console) cliAuth(f http.HandlerFunc) http.Handler {
	return c.api(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := timeout(r)
		u, key, err := c.A.CLITokenUser(ctx, cliToken(r))
		cancel()
		if err != nil {
			jsonErr(w, http.StatusUnauthorized, "belum masuk")
			return
		}
		ctx = context.WithValue(context.WithValue(r.Context(), userKey{}, u), cliKey{}, key)
		f(w, r.WithContext(ctx))
	}))
}

func (c *Console) cliSandboxes(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	l, err := c.A.UserSandboxes(ctx, c.user(r).ID)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": append([]store.Sandbox{}, l...)})
}

// cliKey memasang kunci SSH perangkat ini di sandbox dan mengembalikan kunci host-nya.
func (c *Console) cliKey(w http.ResponseWriter, r *http.Request) {
	b := c.ownSandbox(w, r, c.user(r).ID)
	if b == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	rep, err := c.guest(ctx, b, map[string]any{"op": "key", "key": r.Context().Value(cliKey{})})
	var host string
	if err == nil {
		f := strings.Fields(rep.HostKey) // tanpa komentar
		if len(f) >= 2 {
			host = f[0] + " " + f[1]
		}
		if !sshKeyRe.MatchString(host) {
			err = relay.ErrRefused
		}
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"host_key": host})
}

func (c *Console) cliSSH(w http.ResponseWriter, r *http.Request) {
	tok := cliToken(r)
	b := c.ownSandbox(w, r, c.user(r).ID)
	if b == nil {
		return
	}
	c.session(w, r, b, relay.PortSSH, func(ctx context.Context) error {
		_, _, err := c.A.CLITokenUser(ctx, tok)
		return err
	})
}
