package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/update"
)

type fakeReader struct{}

func (fakeReader) Overview(context.Context) (*store.Overview, error) {
	return &store.Overview{
		HostsByStatus: map[string]int{"active": 1}, VMsByStatus: map[string]int{"running": 2},
		JobsByStatus24h: map[string]int{"completed": 5}, PendingRequests: 3, OldestPendingSec: 42,
		AvgBootSec1h: 1.5, CapacityVCPU: 30, UsedVCPU: 8,
	}, nil
}
func (fakeReader) RecentJobs(context.Context, int, int64) ([]store.JobRow, error) {
	start := time.Now().Add(-time.Minute)
	end := time.Now()
	return []store.JobRow{{ID: 1, Repo: `acme/<script>alert(1)</script>`, Label: "sky-runner-small", Status: "completed", StartedAt: &start, CompletedAt: &end}}, nil
}
func (fakeReader) Hosts(context.Context) ([]store.HostRow, error) {
	return []store.HostRow{{ID: "h-1", Name: "host-1", Status: "active", VCPU: 30}}, nil
}
func (fakeReader) Tenants(context.Context) ([]store.TenantRow, error) {
	return []store.TenantRow{{InstallationID: 77, Login: "acme", Type: "Organization", ActiveVMs: 2, MinutesToday: 12.5}}, nil
}

func TestMetrics(t *testing.T) {
	w := httptest.NewRecorder()
	(&Metrics{R: fakeReader{}, Version: "v1", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body := w.Body.String()
	for _, want := range []string{
		`sky_runner_build_info{version="v1"} 1`,
		`sky_runner_vms{status="running"} 2`,
		`sky_runner_vms{status="failed"} 0`, // status tanpa data tetap muncul
		`sky_runner_queue_pending 3`,
		`sky_runner_tenant_minutes_today{tenant="acme"} 12.5`,
		"# TYPE sky_runner_hosts gauge",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics tidak memuat %q", want)
		}
	}
}

// fakeAdmin menambah operasi tulis ke fakeReader dan mencatat panggilannya.
type fakeAdmin struct {
	fakeReader
	revoked string
	update  *store.TenantUpdate
}

func (f *fakeAdmin) JobDetail(_ context.Context, id int64) (*store.JobRow, []store.VMEvent, error) {
	if id != 1 {
		return nil, nil, store.ErrNotFound
	}
	return &store.JobRow{ID: 1, Repo: "acme/app", Label: "sky-runner-small", Status: "running", QueuedAt: time.Now()},
		[]store.VMEvent{{ID: "sr-abc", Host: "host-1", Status: "running", CreatedAt: time.Now()}}, nil
}
func (f *fakeAdmin) CreateJoinToken(context.Context, time.Duration) (string, error) {
	return "srj_tokenuji", nil
}
func (f *fakeAdmin) JoinTokenStatus(_ context.Context, id string) (store.JoinStatus, error) {
	if id != store.JoinTokenID("srj_tokenuji") {
		return store.JoinStatus{}, store.ErrNotFound
	}
	return store.JoinStatus{State: "online", HostID: "h-9", HostName: "kvm-1"}, nil
}
func (f *fakeAdmin) RevokeHost(_ context.Context, id string) error { f.revoked = id; return nil }
func (f *fakeAdmin) UpdateTenant(_ context.Context, _ int64, u store.TenantUpdate) error {
	f.update = &u
	return nil
}

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func (c *client) do(method, path string, form url.Values, hdr map[string]string) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, "http://sky.example"+path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		if ck.Name == cookieName {
			c.cookie = ck
		}
	}
	return w
}

func newConsole(t *testing.T, pass string) (*client, *fakeAdmin) {
	a := &fakeAdmin{}
	mux := http.NewServeMux()
	(&Console{A: a, Password: pass, Version: "v-test", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Register(mux)
	return &client{t: t, h: mux}, a
}

func TestConsoleLoginAndPages(t *testing.T) {
	c, _ := newConsole(t, "rahasia")
	if w := c.do("GET", "/", nil, nil); w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), "/login?next=") {
		t.Fatalf("tanpa sesi harus ke login: %d %s", w.Code, w.Header().Get("Location"))
	}
	if w := c.do("POST", "/login", url.Values{"password": {"salah"}}, nil); w.Code != 401 || c.cookie != nil {
		t.Fatalf("password salah: %d", w.Code)
	}
	w := c.do("POST", "/login", url.Values{"password": {"rahasia"}, "next": {"//evil.example/x"}}, nil)
	if w.Code != 303 || w.Header().Get("Location") != "/" || c.cookie == nil || !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("login: %d loc=%q cookie=%+v", w.Code, w.Header().Get("Location"), c.cookie)
	}
	for path, want := range map[string]string{
		"/":        "host-1",
		"/jobs":    "sky-runner-small",
		"/jobs/1":  "sr-abc",
		"/hosts":   "Tambah host",
		"/tenants": "Ubah kuota",
	} {
		w := c.do("GET", path, nil, nil)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d, tidak memuat %q", path, w.Code, want)
		}
		if strings.Contains(body, "<script>alert") {
			t.Errorf("%s: nama repo tidak di-escape", path)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") {
			t.Errorf("%s: CSP hilang", path)
		}
	}
	if w := c.do("GET", "/jobs/999", nil, nil); w.Code != 404 {
		t.Errorf("job tidak ada: %d", w.Code)
	}
	if w := c.do("GET", "/assets/app.css", nil, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "--accent") {
		t.Errorf("aset: %d", w.Code)
	}
	if w := c.do("GET", "/dashboard", nil, nil); w.Code != 301 {
		t.Errorf("alamat lama: %d", w.Code)
	}
}

