package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/update"
)

// Admin adalah operasi yang dipakai konsol web (Store asli, atau fake di test).
type Admin interface {
	Reader
	JobDetail(ctx context.Context, jobID int64) (*store.JobRow, []store.VMEvent, error)
	CreateJoinToken(ctx context.Context, ttl time.Duration) (string, error)
	JoinTokenStatus(ctx context.Context, id string) (store.JoinStatus, error)
	RevokeHost(ctx context.Context, hostID string) error
	UpdateTenant(ctx context.Context, installation int64, u store.TenantUpdate) error
}

//go:embed templates/*.html
var templateFS embed.FS

//go:embed assets
var assetFS embed.FS

var funcs = template.FuncMap{
	"ago": func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return humanDur(time.Since(*t)) + " lalu"
	},
	"since": func(t time.Time) string { return humanDur(time.Since(t)) + " lalu" },
	"dur": func(a *time.Time, b *time.Time) string {
		if a == nil {
			return "-"
		}
		end := time.Now()
		if b != nil {
			end = *b
		}
		return humanDur(end.Sub(*a))
	},
	"pct": func(a, b int) int {
		if b <= 0 {
			return 0
		}
		if a >= b {
			return 100
		}
		return a * 100 / b
	},
	"pctf": func(a float64, b int) int {
		if b <= 0 {
			return 0
		}
		if a >= float64(b) {
			return 100
		}
		return int(a * 100 / float64(b))
	},
	"fmt0":   func(f float64) string { return strconv.FormatFloat(f, 'f', 0, 64) },
	"fmt1":   func(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) },
	"tone":   tone,
	"clock":  func(t *time.Time) string { return clock(t) },
	"clockv": func(t time.Time) string { return clock(&t) },
	"notes":  renderNotes,
}

// renderNotes mengubah catatan rilis (markdown dari GitHub) menjadi HTML
// sederhana: judul, daftar, dan paragraf. Semua teks di-escape dulu; tidak ada
// tautan atau HTML dari sumber yang diteruskan, jadi aman ditampilkan.
func renderNotes(md string) template.HTML {
	if len(md) > 20000 {
		md = md[:20000] + "\n…"
	}
	var b strings.Builder
	inList := false
	closeList := func() {
		if inList {
			b.WriteString("</ul>")
			inList = false
		}
	}
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		t = strings.ReplaceAll(t, "**", "")
		switch {
		case t == "":
			closeList()
		case strings.HasPrefix(t, "#"):
			closeList()
			b.WriteString("<h4>" + template.HTMLEscapeString(strings.TrimSpace(strings.TrimLeft(t, "#"))) + "</h4>")
		case strings.HasPrefix(t, "- "), strings.HasPrefix(t, "* "):
			if !inList {
				b.WriteString("<ul>")
				inList = true
			}
			b.WriteString("<li>" + template.HTMLEscapeString(t[2:]) + "</li>")
		default:
			closeList()
			b.WriteString("<p>" + template.HTMLEscapeString(t) + "</p>")
		}
	}
	closeList()
	return template.HTML(b.String()) // aman: semua isi sudah di-escape di atas
}

// tone memetakan status ke warna pill.
func tone(status string) string {
	switch status {
	case "active", "running", "ready", "completed", "success":
		return "ok"
	case "queued", "booting", "provisioning", "stopping", "draining", "pending":
		return "wait"
	case "failed", "rejected", "unhealthy", "revoked", "orphaned", "failure", "cancelled", "ditangguhkan":
		return "bad"
	}
	return "idle"
}

func clock(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.UTC().Format("02 Jan 15:04:05") + " UTC"
}

func humanDur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d dtk", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d mnt", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d jam %d mnt", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d hari", int(d.Hours()/24))
}

var pages = func() map[string]*template.Template {
	m := map[string]*template.Template{}
	for _, p := range []string{"login", "overview", "jobs", "job", "hosts", "host_new", "host_revoke", "tenants", "updates"} {
		m[p] = template.Must(template.New(p).Funcs(funcs).ParseFS(templateFS, "templates/layout.html", "templates/"+p+".html"))
	}
	return m
}()

const (
	cookieName = "sky_session"
	sessionTTL = 12 * time.Hour
	joinTTL    = time.Hour // masa berlaku join token dari konsol
)

