// Package web melayani API JSON control plane (/api/v1) dan UI Svelte yang
// di-embed (internal/web/dist, dibangun dari ui/ oleh Dockerfile/CI).
package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/cache"
	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/ghconf"
	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/httpx"
	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/mailer"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/update"
)

// Admin adalah operasi yang dipakai API (Store asli, atau fake di test).
type Admin interface {
	Reader
	JobDetail(ctx context.Context, jobID int64) (*store.JobRow, []store.VMEvent, error)
	Load(ctx context.Context) ([]store.LoadPoint, error)
	JobsPage(ctx context.Context, status string, f store.Query) (*store.JobsPage, error)
	HostsPage(ctx context.Context, f store.Query) (*store.Page[store.HostRow], error)
	HostDetail(ctx context.Context, id string) (*store.HostDetail, error)
	Fleet(ctx context.Context, agentVersion string) (*store.Fleet, error)
	TenantsPage(ctx context.Context, f store.Query) (*store.Page[store.TenantRow], error)
	Tenant(ctx context.Context, installation int64) (*store.TenantRow, error)
	TenantAlerts(ctx context.Context) (*store.Page[store.TenantRow], error)
	CreateJoinToken(ctx context.Context, ttl time.Duration, name string) (string, error)
	DeleteHost(ctx context.Context, id string) error
	JoinTokenStatus(ctx context.Context, id string) (store.JoinStatus, error)
	RevokeHost(ctx context.Context, hostID string) error
	SetHostDraining(ctx context.Context, host string, drain bool) error
	SetHostUpgrade(ctx context.Context, id string, on bool) error
	SetHostImages(ctx context.Context, id string, images []string) error
	SetHostDisks(ctx context.Context, id string, disks []string) error
	UpdateTenant(ctx context.Context, installation int64, u store.TenantUpdate) error

	UserCount(ctx context.Context) (int, error)
	CreateFirstUser(ctx context.Context, username, hash string) (*store.User, error)
	UserByName(ctx context.Context, username string) (*store.User, string, error)
	CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error)
	SessionUser(ctx context.Context, tok string) (*store.User, error)
	DeleteSession(ctx context.Context, tok string) error

	Stats(ctx context.Context, rng string) (*store.Stats, error)
	HostUsage(ctx context.Context, id, rng string) (*store.HostUsage, error)
	GlobalLimits(ctx context.Context) (store.LimitSet, error)
	SetGlobalLimits(ctx context.Context, in store.LimitSet) error
	UsersPage(ctx context.Context, f store.Query) (*store.Page[store.UserRow], error)
	CreateUser(ctx context.Context, username, hash, role string) (*store.User, error)
	SetUserDisabled(ctx context.Context, id int64, disabled bool) error
	SetUserRole(ctx context.Context, id int64, role, by string) error
	DeleteUser(ctx context.Context, id int64) error
	Labels(ctx context.Context) ([]store.LabelRow, error)
	LabelSet(ctx context.Context) (*labels.Set, error)
	Fingerprint(ctx context.Context) (map[string]string, error)
	CreateLabel(ctx context.Context, r store.LabelRow) error
	UpdateLabel(ctx context.Context, old string, r store.LabelRow) error
	DeleteLabel(ctx context.Context, name string) error
	LinkGitHub(ctx context.Context, userID, ghID int64, login, avatar string) error
	CreateInvite(ctx context.Context, email, role string, invitedBy int64) (string, error)
	InvitesPage(ctx context.Context, f store.Query) (*store.Page[store.Invite], error)
	SandboxSettings(ctx context.Context) (store.SandboxSettings, error)
	SetSandboxSettings(ctx context.Context, c store.SandboxSettings) error
	SandboxesPage(ctx context.Context, f store.Query) (*store.SandboxPage, error)
	SandboxOSes(ctx context.Context) ([]store.SandboxOS, error)
	CreateSandbox(ctx context.Context, userID int64, name, os, size string, hours int) (*store.Sandbox, error)
	UserSandboxes(ctx context.Context, userID int64) ([]store.Sandbox, error)
	UserSandbox(ctx context.Context, userID int64, id string) (*store.Sandbox, error)
	WakeSandbox(ctx context.Context, userID int64, id string) error
	TouchSandbox(ctx context.Context, id string) error
	RestoreSandbox(ctx context.Context, userID int64, id string) error
	StopSandbox(ctx context.Context, userID int64, id string) error
	PauseSandbox(ctx context.Context, userID int64, id string) error
	SetSandboxPorts(ctx context.Context, id string, ports []store.SandboxPort) error
	CreateCLIToken(ctx context.Context, userID int64, device, sshKey string) (string, error)
	CLITokenUser(ctx context.Context, tok string) (*store.User, string, error)
	CLIDevices(ctx context.Context, userID int64) ([]store.CLIDevice, error)
	DeleteCLIToken(ctx context.Context, userID, id int64) error
	RevokeInvite(ctx context.Context, id int64) error
	InviteEmail(ctx context.Context, tok string) (string, error)
	AcceptInvite(ctx context.Context, tok, hash string) (*store.User, error)
	Notifications(ctx context.Context, userID int64, role string, page int) (*store.NotifPage, error)
	MarkNotificationsRead(ctx context.Context, userID int64) error
	SyncUserInstallations(ctx context.Context, userID int64, in []store.Install) error
	UserTenants(ctx context.Context, userID int64) ([]store.TenantRow, error)
	UserOwns(ctx context.Context, userID, installation int64) (bool, error)
	UserJobs(ctx context.Context, userID int64, f store.JobFilter) (*store.JobPage, error)
	RunningJobs(ctx context.Context, userID int64, f store.LiveFilter) (*store.LivePage, error)
	TenantRepos(ctx context.Context, installation int64) (string, []string, error)
	SetTenantRepos(ctx context.Context, installation int64, mode string, repos []string) error

	OpenSignup(ctx context.Context) (bool, error)
	SetOpenSignup(ctx context.Context, open bool) error
	HasGitHubOnlyUser(ctx context.Context) (bool, error)
	GitHubUser(ctx context.Context, ghID int64, login, avatar string, create bool) (*store.User, error)
	Capacity(ctx context.Context) (*store.PoolCapacity, error)
	PublicRunners(ctx context.Context, f store.LiveFilter) (*store.LivePage, error)
	PrivateAccess(ctx context.Context, userID, installation int64) (store.PrivateAccess, error)
}

