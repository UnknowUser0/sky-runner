// Package forge menghubungkan Gitea dan GitLab ke antrean yang sama dengan GitHub (ADR-0007):
// webhook masuk, pendaftaran runner sekali pakai, penghapusan runner, dan cek fork.
package forge

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/secretbox"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/webhook"
)

const (
	Gitea  = "gitea"
	GitLab = "gitlab"
)

// platform adalah perbedaan antara Gitea dan GitLab.
type platform interface {
	// verify memastikan token dan pemiliknya benar, lalu mengembalikan nama resmi dan jenis akunnya.
	verify(ctx context.Context, c *conn) (owner, accountType string, err error)
	// event menerjemahkan webhook yang sudah terbukti asli; nil = bukan urusan kita.
	event(ctx context.Context, m *Manager, c *conn, r *http.Request, body []byte) (*store.JobEvent, labels.Decision, error)
	signed(secret string, r *http.Request, body []byte) bool
	register(ctx context.Context, c *conn, t *store.JITTarget, vmID string) (*RunnerConfig, error)
	deleteRunner(ctx context.Context, c *conn, repo string, id int64) error
	isFork(ctx context.Context, c *conn, repo string, runID int64) (bool, error)

	// Akun pengguna (ADR-0008).
	oauth() oauth
	me(ctx context.Context, c *conn) (id int64, login string, err error)
	repos(ctx context.Context, c *conn) ([]Repo, error)
	repo(ctx context.Context, c *conn, id int64) (Repo, error)
	addHook(ctx context.Context, c *conn, r Repo, url, secret string) (int64, error)
	deleteHook(ctx context.Context, c *conn, r Repo, hook int64) error
}

var platforms = map[string]platform{Gitea: gitea{}, GitLab: gitlab{}}