// Console adalah web control plane: login dengan password admin, lalu halaman
// ringkasan, job, host, dan tenant. Server-rendered; JavaScript hanya untuk
// tombol salin. Tanpa aset eksternal (CSP 'self').
type Console struct {
	A        Admin
	Password string // kosong = konsol dimatikan (404)
	Version  string
	Log      *slog.Logger
	// LoginLimit membungkus POST /login (rate limit per IP); nil = tanpa batas.
	LoginLimit func(http.Handler) http.Handler
	// Updates memberi status pemeriksaan rilis terbaru; nil = cek update mati.
	Updates func() update.Status
	// PublicURL: alamat control plane di balik reverse proxy (SKY_PUBLIC_URL),
	// mis. https://runner.contoh.com. Kosong = dari header Host/X-Forwarded-Proto.
	PublicURL string
	now       func() time.Time
}

// Register memasang semua route konsol di mux.
func (c *Console) Register(mux *http.ServeMux) {
	limit := c.LoginLimit
	if limit == nil {
		limit = func(h http.Handler) http.Handler { return h }
	}
	sub, _ := fs.Sub(assetFS, "assets")
	mux.Handle("GET /assets/", c.enabled(http.StripPrefix("/assets/", cacheStatic(http.FileServerFS(sub)))))
	mux.Handle("GET /login", c.enabled(http.HandlerFunc(c.loginPage)))
	mux.Handle("POST /login", c.enabled(limit(c.sameOrigin(http.HandlerFunc(c.login)))))
	mux.Handle("POST /logout", c.enabled(c.sameOrigin(http.HandlerFunc(c.logout))))
	mux.Handle("GET /{$}", c.page(c.overview))
	mux.Handle("GET /jobs", c.page(c.jobs))
	mux.Handle("GET /jobs/{id}", c.page(c.job))
	mux.Handle("GET /hosts", c.page(c.hosts))
	mux.Handle("POST /hosts/new", c.action(c.hostNew))
	mux.Handle("GET /join-status/{id}", c.enabled(http.HandlerFunc(c.joinStatus)))
	mux.Handle("GET /hosts/{id}/revoke", c.page(c.hostRevokeConfirm))
	mux.Handle("POST /hosts/{id}/revoke", c.action(c.hostRevoke))
	mux.Handle("GET /tenants", c.page(c.tenants))
	mux.Handle("GET /updates", c.page(c.updates))
	mux.Handle("POST /tenants/{id}", c.action(c.tenantUpdate))
	mux.Handle("GET /dashboard", http.RedirectHandler("/", http.StatusMovedPermanently)) // alamat lama
}

func (c *Console) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func cacheStatic(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		h.ServeHTTP(w, r)
	})
}