// GitHub adalah pengaturan GitHub App (ghconf.Manager, atau fake di test).
type GitHub interface {
	Status() ghconf.Status
	WebhookSecretText(ctx context.Context) (string, error)
	Connect(ctx context.Context, appID int64, pem string) (string, error)
	ConnectOAuth(ctx context.Context, clientID, secret string) error
	OAuthCreds() (id, secret string, ok bool)
	Repos(ctx context.Context, installation int64) ([]github.Repo, error)
	RepoPrivate(ctx context.Context, installation int64, repo string) (bool, error)
	CanReadRepo(ctx context.Context, installation int64, repo, login string, userID int64) (bool, error)
	JobLog(ctx context.Context, installation int64, repo string, jobID int64) (*github.JobLog, error)
}

//go:embed all:dist
var distFS embed.FS

const (
	cookieName = "sky_session"
	sessionTTL = 7 * 24 * time.Hour
	joinTTL    = time.Hour // masa berlaku join token dari konsol
)

// Console: API + UI. Akun pertama dibuat lewat halaman setup (hanya saat belum ada user).
type Console struct {
	A  Admin
	GH GitHub
	// Forges: koneksi Gitea dan GitLab; nil = route-nya tidak dipasang (test).
	Forges  *forge.Manager
	Version string
	// AgentVersion: versi sky-agent yang dibawa controller ini; host lain versi perlu di-upgrade.
	AgentVersion string
	Log          *slog.Logger
	// Cache menyimpan jawaban baca sebentar supaya banyak penonton tidak berarti banyak query; nil = tanpa Redis.
	Cache *cache.Cache
	// Limit membungkus endpoint login/setup (rate limit per IP); nil = tanpa batas.
	Limit func(http.Handler) http.Handler
	// Updates memberi status pemeriksaan rilis terbaru; nil = cek update mati.
	Updates func() update.Status
	// PublicURL: alamat control plane (SKY_PUBLIC_URL). Kosong = dari header Host.
	PublicURL string
	// GitHubWebURL: https://github.com (atau host GitHub Enterprise) untuk tautan instalasi.
	GitHubWebURL string
	// OAuth: mengaitkan akun GitHub ke pengguna; nil = pengaitan mati.
	OAuth *github.OAuth
	// Labels: label yang dipakai webhook; diperbarui saat admin mengubah label. nil = tidak diperbarui (test).
	Labels *labels.Holder
	// Mail: SMTP untuk email undangan; tidak aktif = tautan undangan ditampilkan ke admin.
	Mail mailer.Config
	// oauthPending: state OAuth -> user yang memulainya (cookie sesi Strict tidak ikut
	// saat GitHub mengalihkan balik). shortcut: di memori, hilang saat restart; ulangi saja.
	oauthPending sync.Map
	// Relay membuka sesi ke sandbox lewat agent; nil = sandbox tidak tersedia.
	Relay interface {
		Open(ctx context.Context, hostID, vm string, port int) (net.Conn, error)
	}
	// recheck: jeda pemeriksaan ulang pemilik sesi terminal dan SSH yang sedang terbuka.
	recheck  time.Duration
	logins   cliLogins
	hub      hub
	logLimit *httpx.Limiter
	// dist menggantikan UI yang di-embed (test).
	dist fs.FS
}