// RunnerConfig dikirim ke VM lewat jalur yang sama dengan JIT config GitHub. Bentuknya JSON polos,
// sedangkan milik GitHub base64, jadi guest bisa membedakannya. Dibaca cmd/sky-guest/forge.go.
type RunnerConfig struct {
	Kind  string `json:"kind"`
	URL   string `json:"url"`
	Token string `json:"token"` // milik satu runner sekali pakai, bukan access token admin
	ID    int64  `json:"id"`
	UUID  string `json:"uuid,omitempty"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Manager memegang koneksi yang tersimpan di database.
type Manager struct {
	Store  *store.Store
	Box    *secretbox.Box
	Labels *labels.Holder
	Log    *slog.Logger
}

// conn adalah koneksi dengan kredensial yang sudah dibuka.
type conn struct {
	id                             int64
	kind, base, owner, token, hook string

	account int64  // nomor akun pengguna di platform; 0 = koneksi access token milik admin
	repo    string // akun pengguna: repo webhook yang sedang diproses
}

// covers: repo ini dilayani koneksi ini.
func (c *conn) covers(repo string) bool {
	if c.account != 0 {
		return c.repo != "" && repo == c.repo
	}
	return underOwner(repo, c.owner)
}

// aad mengikat token ke server dan pemiliknya: baris yang dialihkan ke server lain gagal dibuka.
func aad(name, kind, base, owner string) string {
	return strings.Join([]string{"forge", name, kind, base, owner}, "\x00")
}

func (m *Manager) open(f *store.Forge) (*conn, error) {
	owner := f.Owner
	if f.ExternalID != 0 {
		owner = accountOwner(f.ExternalID)
	}
	tok, err := m.Box.Open(f.Token, aad("token", f.Kind, f.BaseURL, owner))
	if err != nil {
		return nil, fmt.Errorf("kredensial koneksi %d tidak bisa dibuka (SKY_MASTER_KEY berubah?): %w", f.ID, err)
	}
	hook, err := m.Box.Open(f.Secret, aad("webhook", f.Kind, f.BaseURL, owner))
	if err != nil {
		return nil, fmt.Errorf("webhook secret koneksi %d tidak bisa dibuka: %w", f.ID, err)
	}
	return &conn{id: f.ID, kind: f.Kind, base: f.BaseURL, owner: f.Owner, token: string(tok), hook: string(hook), account: f.ExternalID}, nil
}

func (m *Manager) load(ctx context.Context, id int64) (*conn, error) {
	f, err := m.Store.Forge(ctx, id)
	if err != nil {
		return nil, err
	}
	if soon := time.Now().Add(time.Minute); f.ExternalID != 0 && f.Expires != nil && f.Expires.Before(soon) {
		if f, err = m.refresh(ctx, id, soon); err != nil {
			return nil, err
		}
	}
	return m.open(f)
}

// Info adalah satu koneksi untuk konsol admin.
type Info struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	BaseURL       string `json:"base_url"`
	Owner         string `json:"owner"`
	WebhookSecret string `json:"webhook_secret"`
	WebhookURL    string `json:"webhook_url"` // diisi lapisan web
	Broken        bool   `json:"broken"`      // kredensial tidak bisa dibuka, token harus diisi ulang
}

func (m *Manager) List(ctx context.Context) ([]Info, error) {
	l, err := m.Store.Forges(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(l))
	for _, f := range l {
		i := Info{ID: f.ID, Kind: f.Kind, BaseURL: f.BaseURL, Owner: f.Owner}
		if c, err := m.open(&f); err != nil {
			m.Log.Error("koneksi tidak bisa dibuka", "forge", f.ID, "err", err)
			i.Broken = true
		} else {
			i.WebhookSecret = c.hook
		}
		out = append(out, i)
	}
	return out, nil
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{store.ErrInvalidValue}, a...)...)
}

// Connect mengecek token ke platformnya lalu menyimpan koneksi. Server dan pemilik yang sama = ganti token.
func (m *Manager) Connect(ctx context.Context, kind, base, owner, token string) (int64, error) {
	p, ok := platforms[kind]
	if !ok {
		return 0, invalid("platform harus gitea atau gitlab")
	}
	base, err := cleanURL(base)
	if err != nil {
		return 0, err
	}
	c := &conn{kind: kind, base: base, owner: strings.Trim(strings.TrimSpace(owner), "/"), token: strings.TrimSpace(token)}
	if c.owner == "" || c.token == "" {
		return 0, invalid("pemilik dan token wajib diisi")
	}
	if strings.ContainsFunc(c.token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return 0, invalid("token berisi karakter yang tidak valid")
	}
	name, accountType, err := p.verify(ctx, c)
	if err != nil {
		return 0, invalid("%s", err.Error())
	}
	c.owner = name
	secret := make([]byte, 24)
	_, _ = rand.Read(secret)
	f := store.Forge{Kind: kind, BaseURL: base, Owner: name}
	if f.Token, err = m.Box.Seal([]byte(c.token), aad("token", kind, base, name)); err != nil {
		return 0, err
	}
	if f.Secret, err = m.Box.Seal([]byte(hex.EncodeToString(secret)), aad("webhook", kind, base, name)); err != nil {
		return 0, err
	}
	return m.Store.SaveForge(ctx, f, accountType)
}

func (m *Manager) Disconnect(ctx context.Context, id int64) error {
	return m.Store.DisconnectForge(ctx, id)
}

func cleanURL(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", invalid("alamat server harus seperti https://git.contoh.com")
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/"), nil
}

// Issue mendaftarkan runner sekali pakai untuk VM dan mengembalikan config untuk guest.
func (m *Manager) Issue(ctx context.Context, t *store.JITTarget, vmID string) (cfg string, runnerID int64, err error) {
	c, err := m.load(ctx, t.InstallationID)
	if err != nil {
		return "", 0, err
	}
	rc, err := platforms[c.kind].register(ctx, c, t, vmID)
	if err != nil {
		return "", 0, err
	}
	rc.Kind, rc.URL, rc.Name, rc.Label = c.kind, c.base, vmID, t.Label
	b, err := json.Marshal(rc)
	return string(b), rc.ID, err
}

// DeleteRunner menghapus runner. Koneksi yang sudah diputus dianggap selesai: tokennya sudah tidak ada.
func (m *Manager) DeleteRunner(ctx context.Context, installation int64, repo string, runnerID int64) error {
	c, err := m.load(ctx, installation)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	err = platforms[c.kind].deleteRunner(ctx, c, repo, runnerID)
	if isStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}

// IsFork: run berasal dari fork, atau asalnya tidak bisa dipastikan.
func (m *Manager) IsFork(ctx context.Context, installation int64, repo string, runID int64) (bool, error) {
	c, err := m.load(ctx, installation)
	if err != nil {
		return false, err
	}
	return platforms[c.kind].isFork(ctx, c, repo, runID)
}

// ServeHTTP menangani POST /webhook/{id}.
func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhook.MaxBody))
	if err != nil {
		http.Error(w, "body terlalu besar", http.StatusRequestEntityTooLarge)
		return
	}
	log := m.Log.With("forge", id)
	// Repo milik akun pengguna membawa nomornya di alamat webhook.
	var rp store.ForgeRepo
	if q := r.URL.Query().Get("repo"); q != "" {
		n, _ := strconv.ParseInt(q, 10, 64)
		if rp, err = m.Store.ForgeRepo(r.Context(), id, n); errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
	}
	var c *conn
	if err == nil {
		c, err = m.load(r.Context(), id)
	}
	if errors.Is(err, store.ErrNotFound) || err == nil && (c.account != 0) != (rp.ID != 0) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Error("webhook tidak bisa diproses", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	p := platforms[c.kind]
	secret := c.hook
	if c.account != 0 && secret != "" {
		secret = repoSecret(secret, rp.ID)
	}
	if secret == "" || !p.signed(secret, r, body) {
		log.Warn("webhook signature tidak valid", "remote", r.RemoteAddr)
		http.Error(w, "signature tidak valid", http.StatusUnauthorized)
		return
	}
	// Gitea menunggu jawaban 5 detik dan GitLab 10 detik; panggilan API di sini harus lebih cepat.
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	var ev *store.JobEvent
	var d labels.Decision
	mine := true
	if c.account != 0 {
		mine, err = m.confirmRepo(ctx, c, rp, body)
	}
	if err == nil && mine {
		ev, d, err = p.event(ctx, m, c, r, body)
	}
	switch {
	case errors.Is(err, errPayload):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		log.Error("webhook gagal diproses", "err", err)
		http.Error(w, "platform tidak bisa dihubungi", http.StatusBadGateway)
		return
	case ev == nil:
		w.WriteHeader(http.StatusAccepted)
		return
	case !c.covers(ev.RepoFullName):
		log.Warn("webhook dari repo di luar pemilik koneksi diabaikan", "repo", ev.RepoFullName, "owner", c.owner)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	ev.InstallationID = c.id
	// Kunci idempotency dihitung sendiri: GitLab tidak selalu mengirim nomor delivery,
	// dan nomor dari server lain tidak boleh bisa bentrok dengan milik GitHub.
	sum := sha256.Sum256(fmt.Appendf(nil, "%d\x00%s\x00%s", c.id, r.Header.Get("X-Gitea-Delivery"), body))
	ev.DeliveryGUID = hex.EncodeToString(sum[:16])
	if !strings.HasPrefix(ev.HTMLURL, "https://") && !strings.HasPrefix(ev.HTMLURL, "http://") {
		ev.HTMLURL = "" // menjadi href di konsol
	}
	out, reason, err := m.Store.ApplyWorkflowJob(r.Context(), *ev, d)
	if err != nil {
		log.Error("gagal memproses job", "job", ev.ExternalID, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	attrs := []any{"action", ev.Action, "job", ev.ExternalID, "repo", ev.RepoFullName, "label", d.Label, "outcome", out}
	if reason != "" {
		log.Warn("job", append(attrs, "reason", reason)...)
	} else {
		log.Info("job", attrs...)
	}
	w.WriteHeader(http.StatusAccepted)
}

var errPayload = errors.New("payload tidak valid")

func underOwner(repo, owner string) bool {
	return len(repo) > len(owner)+1 && repo[len(owner)] == '/' && strings.EqualFold(repo[:len(owner)], owner)
}

// ---------------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------------

type statusError struct {
	status int
	msg    string
	code   string // "error" dari jawaban OAuth, mis. invalid_grant
}

func (e *statusError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("server menjawab %d %s", e.status, e.msg))
}

func isStatus(err error, status ...int) bool {
	var se *statusError
	if !errors.As(err, &se) {
		return false
	}
	for _, s := range status {
		if se.status == s {
			return true
		}
	}
	return false
}

// Pengalihan ditolak supaya token tidak terkirim ke alamat lain.
var client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// call mengirim satu request JSON; auth kosong = tanpa header Authorization.
func (c *conn) call(ctx context.Context, auth, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sky-runner")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err // url.Error: alamat dan sebab, tanpa header
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Message any    `json:"message"`
			Error   any    `json:"error"`
			Desc    string `json:"error_description"`
		}
		_ = json.Unmarshal(raw, &e)
		msg, _ := e.Message.(string)
		se := &statusError{status: resp.StatusCode}
		if e.Desc != "" { // API biasa juga memakai "error", tanpa penjelasan
			se.code, _ = e.Error.(string)
		}
		if msg == "" {
			msg = e.Desc
		}
		se.msg = msg[:min(len(msg), 200)]
		return se
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("jawaban %s bukan JSON yang dikenal", path)
	}
	return nil
}