func (c *Console) enabled(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.Password == "" {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// --- sesi ----------------------------------------------------------------------

// Cookie sesi = "<unix-kedaluwarsa>.<hmac>". Kunci HMAC diturunkan dari password,
// jadi mengganti password admin otomatis membatalkan semua sesi.
// ponytail: tidak ada logout server-side per sesi (stateless) -> bila perlu,
// simpan id sesi di Postgres.
func (c *Console) mac(exp string) string {
	k := sha256.Sum256([]byte("sky-runner/session/v1\x00" + c.Password))
	m := hmac.New(sha256.New, k[:])
	m.Write([]byte(exp))
	return hex.EncodeToString(m.Sum(nil))
}

func (c *Console) newSession() string {
	exp := strconv.FormatInt(c.clock().Add(sessionTTL).Unix(), 10)
	return exp + "." + c.mac(exp)
}

func (c *Console) validSession(r *http.Request) bool {
	ck, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	exp, sig, ok := strings.Cut(ck.Value, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(c.mac(exp))) {
		return false
	}
	n, err := strconv.ParseInt(exp, 10, 64)
	return err == nil && c.clock().Unix() < n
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

// baseURL: alamat control plane untuk perintah pemasangan agent.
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

func isLocal(host string) bool {
	h := host
	if i := strings.LastIndex(h, ":"); i > 0 && !strings.HasSuffix(h, "]") {
		h = h[:i]
	}
	return h == "localhost" || h == "127.0.0.1" || h == "[::1]"
}

// sameOrigin menolak POST lintas situs (CSRF), di samping cookie SameSite=Strict.
func (c *Console) sameOrigin(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || (u.Host != r.Host && u.Host != c.publicHost()) {
				http.Error(w, "origin ditolak", http.StatusForbidden)
				return
			}
		} else if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
			http.Error(w, "origin ditolak", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// publicHost: host dari PublicURL. Reverse proxy yang mengganti header Host
// (mis. nginx tanpa proxy_set_header Host) tetap lolos cek Origin.
func (c *Console) publicHost() string {
	if u, err := url.Parse(c.PublicURL); err == nil && u.Host != "" {
		return u.Host
	}
	return "\x00" // tidak pernah sama dengan host Origin
}

func (c *Console) loginPage(w http.ResponseWriter, r *http.Request) {
	if c.validSession(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	c.render(w, "login", view{Title: "Masuk", Next: r.URL.Query().Get("next")})
}

func (c *Console) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	pass := r.PostFormValue("password")
	if subtle.ConstantTimeCompare([]byte(pass), []byte(c.Password)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		c.render(w, "login", view{Title: "Masuk", Error: "Password salah.", Next: r.PostFormValue("next")})
		return
	}
	c.setCookie(w, r, c.newSession(), int(sessionTTL.Seconds()))
	next := r.PostFormValue("next")
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") {
		next = "/" // hanya path lokal: cegah open redirect
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (c *Console) logout(w http.ResponseWriter, r *http.Request) {
	c.setCookie(w, r, "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// --- kerangka halaman ------------------------------------------------------------

type view struct {
	Title   string
	Nav     string
	Version string
	Error   string
	Notice  string
	Next    string
	Refresh int
	Data    any
	Update  update.Status
	// UpdateOn: pemeriksaan update aktif (halaman /updates menampilkan status).
	UpdateOn bool
}

type pageFunc func(ctx context.Context, r *http.Request) (string, view, error)

var errNotFound = errors.New("tidak ditemukan")

func (c *Console) page(f pageFunc) http.Handler {
	return c.enabled(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.validSession(r) {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		name, v, err := f(ctx, r)
		if err != nil {
			c.fail(w, err)
			return
		}
		v.Notice = noticeText(r.URL.Query().Get("ok"))
		c.render(w, name, v)
	}))
}

func (c *Console) action(f http.HandlerFunc) http.Handler {
	return c.enabled(c.sameOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.validSession(r) {
			http.Error(w, "sesi berakhir, silakan masuk lagi", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		f(w, r)
	})))
}

func (c *Console) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotFound), errors.Is(err, store.ErrNotFound):
		http.Error(w, "tidak ditemukan", http.StatusNotFound)
	default:
		c.Log.Error("konsol", "err", err)
		http.Error(w, "database error", http.StatusServiceUnavailable)
	}
}

// noticeText: pesan sukses setelah redirect (kode tetap, bukan teks dari URL).
func noticeText(code string) string {
	return map[string]string{
		"revoked": "Host dicabut. Hentikan service sky-agent di mesin itu.",
		"tenant":  "Kuota tenant disimpan.",
	}[code]
}

func (c *Console) render(w http.ResponseWriter, name string, v view) {
	v.Version = c.Version
	if c.Updates != nil {
		v.Update, v.UpdateOn = c.Updates(), true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	if err := pages[name].ExecuteTemplate(w, "layout", v); err != nil {
		c.Log.Error("template", "page", name, "err", err)
	}
}

// --- halaman ------------------------------------------------------------------------

func (c *Console) overview(ctx context.Context, r *http.Request) (string, view, error) {
	var d struct {
		O       *store.Overview
		Hosts   []store.HostRow
		Tenants []store.TenantRow
		Jobs    []store.JobRow
	}
	var err error
	if d.O, err = c.A.Overview(ctx); err != nil {
		return "", view{}, err
	}
	if d.Hosts, err = c.A.Hosts(ctx); err != nil {
		return "", view{}, err
	}
	if d.Tenants, err = c.A.Tenants(ctx); err != nil {
		return "", view{}, err
	}
	if d.Jobs, err = c.A.RecentJobs(ctx, 8, 0); err != nil {
		return "", view{}, err
	}
	return "overview", view{Title: "Ringkasan", Nav: "overview", Refresh: 15, Data: d}, nil
}

func (c *Console) jobs(ctx context.Context, r *http.Request) (string, view, error) {
	tenant, _ := strconv.ParseInt(r.URL.Query().Get("tenant"), 10, 64)
	jobs, err := c.A.RecentJobs(ctx, 100, tenant)
	if err != nil {
		return "", view{}, err
	}
	tenants, err := c.A.Tenants(ctx)
	if err != nil {
		return "", view{}, err
	}
	d := struct {
		Jobs    []store.JobRow
		Tenants []store.TenantRow
		Tenant  int64
	}{jobs, tenants, tenant}
	return "jobs", view{Title: "Job", Nav: "jobs", Refresh: 15, Data: d}, nil
}

func (c *Console) job(ctx context.Context, r *http.Request) (string, view, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return "", view{}, errNotFound
	}
	j, vms, err := c.A.JobDetail(ctx, id)
	if err != nil {
		return "", view{}, err
	}
	d := struct {
		Job *store.JobRow
		VMs []store.VMEvent
	}{j, vms}
	return "job", view{Title: fmt.Sprintf("Job %d", id), Nav: "jobs", Data: d}, nil
}

func (c *Console) hosts(ctx context.Context, r *http.Request) (string, view, error) {
	hosts, err := c.A.Hosts(ctx)
	if err != nil {
		return "", view{}, err
	}
	return "hosts", view{Title: "Host", Nav: "hosts", Refresh: 30, Data: hosts}, nil
}

// hostNew membuat join token dan langsung menampilkannya (sekali; tidak disimpan
// dalam bentuk asli). Dari modal (fetch, Accept: application/json) jawabannya JSON
// berisi perintah pemasangan dan id untuk menanyakan status; tanpa JavaScript
// jawabannya halaman host_new. Keduanya tidak di-cache.
func (c *Console) hostNew(w http.ResponseWriter, r *http.Request) {
	base, err := c.baseURL(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	tok, err := c.A.CreateJoinToken(ctx, joinTTL)
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("join token dibuat lewat konsol") // tanpa token
	d := struct {
		ID        string `json:"id"`
		Command   string `json:"command"`
		ExpiresIn int    `json:"expires_in"`
	}{store.JoinTokenID(tok), installCommand(base, tok), int(joinTTL.Seconds())}
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		writeJSON(w, http.StatusOK, d)
		return
	}
	c.render(w, "host_new", view{Title: "Tambah host", Nav: "hosts", Data: d})
}

// joinStatus: dipanggil modal tiap beberapa detik sampai agent online.
func (c *Console) joinStatus(w http.ResponseWriter, r *http.Request) {
	if !c.validSession(r) {
		http.Error(w, "sesi berakhir, silakan masuk lagi", http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	st, err := c.A.JoinTokenStatus(ctx, r.PathValue("id"))
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (c *Console) hostRevokeConfirm(ctx context.Context, r *http.Request) (string, view, error) {
	id := r.PathValue("id")
	hosts, err := c.A.Hosts(ctx)
	if err != nil {
		return "", view{}, err
	}
	for _, h := range hosts {
		if h.ID == id {
			return "host_revoke", view{Title: "Cabut host", Nav: "hosts", Data: h}, nil
		}
	}
	return "", view{}, errNotFound
}

func (c *Console) hostRevoke(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if r.PostFormValue("confirm") != id {
		http.Error(w, "ketik id host untuk konfirmasi", http.StatusBadRequest)
		return
	}
	if err := c.A.RevokeHost(r.Context(), id); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("host dicabut lewat konsol", "host", id)
	http.Redirect(w, r, "/hosts?ok=revoked", http.StatusSeeOther)
}

func (c *Console) tenants(ctx context.Context, r *http.Request) (string, view, error) {
	ts, err := c.A.Tenants(ctx)
	if err != nil {
		return "", view{}, err
	}
	return "tenants", view{Title: "Tenant", Nav: "tenants", Data: ts}, nil
}

func (c *Console) tenantUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var u store.TenantUpdate
	num := func(key string) (*int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue(key)))
		if err != nil {
			return nil, fmt.Errorf("%s harus angka", key)
		}
		return &n, nil
	}
	var errs []error
	var e1, e2, e3, e4 error
	u.MaxParallel, e1 = num("max_parallel")
	u.MaxJobs, e2 = num("max_jobs_per_day")
	u.MaxMinutes, e3 = num("max_minutes_per_day")
	u.MaxTimeout, e4 = num("max_job_timeout")
	errs = append(errs, e1, e2, e3, e4)
	if g := strings.TrimSpace(r.PostFormValue("runner_group_id")); g != "" {
		n, err := strconv.ParseInt(g, 10, 64)
		errs = append(errs, err)
		u.RunnerGroupID = &n
	}
	fork := r.PostFormValue("allow_fork_jobs") == "on"
	susp := r.PostFormValue("suspended") == "on"
	u.AllowForkJobs, u.Suspended = &fork, &susp
	if err := errors.Join(errs...); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := c.A.UpdateTenant(r.Context(), id, u); err != nil {
		if errors.Is(err, store.ErrInvalidValue) {
			http.Error(w, "nilai kuota di luar batas yang diizinkan", http.StatusBadRequest)
			return
		}
		c.fail(w, err)
		return
	}
	c.Log.Info("tenant diperbarui lewat konsol", "tenant", id)
	http.Redirect(w, r, "/tenants?ok=tenant#t"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (c *Console) updates(ctx context.Context, r *http.Request) (string, view, error) {
	return "updates", view{Title: "Pembaruan", Nav: "updates"}, nil
}