func TestConsoleActionsAndCSRF(t *testing.T) {
	c, a := newConsole(t, "rahasia")
	c.do("POST", "/login", url.Values{"password": {"rahasia"}}, nil)
	same := map[string]string{"Origin": "http://sky.example"}

	if w := c.do("POST", "/hosts/new", nil, map[string]string{"Origin": "https://evil.example"}); w.Code != 403 {
		t.Fatalf("origin lain harus ditolak: %d", w.Code)
	}
	if w := c.do("POST", "/hosts/new", nil, map[string]string{"Sec-Fetch-Site": "cross-site"}); w.Code != 403 {
		t.Fatalf("cross-site harus ditolak: %d", w.Code)
	}
	w := c.do("POST", "/hosts/new", nil, same)
	want := "curl -fsSL https://sky.example/install/agent.sh | sudo bash -s -- --controller https://sky.example --join srj_tokenuji"
	if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
		t.Fatalf("tambah host: %d %s", w.Code, w.Body.String())
	}
	// Modal: jawaban JSON, lalu status join token.
	w = c.do("POST", "/hosts/new", nil, map[string]string{"Origin": "http://sky.example", "Accept": "application/json"})
	var j struct {
		ID, Command string
		ExpiresIn   int `json:"expires_in"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil || j.Command != want || j.ID != store.JoinTokenID("srj_tokenuji") || j.ExpiresIn != 3600 {
		t.Fatalf("tambah host JSON: %d %s", w.Code, w.Body.String())
	}
	if w := c.do("GET", "/join-status/"+j.ID, nil, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"online"`) {
		t.Fatalf("status join: %d %s", w.Code, w.Body.String())
	}
	if w := c.do("GET", "/join-status/"+strings.Repeat("0", 64), nil, nil); w.Code != 404 {
		t.Fatalf("status join tidak ada: %d", w.Code)
	}

	if w := c.do("POST", "/hosts/h-1/revoke", url.Values{"confirm": {"salah"}}, same); w.Code != 400 || a.revoked != "" {
		t.Fatalf("revoke tanpa konfirmasi: %d", w.Code)
	}
	if w := c.do("POST", "/hosts/h-1/revoke", url.Values{"confirm": {"h-1"}}, same); w.Code != 303 || a.revoked != "h-1" {
		t.Fatalf("revoke: %d %q", w.Code, a.revoked)
	}

	form := url.Values{"max_parallel": {"6"}, "max_jobs_per_day": {"100"}, "max_minutes_per_day": {"900"}, "max_job_timeout": {"120"}, "allow_fork_jobs": {"on"}}
	if w := c.do("POST", "/tenants/77", form, same); w.Code != 303 || a.update == nil || *a.update.MaxParallel != 6 || !*a.update.AllowForkJobs || *a.update.Suspended {
		t.Fatalf("update tenant: %d %+v", w.Code, a.update)
	}
	form.Set("max_parallel", "abc")
	if w := c.do("POST", "/tenants/77", form, same); w.Code != 400 {
		t.Fatalf("angka tidak valid: %d", w.Code)
	}

	c.do("POST", "/logout", nil, same)
	if w := c.do("POST", "/hosts/new", nil, same); w.Code != 401 {
		t.Fatalf("setelah logout: %d", w.Code)
	}
	if w := c.do("GET", "/join-status/"+j.ID, nil, nil); w.Code != 401 {
		t.Fatalf("status join setelah logout: %d", w.Code)
	}
}