// Register memasang semua route di mux.
func (c *Console) Register(mux *http.ServeMux) {
	if c.Cache == nil {
		c.Cache, _ = cache.New("", c.Log)
	}
	limit := c.Limit
	if limit == nil {
		limit = func(h http.Handler) http.Handler { return h }
	}
	pub := func(f http.HandlerFunc) http.Handler { return c.api(http.HandlerFunc(f)) }
	mux.Handle("GET /api/v1/state", pub(c.state))
	mux.Handle("POST /api/v1/setup", limit(c.api(c.sameOrigin(http.HandlerFunc(c.setup)))))
	mux.Handle("POST /api/v1/login", limit(c.api(c.sameOrigin(http.HandlerFunc(c.login)))))
	mux.Handle("POST /api/v1/logout", c.api(c.sameOrigin(http.HandlerFunc(c.logout))))

	mux.Handle("GET /auth/github/start", limit(http.HandlerFunc(c.githubStart)))
	mux.Handle("GET /auth/github/callback", limit(http.HandlerFunc(c.githubCallback)))
	mux.Handle("POST /api/v1/invite/lookup", limit(c.api(c.sameOrigin(http.HandlerFunc(c.inviteLookup)))))
	mux.Handle("POST /api/v1/invite/accept", limit(c.api(c.sameOrigin(http.HandlerFunc(c.inviteAccept)))))
	c.registerWorkspaces(mux)
	c.registerPublic(mux)
	c.registerSandboxes(mux)
	c.registerCLI(mux, limit)

	mux.Handle("GET /api/v1/events", c.authedAny(c.events))
	mux.Handle("GET /api/v1/overview", c.authed(c.overview))
	mux.Handle("GET /api/v1/hosts", c.authed(c.hosts))
	mux.Handle("GET /api/v1/hosts/{id}", c.authed(c.host))
	mux.Handle("GET /api/v1/host-usage/{id}", c.authed(c.hostUsage))
	mux.Handle("POST /api/v1/hosts", c.authed(c.hostNew))
	mux.Handle("GET /api/v1/hosts/join/{id}", c.authed(c.joinStatus))
	mux.Handle("POST /api/v1/hosts/{id}/revoke", c.authed(c.hostRevoke))
	mux.Handle("DELETE /api/v1/hosts/{id}", c.authed(c.hostDelete))
	mux.Handle("POST /api/v1/hosts/{id}/drain", c.authed(c.hostDrain(true)))
	mux.Handle("POST /api/v1/hosts/{id}/undrain", c.authed(c.hostDrain(false)))
	mux.Handle("POST /api/v1/hosts/{id}/upgrade", c.authed(c.hostUpgrade(true)))
	mux.Handle("DELETE /api/v1/hosts/{id}/upgrade", c.authed(c.hostUpgrade(false)))
	mux.Handle("PUT /api/v1/hosts/{id}/images", c.authed(c.hostImages))
	mux.Handle("PUT /api/v1/hosts/{id}/disks", c.authed(c.hostDisks))
	mux.Handle("GET /api/v1/jobs", c.authed(c.jobs))
	mux.Handle("GET /api/v1/jobs/{id}", c.authed(c.job))
	mux.Handle("GET /api/v1/running", c.authed(c.running(func(*http.Request) int64 { return 0 })))
	mux.Handle("GET /api/v1/tenants", c.authed(c.tenants))
	mux.Handle("GET /api/v1/tenants/{id}", c.authed(c.tenant))
	mux.Handle("GET /api/v1/tenants/alerts", c.authed(c.tenantAlerts))
	mux.Handle("PATCH /api/v1/tenants/{id}", c.authed(c.tenantUpdate))
	mux.Handle("GET /api/v1/github", c.authed(c.githubGet))
	mux.Handle("PUT /api/v1/github", c.authed(c.githubPut))
	if c.Forges != nil {
		mux.Handle("GET /api/v1/forges", c.authed(c.forgeList))
		mux.Handle("POST /api/v1/forges", c.authed(c.forgeConnect))
		mux.Handle("DELETE /api/v1/forges/{id}", c.authed(c.forgeDisconnect))
		mux.Handle("PUT /api/v1/forges/apps/{kind}", c.authed(c.forgeAppPut))
		mux.Handle("DELETE /api/v1/forges/apps/{kind}", c.authed(c.forgeAppDelete))
		mux.Handle("GET /auth/{kind}/start", limit(http.HandlerFunc(c.forgeStart)))
		mux.Handle("GET /auth/{kind}/callback", limit(http.HandlerFunc(c.forgeCallback)))
		mux.Handle("DELETE /api/v1/me/logins/{kind}", c.authedAny(c.meForgeUnlink))
		mux.Handle("PUT /api/v1/me/installations/{id}/repos/{repo}", c.authedAny(c.meForgeRepo(true)))
		mux.Handle("DELETE /api/v1/me/installations/{id}/repos/{repo}", c.authedAny(c.meForgeRepo(false)))
	}
	mux.Handle("GET /api/v1/updates", c.authed(c.updates))
	mux.Handle("GET /api/", c.api(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jsonErr(w, http.StatusNotFound, "endpoint tidak ada")
	})))
	mux.Handle("GET /{path...}", http.HandlerFunc(c.spa))
}

// --- UI statis -------------------------------------------------------------------

func (c *Console) spa(w http.ResponseWriter, r *http.Request) {
	root := c.dist
	if root == nil {
		root, _ = fs.Sub(distFS, "dist")
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	f, err := root.Open(name)
	if err != nil || isDir(f) {
		// Rute SPA (mis. /dashboard) selalu dijawab index.html; file aset yang hilang tetap 404.
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
		if f, err = root.Open(name); err != nil {
			http.Error(w, "UI belum dibangun (jalankan `bun run build` di ui/, atau pakai image resmi). API tetap tersedia di /api/v1.", http.StatusServiceUnavailable)
			return
		}
	}
	defer f.Close()
	h := w.Header()
	if strings.HasPrefix(name, "assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // nama file memuat hash isi
	} else {
		h.Set("Cache-Control", "no-store")
	}
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https://avatars.githubusercontent.com; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	if name == "index.html" {
		// Pratinjau tautan (Open Graph) butuh alamat gambar yang lengkap.
		page, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, "UI tidak bisa dibaca", http.StatusInternalServerError)
			return
		}
		if base, err := c.baseURL(r); err == nil {
			page = bytes.Replace(page, []byte(`content="/og.png"`), []byte(`content="`+html.EscapeString(strings.TrimRight(base, "/"))+`/og.png"`), 1)
		}
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(page))
		return
	}
	rs, ok := f.(readSeeker)
	if !ok {
		http.Error(w, "aset tidak bisa dibaca", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, name, time.Time{}, rs)
}

type readSeeker interface {
	Read([]byte) (int, error)
	Seek(int64, int) (int64, error)
}

func isDir(f fs.File) bool { fi, err := f.Stat(); return err != nil || fi.IsDir() }

// --- helper JSON / sesi -------------------------------------------------------------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	return readJSONLimited(w, r, v)
}

// readJSONLimited membaca body yang batas ukurannya sudah dipasang pemanggil.
func readJSONLimited(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		jsonErr(w, http.StatusBadRequest, "JSON tidak valid")
		return false
	}
	return true
}