// Di balik reverse proxy yang mengganti Host (mis. nginx ke 127.0.0.1:8080),
// SKY_PUBLIC_URL menentukan alamat di perintah dan Origin yang diterima.
func TestConsolePublicURL(t *testing.T) {
	a := &fakeAdmin{}
	mux := http.NewServeMux()
	(&Console{A: a, Password: "p", Log: slog.New(slog.NewTextHandler(io.Discard, nil)), PublicURL: "https://runner.contoh.com"}).Register(mux)
	c := &client{t: t, h: mux}
	pub := map[string]string{"Origin": "https://runner.contoh.com"}
	if w := c.do("POST", "/login", url.Values{"password": {"p"}}, pub); w.Code != 303 || !c.cookie.Secure {
		t.Fatalf("login lewat proxy: %d secure=%v", w.Code, c.cookie != nil && c.cookie.Secure)
	}
	w := c.do("POST", "/hosts/new", nil, pub)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "--controller https://runner.contoh.com --join") {
		t.Fatalf("perintah harus memakai SKY_PUBLIC_URL: %d %s", w.Code, w.Body.String())
	}
	if w := c.do("POST", "/hosts/new", nil, map[string]string{"Origin": "https://lain.contoh.com"}); w.Code != 403 {
		t.Fatalf("origin lain: %d", w.Code)
	}
}

func TestInstallCommand(t *testing.T) {
	if got := installCommand("http://127.0.0.1:8080", "srj_x"); !strings.HasSuffix(got, "--join srj_x --allow-http") {
		t.Fatal(got)
	}
	c := &Console{}
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "evil.example;rm -rf /"
	if _, err := c.baseURL(r); err == nil {
		t.Fatal("Host berisi karakter shell harus ditolak")
	}
}

func TestConsoleSessionAndDisabled(t *testing.T) {
	cs := &Console{Password: "satu"}
	now := time.Now()
	cs.now = func() time.Time { return now }
	tok := cs.newSession()
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
	if !cs.validSession(r) {
		t.Fatal("sesi baru harus valid")
	}
	cs.now = func() time.Time { return now.Add(sessionTTL + time.Second) }
	if cs.validSession(r) {
		t.Fatal("sesi kedaluwarsa harus ditolak")
	}
	cs.now, cs.Password = nil, "dua"
	if cs.validSession(r) {
		t.Fatal("ganti password harus membatalkan sesi lama")
	}

	c, _ := newConsole(t, "")
	for _, p := range []string{"/", "/login", "/assets/app.css"} {
		if w := c.do("GET", p, nil, nil); w.Code != 404 {
			t.Errorf("konsol mati, %s = %d", p, w.Code)
		}
	}
}

func TestConsoleUpdateWidget(t *testing.T) {
	a := &fakeAdmin{}
	mux := http.NewServeMux()
	st := update.Status{Current: "v0.2.0", Available: true, CheckedAt: time.Now(), Latest: &update.Release{
		Version: "v0.3.0", Name: "sky-runner v0.3.0", URL: "https://github.com/o/r/releases/tag/v0.3.0",
		Notes: "## Yang baru\n- konsol <script>alert(1)</script>\n- **agent** lebih cepat\nTerima kasih",
	}}
	(&Console{A: a, Password: "p", Version: "v0.2.0", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Updates: func() update.Status { return st }}).Register(mux)
	c := &client{t: t, h: mux}
	c.do("POST", "/login", url.Values{"password": {"p"}}, nil)

	body := c.do("GET", "/", nil, nil).Body.String()
	for _, want := range []string{"Update tersedia · v0.3.0", `<dialog id="update-dialog"`, "<h4>Yang baru</h4>", "<li>agent lebih cepat</li>", "git checkout v0.3.0"} {
		if !strings.Contains(body, want) {
			t.Errorf("ringkasan tidak memuat %q", want)
		}
	}
	if strings.Contains(body, "<script>alert") {
		t.Fatal("catatan rilis tidak di-escape")
	}
	if b := c.do("GET", "/updates", nil, nil).Body.String(); !strings.Contains(b, "Versi v0.3.0 tersedia") {
		t.Error("halaman /updates tidak menampilkan versi baru")
	}

	st.Available = false
	if b := c.do("GET", "/", nil, nil).Body.String(); strings.Contains(b, "Update tersedia") || strings.Contains(b, "update-dialog") {
		t.Error("widget muncul padahal tidak ada pembaruan")
	}

	off, _ := newConsole(t, "p")
	off.do("POST", "/login", url.Values{"password": {"p"}}, nil)
	if b := off.do("GET", "/updates", nil, nil).Body.String(); !strings.Contains(b, "dimatikan") {
		t.Error("tanpa checker, /updates harus bilang dimatikan")
	}
}

func TestMetricsUpdateGauge(t *testing.T) {
	w := httptest.NewRecorder()
	m := &Metrics{R: fakeReader{}, Version: "v1", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Update: func() update.Status { return update.Status{Available: true} }}
	m.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if !strings.Contains(w.Body.String(), "sky_runner_update_available 1") {
		t.Fatal("gauge pembaruan hilang")
	}
}