// api menambahkan header dasar pada semua jawaban API.
func (c *Console) api(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func (c *Console) token(r *http.Request) string {
	if ck, err := r.Cookie(cookieName); err == nil {
		return ck.Value
	}
	return ""
}

type userKey struct{}

// user: pengguna sesi ini. guard menaruhnya di context, jadi satu permintaan hanya sekali membaca sesi.
// Sesi sengaja tidak disimpan di Cache: logout dan akun yang dinonaktifkan harus berlaku seketika.
func (c *Console) user(r *http.Request) *store.User {
	if u, ok := r.Context().Value(userKey{}).(*store.User); ok {
		return u
	}
	tok := c.token(r)
	if tok == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	u, err := c.A.SessionUser(ctx, tok)
	if err != nil {
		return nil
	}
	return u
}

// authed: wajib login sebagai admin (workspace admin).
func (c *Console) authed(f http.HandlerFunc) http.Handler { return c.guard("admin", f) }

// authedAny: wajib login, role apa pun (workspace user: /api/v1/me/...).
func (c *Console) authedAny(f http.HandlerFunc) http.Handler { return c.guard("", f) }

// guard: wajib login (dan role bila diisi); metode selain GET juga wajib lolos cek origin (CSRF).
func (c *Console) guard(role string, f http.HandlerFunc) http.Handler {
	h := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := c.user(r)
		if u == nil {
			jsonErr(w, http.StatusUnauthorized, "belum masuk")
			return
		}
		if role != "" && u.Role != role {
			jsonErr(w, http.StatusForbidden, "hanya untuk admin")
			return
		}
		if r.Method != http.MethodGet {
			w = &bumpWriter{w, c.Cache}
		}
		f(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	}))
	safe := c.api(h)
	unsafe := c.api(c.sameOrigin(h))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			safe.ServeHTTP(w, r)
			return
		}
		unsafe.ServeHTTP(w, r)
	})
}

func (c *Console) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		// TLS diakhiri reverse proxy, jadi r.TLS nil di controller. Secure tetap
		// dipasang kecuali akses langsung http ke localhost (pengembangan).
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" ||
			strings.HasPrefix(c.PublicURL, "https://") || !isLocal(r.Host),
	})
}

// baseURL: alamat control plane untuk perintah pemasangan agent dan webhook GitHub.
func (c *Console) baseURL(r *http.Request) (string, error) {
	if c.PublicURL != "" {
		return c.PublicURL, nil
	}
	scheme := "https"
	if r.Header.Get("X-Forwarded-Proto") == "http" || (r.TLS == nil && isLocal(r.Host)) {
		scheme = "http"
	}
	if r.Host == "" || strings.Trim(r.Host, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-:[]") != "" {
		return "", errors.New("header Host tidak valid; isi SKY_PUBLIC_URL")
	}
	return scheme + "://" + r.Host, nil
}

// installCommand: satu perintah untuk mesin agent. Skrip diunduh dari control
// plane ini sendiri, jadi versinya sama dengan controller dan tidak perlu clone repo.
func installCommand(base, token string) string {
	cmd := "curl -fsSL " + base + "/install/agent.sh | sudo bash -s -- --controller " + base + " --join " + token
	if strings.HasPrefix(base, "http://") {
		cmd += " --allow-http" // hanya untuk uji lokal; token lewat koneksi tanpa TLS
	}
	return cmd
}

// registerCommand: untuk mesin yang sudah punya sky-agent. Hanya mendaftarkan host
// dengan token ini, lalu me-restart service supaya memakai kredensial baru.
func registerCommand(base, token string) string {
	env := ""
	if strings.HasPrefix(base, "http://") {
		env = "SKY_ALLOW_HTTP=1 " // hanya untuk uji lokal
	}
	return "sudo " + env + "sky-agent register --controller " + base + " --join " + token + " && sudo systemctl restart sky-agent"
}

func isLocal(host string) bool {
	h := host
	if i := strings.LastIndex(h, ":"); i > 0 && !strings.HasSuffix(h, "]") {
		h = h[:i]
	}
	return h == "localhost" || h == "127.0.0.1" || h == "[::1]"
}

// sameOrigin menolak request lintas situs (CSRF), di samping cookie SameSite=Strict.
func (c *Console) sameOrigin(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || (u.Host != r.Host && u.Host != c.publicHost()) {
				jsonErr(w, http.StatusForbidden, "origin ditolak")
				return
			}
		} else if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
			jsonErr(w, http.StatusForbidden, "origin ditolak")
			return
		}
		h.ServeHTTP(w, r)
	})
}

// publicHost: host dari PublicURL. Reverse proxy yang mengganti header Host
// tetap lolos cek Origin.
func (c *Console) publicHost() string {
	if u, err := url.Parse(c.PublicURL); err == nil && u.Host != "" {
		return u.Host
	}
	return "\x00" // tidak pernah sama dengan host Origin
}

func (c *Console) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
	case errors.Is(err, store.ErrConflict):
		jsonErr(w, http.StatusConflict, strings.TrimPrefix(err.Error(), store.ErrConflict.Error()+": "))
	case errors.Is(err, store.ErrInvalidValue):
		jsonErr(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), store.ErrInvalidValue.Error()+": "))
	case errors.Is(err, store.ErrSandboxWait): // sky-sbx mengulang permintaannya
		jsonErr(w, http.StatusTooEarly, err.Error())
	case sandboxRefusal(err):
		jsonErr(w, http.StatusConflict, err.Error())
	default:
		c.Log.Error("api", "err", err)
		jsonErr(w, http.StatusServiceUnavailable, "database error")
	}
}

func timeout(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 10*time.Second)
}

// --- state, setup, login ---------------------------------------------------------------

// state dibaca UI pertama kali: perlu setup, sudah masuk, atau perlu login.
func (c *Console) state(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	n, err := c.A.UserCount(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	open, err := c.A.OpenSignup(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	st := c.GH.Status()
	link := c.OAuth != nil && st.OAuthConfigured && st.Configured
	// Pendaftaran ditutup: tombol masuk GitHub hanya untuk akun yang tidak punya cara masuk lain.
	signin := link && open
	if link && !open {
		if signin, err = c.A.HasGitHubOnlyUser(ctx); err != nil {
			c.fail(w, err)
			return
		}
	}
	out := map[string]any{"needs_setup": n == 0, "version": c.Version, "authenticated": false, "open_signup": open,
		"github_link": link, "github_signin": signin}
	if out["forge_link"], out["forge_signin"], err = c.forgeLogins(ctx, open); err != nil {
		c.fail(w, err)
		return
	}
	if u := c.user(r); u != nil {
		out["authenticated"], out["user"] = true, u
		out["connected"] = st.Configured || len(out["forge_link"].([]string)) > 0
		if u.Role == "admin" && out["connected"] == false && c.Forges != nil {
			l, err := c.Forges.Store.Forges(ctx) // koneksi access token saja juga sudah bisa menerima job
			if err != nil {
				c.fail(w, err)
				return
			}
			out["connected"] = len(l) > 0
		}
		if u.Role == "admin" {
			out["agent_version"] = c.AgentVersion
		}
		if u.Role == "admin" && c.Updates != nil {
			out["update"] = c.Updates()
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type creds struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (c *Console) startSession(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := c.newSession(w, r, u); err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (c *Console) newSession(w http.ResponseWriter, r *http.Request, u *store.User) error {
	ctx, cancel := timeout(r)
	defer cancel()
	tok, err := c.A.CreateSession(ctx, u.ID, sessionTTL)
	if err == nil {
		c.setCookie(w, r, tok, int(sessionTTL.Seconds()))
	}
	return err
}

// setup membuat super admin pertama. Setelah ada satu user, endpoint ini selalu 409.
func (c *Console) setup(w http.ResponseWriter, r *http.Request) {
	var in creds
	if !readJSON(w, r, &in) {
		return
	}
	email, ok := normEmail(in.Email)
	if !ok {
		jsonErr(w, http.StatusBadRequest, "isi alamat email yang valid")
		return
	}
	if p := PasswordProblem(in.Password); p != "" {
		jsonErr(w, http.StatusBadRequest, p)
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		c.fail(w, err)
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	u, err := c.A.CreateFirstUser(ctx, email, hash)
	if errors.Is(err, store.ErrSetupDone) {
		jsonErr(w, http.StatusConflict, "setup sudah selesai; masuk dengan akun yang ada")
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("super admin dibuat", "id", u.ID)
	c.startSession(w, r, u)
}

// dummyHash menyamakan waktu respons login untuk username yang tidak ada.
var dummyHash, _ = HashPassword("dummy-password")

func (c *Console) login(w http.ResponseWriter, r *http.Request) {
	var in creds
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	u, hash, err := c.A.UserByName(ctx, strings.TrimSpace(in.Email))
	if errors.Is(err, store.ErrNotFound) {
		checkPassword(in.Password, dummyHash)
		jsonErr(w, http.StatusUnauthorized, "email atau password salah")
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	if !checkPassword(in.Password, hash) {
		jsonErr(w, http.StatusUnauthorized, "email atau password salah")
		return
	}
	c.startSession(w, r, u)
}

func (c *Console) logout(w http.ResponseWriter, r *http.Request) {
	if tok := c.token(r); tok != "" {
		ctx, cancel := timeout(r)
		defer cancel()
		_ = c.A.DeleteSession(ctx, tok)
	}
	c.setCookie(w, r, "", -1)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- data ---------------------------------------------------------------------------------

func (c *Console) overview(w http.ResponseWriter, r *http.Request) {
	c.cached(w, r, 0, []string{"hosts", "jobs"}, func(ctx context.Context) (any, error) {
		o, err := c.A.Overview(ctx)
		if err != nil {
			return nil, err
		}
		load, err := c.A.Load(ctx)
		if err != nil {
			return nil, err
		}
		fleet, err := c.A.Fleet(ctx, c.AgentVersion)
		return struct {
			*store.Overview
			Load  []store.LoadPoint `json:"load"`
			Fleet *store.Fleet      `json:"fleet"`
		}{o, load, fleet}, err
	})
}

func (c *Console) hosts(w http.ResponseWriter, r *http.Request) {
	c.cached(w, r, 0, []string{"hosts", "jobs"}, func(ctx context.Context) (any, error) { return c.A.HostsPage(ctx, query(r)) })
}

func (c *Console) host(w http.ResponseWriter, r *http.Request) {
	c.cached(w, r, 0, []string{"hosts", "jobs"}, func(ctx context.Context) (any, error) { return c.A.HostDetail(ctx, r.PathValue("id")) })
}

// hostNew membuat join token dan langsung menampilkannya (sekali; tidak disimpan
// dalam bentuk asli).
func (c *Console) hostNew(w http.ResponseWriter, r *http.Request) {
	base, err := c.baseURL(r)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	var in struct {
		Name string `json:"name"`
	}
	if r.ContentLength > 0 && !readJSON(w, r, &in) {
		return
	}
	tok, err := c.A.CreateJoinToken(ctx, joinTTL, strings.ToLower(strings.TrimSpace(in.Name)))
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("join token dibuat lewat konsol") // tanpa token
	writeJSON(w, http.StatusOK, map[string]any{
		"id": store.JoinTokenID(tok), "command": installCommand(base, tok), "register_command": registerCommand(base, tok), "expires_in": int(joinTTL.Seconds()),
	})
}

// joinStatus: dipanggil UI tiap beberapa detik sampai agent online.
func (c *Console) joinStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	st, err := c.A.JoinTokenStatus(ctx, r.PathValue("id"))
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (c *Console) hostRevoke(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.RevokeHost(ctx, id); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("host dicabut lewat konsol", "host", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *Console) hostDelete(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.DeleteHost(ctx, r.PathValue("id")); err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *Console) hostDrain(drain bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := timeout(r)
		defer cancel()
		if err := c.A.SetHostDraining(ctx, r.PathValue("id"), drain); err != nil {
			c.fail(w, err)
			return
		}
		c.Log.Info("status drain host diubah lewat konsol", "host", r.PathValue("id"), "drain", drain)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func (c *Console) hostUpgrade(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := timeout(r)
		defer cancel()
		if err := c.A.SetHostUpgrade(ctx, r.PathValue("id"), on); err != nil {
			c.fail(w, err)
			return
		}
		c.Log.Info("permintaan upgrade agent diubah lewat konsol", "host", r.PathValue("id"), "upgrade", on)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// hostImages mengganti daftar image yang boleh dijalankan host.
func (c *Console) hostImages(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Images []string `json:"images"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.SetHostImages(ctx, r.PathValue("id"), in.Images); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("image host diubah lewat konsol", "host", r.PathValue("id"), "images", in.Images)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// hostDisks mengganti disk yang boleh dipakai VM di host.
func (c *Console) hostDisks(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Disks []string `json:"disks"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.SetHostDisks(ctx, r.PathValue("id"), in.Disks); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("disk host diubah lewat konsol", "host", r.PathValue("id"), "disks", in.Disks)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *Console) jobs(w http.ResponseWriter, r *http.Request) {
	c.cached(w, r, 0, []string{"jobs"}, func(ctx context.Context) (any, error) {
		return c.A.JobsPage(ctx, r.URL.Query().Get("status"), query(r))
	})
}

// running: job yang berjalan milik user yang dikembalikan who, atau semua job bila 0.
func (c *Console) running(who func(*http.Request) int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := who(r)
		c.cached(w, r, id, []string{"jobs", "users"}, func(ctx context.Context) (any, error) { return c.A.RunningJobs(ctx, id, liveFilter(r)) })
	}
}

func (c *Console) job(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	j, vms, err := c.A.JobDetail(ctx, id)
	if err != nil {
		c.fail(w, err)
		return
	}
	j.URL = c.jobURL(j)
	writeJSON(w, http.StatusOK, map[string]any{"job": j, "vms": vms})
}

func (c *Console) githubWeb() string {
	if c.GitHubWebURL == "" {
		return "https://github.com"
	}
	return c.GitHubWebURL
}

// jobURL menunjuk ke log job di platformnya.
func (c *Console) jobURL(j *store.JobRow) string {
	if j.Provider != store.ProviderGitHub {
		return j.HTMLURL
	}
	return c.githubWeb() + "/" + j.Repo + "/actions/runs/" + strconv.FormatInt(j.RunID, 10) + "/job/" + strconv.FormatInt(j.ID, 10)
}

func (c *Console) tenants(w http.ResponseWriter, r *http.Request) {
	c.cached(w, r, 0, tenantTopics, func(ctx context.Context) (any, error) { return c.A.TenantsPage(ctx, query(r)) })
}

func (c *Console) tenantAlerts(w http.ResponseWriter, r *http.Request) {
	// Tanpa topik jobs: peringatan boleh terlambat setengah menit, dan menghitungnya menyentuh semua tenant.
	c.cachedFor(w, r, 30*time.Second, 0, []string{"tenants", "settings"}, func(ctx context.Context) (any, error) { return c.A.TenantAlerts(ctx) })
}

func (c *Console) tenant(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	c.cached(w, r, 0, tenantTopics, func(ctx context.Context) (any, error) { return c.A.Tenant(ctx, id) })
}

func (c *Console) tenantUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	var in struct {
		Limits        map[string]store.LimitOverride `json:"limits"`
		RunnerGroupID *int64                         `json:"runner_group_id"`
		AllowForkJobs *bool                          `json:"allow_fork_jobs"`
		Suspended     *bool                          `json:"suspended"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	err = c.A.UpdateTenant(ctx, id, store.TenantUpdate{Limits: in.Limits, RunnerGroupID: in.RunnerGroupID,
		AllowForkJobs: in.AllowForkJobs, Suspended: in.Suspended})
	if errors.Is(err, store.ErrInvalidValue) {
		jsonErr(w, http.StatusBadRequest, "nilai kuota di luar batas yang diizinkan")
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("tenant diperbarui lewat konsol", "tenant", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *Console) updates(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"enabled": c.Updates != nil, "current": c.Version}
	if c.Updates != nil {
		out["status"] = c.Updates()
	}
	writeJSON(w, http.StatusOK, out)
}

// --- GitHub App -------------------------------------------------------------------------

// githubGet memberi nilai yang disalin admin ke halaman pembuatan GitHub App.
func (c *Console) githubGet(w http.ResponseWriter, r *http.Request) {
	base, err := c.baseURL(r)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	secret, err := c.GH.WebhookSecretText(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	st := c.GH.Status()
	out := map[string]any{
		"status":         st,
		"homepage_url":   base,
		"webhook_url":    base + "/webhook",
		"callback_url":   base + "/auth/github/callback",
		"webhook_secret": secret,
		// GitHub tidak bisa mengirim webhook ke alamat lokal/http.
		"public_reachable": strings.HasPrefix(base, "https://") && !isLocalURL(base),
	}
	if st.Slug != "" {
		out["install_url"] = c.githubWeb() + "/apps/" + st.Slug + "/installations/new"
	}
	writeJSON(w, http.StatusOK, out)
}

func isLocalURL(u string) bool {
	p, err := url.Parse(u)
	return err != nil || isLocal(p.Host)
}

func (c *Console) githubPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AppID      int64  `json:"app_id"`
		PrivateKey string `json:"private_key"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		jsonErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	slug, err := c.GH.Connect(ctx, in.AppID, in.PrivateKey)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error()) // pesan memuat alasan dari GitHub, bukan private key
		return
	}
	c.Log.Info("github app terhubung lewat konsol", "app_id", in.AppID, "slug", slug)
	writeJSON(w, http.StatusOK, map[string]any{"slug": slug})
}
