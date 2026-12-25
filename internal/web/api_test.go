package web

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/cache"
	"github.com/UnknowUser0/sky-runner/internal/db"
	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/ghconf"
	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/secretbox"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

type fakeGH struct {
	secret    string
	connected bool
	repos     []github.Repo
	public    map[string]bool   // repo yang saat ini publik di GitHub
	access    map[string]string // repo -> login yang punya akses
}

func (f *fakeGH) Status() ghconf.Status {
	return ghconf.Status{Configured: f.connected, OAuthConfigured: true}
}
func (f *fakeGH) WebhookSecretText(context.Context) (string, error) {
	return f.secret, nil
}
func (f *fakeGH) Connect(_ context.Context, id int64, pem string) (string, error) {
	if id != 42 || !strings.HasPrefix(pem, "-----BEGIN") {
		return "", io.ErrUnexpectedEOF
	}
	f.connected = true
	return "skyx", nil
}

func (f *fakeGH) ConnectOAuth(context.Context, string, string) error { return nil }
func (f *fakeGH) OAuthCreds() (string, string, bool) {
	return "cid-12345678", "secret-1234567890", true
}
func (f *fakeGH) RepoPrivate(_ context.Context, _ int64, repo string) (bool, error) {
	return !f.public[repo], nil
}
func (f *fakeGH) CanReadRepo(_ context.Context, _ int64, repo, login string, _ int64) (bool, error) {
	return f.access[repo] == login, nil
}
func (f *fakeGH) JobLog(_ context.Context, _ int64, repo string, _ int64) (*github.JobLog, error) {
	return &github.JobLog{Steps: []github.JobStep{}, Log: "log " + repo, Ready: true}, nil
}
func (f *fakeGH) Repos(context.Context, int64) ([]github.Repo, error) { return f.repos, nil }

func newConsole(t *testing.T) (*httptest.Server, *fakeGH, *store.Store) {
	url := os.Getenv("SKY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SKY_TEST_DATABASE_URL tidak diset")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := db.Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	gh := &fakeGH{secret: "whsec-abc"}
	st := store.New(pool)
	// GitHub palsu untuk alur login: user "octo" (id 5) dengan satu instalasi.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_, _ = io.WriteString(w, `{"access_token":"tok"}`)
		case "/user":
			_, _ = io.WriteString(w, `{"id":5,"login":"octo","avatar_url":"x"}`)
		case "/user/installations":
			_, _ = io.WriteString(w, `{"installations":[{"id":900,"account":{"login":"octo","type":"User"}},{"id":910,"account":{"login":"acme","type":"Organization"}},{"id":920,"account":{"login":"zulu","type":"User"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fake.Close)
	ca, err := cache.New(os.Getenv("SKY_TEST_REDIS_URL"), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ca.Close() })
	c := &Console{Relay: &fakeVM{}, recheck: 50 * time.Millisecond, A: st, GH: gh, Version: "test", AgentVersion: "v9", Cache: ca, Log: log,
		OAuth: &github.OAuth{WebURL: fake.URL, APIURL: fake.URL, APIVersion: "test"},
		dist:  fstest.MapFS{"index.html": {Data: []byte("<html>ui</html>")}, "assets/app.js": {Data: []byte("x")}}}
	box, err := secretbox.New("kunci-uji-yang-cukup-panjang")
	if err != nil {
		t.Fatal(err)
	}
	c.Forges = &forge.Manager{Store: st, Box: box, Log: log}
	mux := http.NewServeMux()
	c.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, gh, st
}

type client struct {
	t   *testing.T
	srv *httptest.Server
	jar []*http.Cookie
}

func (c *client) do(method, path string, body any, hdr ...string) (int, map[string]any, []*http.Cookie) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.srv.URL+path, rd)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	for _, ck := range c.jar {
		req.AddCookie(ck)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out, resp.Cookies()
}

func TestSetupLoginFlow(t *testing.T) {
	srv, gh, _ := newConsole(t)
	c := &client{t: t, srv: srv}

	if code, out, _ := c.do("GET", "/api/v1/state", nil); code != 200 || out["needs_setup"] != true || out["authenticated"] != false {
		t.Fatalf("state awal: %d %v", code, out)
	}
	if code, _, _ := c.do("GET", "/api/v1/overview", nil); code != 401 {
		t.Fatalf("overview tanpa login = %d, mau 401", code)
	}
	for _, bad := range []creds{{"ab", "Password-Panjang1"}, {"admin@contoh.com", "pendek"}, {"bad name@x.co", "Password-Panjang1"}, {"admin@contoh.com", "password-panjang1!"}, {"admin@contoh.com", "Password-Panjang!"}} {
		if code, _, _ := c.do("POST", "/api/v1/setup", bad); code != 400 {
			t.Fatalf("setup %+v = %d, mau 400", bad, code)
		}
	}
	// Origin lintas situs ditolak, termasuk untuk setup.
	if code, _, _ := c.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"}, "Origin", "https://evil.example"); code != 403 {
		t.Fatalf("setup lintas origin = %d, mau 403", code)
	}

	code, _, cookies := c.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	if code != 200 || len(cookies) == 0 {
		t.Fatalf("setup = %d", code)
	}
	c.jar = cookies
	if code, out, _ := c.do("GET", "/api/v1/state", nil); out["needs_setup"] != false || out["authenticated"] != true {
		t.Fatalf("state setelah setup: %d %v", code, out)
	}
	if code, _, _ := c.do("GET", "/api/v1/overview", nil); code != 200 {
		t.Fatalf("overview = %d", code)
	}
	// Setup tidak bisa diulang, bahkan oleh pengunjung baru.
	anon := &client{t: t, srv: srv}
	if code, _, _ := anon.do("POST", "/api/v1/setup", creds{"hacker@contoh.com", "Password-Panjang1!"}); code != 409 {
		t.Fatalf("setup kedua = %d, mau 409", code)
	}

	// Login: salah ditolak, benar masuk.
	if code, _, _ := anon.do("POST", "/api/v1/login", creds{"admin@contoh.com", "salah-salah-salah"}); code != 401 {
		t.Fatalf("login salah = %d", code)
	}
	if code, _, _ := anon.do("POST", "/api/v1/login", creds{"nobody@contoh.com", "Password-Panjang1!"}); code != 401 {
		t.Fatalf("login user tak ada = %d", code)
	}
	code, _, ck2 := anon.do("POST", "/api/v1/login", creds{"admin@contoh.com", "Password-Panjang1!"})
	if code != 200 {
		t.Fatalf("login benar = %d", code)
	}
	anon.jar = ck2

	// Aksi menulis dari origin asing ditolak walau sesi sah.
	if code, _, _ := anon.do("POST", "/api/v1/hosts", nil, "Origin", "https://evil.example"); code != 403 {
		t.Fatalf("POST lintas origin = %d, mau 403", code)
	}
	if code, out, _ := anon.do("POST", "/api/v1/hosts", nil, "Origin", srv.URL); code != 200 || !strings.Contains(out["command"].(string), "/install/agent.sh") {
		t.Fatalf("host baru = %d %v", code, out)
	}

	// Logout mencabut sesi di server (cookie lama tak berlaku lagi).
	if code, _, _ := anon.do("POST", "/api/v1/logout", nil); code != 200 {
		t.Fatalf("logout = %d", code)
	}
	if code, _, _ := anon.do("GET", "/api/v1/overview", nil); code != 401 {
		t.Fatalf("sesi setelah logout = %d, mau 401", code)
	}

	// Pengaturan GitHub: nilai salin tersedia, kunci salah ditolak, kunci benar tersimpan.
	code, out, _ := c.do("GET", "/api/v1/github", nil)
	if code != 200 || out["webhook_secret"] != "whsec-abc" || !strings.HasSuffix(out["webhook_url"].(string), "/webhook") {
		t.Fatalf("github get = %d %v", code, out)
	}
	if code, _, _ := c.do("PUT", "/api/v1/github", map[string]any{"app_id": 1, "private_key": "x"}); code != 400 {
		t.Fatalf("kunci salah = %d, mau 400", code)
	}
	if code, out, _ := c.do("PUT", "/api/v1/github", map[string]any{"app_id": 42, "private_key": "-----BEGIN RSA PRIVATE KEY-----\nx"}); code != 200 || out["slug"] != "skyx" || !gh.connected {
		t.Fatalf("kunci benar = %d %v", code, out)
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("rahasia-panjang")
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword("rahasia-panjang", h) || checkPassword("rahasia-pendek", h) || checkPassword("x", "bukan-hash") {
		t.Fatal("hash/verify salah")
	}
}

// Rute SPA dijawab index.html; aset yang tidak ada tetap 404; API yang tidak ada 404 JSON.
func TestSPAFallback(t *testing.T) {
	c := &Console{dist: fstest.MapFS{"index.html": {Data: []byte("<html>ui</html>")}, "assets/app.js": {Data: []byte("x")}}}
	mux := http.NewServeMux()
	c.Register(mux)
	for path, want := range map[string]int{"/": 200, "/dashboard": 200, "/assets/app.js": 200, "/assets/hilang.js": 404} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s = %d, mau %d", path, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/nope", nil))
	if rec.Code != 404 || !strings.Contains(rec.Header().Get("Content-Type"), "json") {
		t.Errorf("api 404 = %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// Alamat gambar Open Graph di halaman harus lengkap, dan isi header Host tidak boleh lolos ke HTML.
func TestSPAOpenGraph(t *testing.T) {
	c := &Console{dist: fstest.MapFS{"index.html": {Data: []byte(`<meta property="og:image" content="/og.png">`)}}}
	mux := http.NewServeMux()
	c.Register(mux)
	for _, tc := range []struct{ public, host, want string }{
		{"https://runner.contoh.com/", "x", `content="https://runner.contoh.com/og.png"`},
		{"", "runner.contoh.com", `content="https://runner.contoh.com/og.png"`},
		{"", `x"><script>`, `content="/og.png"`},
	} {
		c.PublicURL = tc.public
		req := httptest.NewRequest("GET", "/dashboard", nil)
		req.Host = tc.host
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if body := rec.Body.String(); rec.Code != 200 || !strings.Contains(body, tc.want) {
			t.Errorf("host %q = %d %s, mau %s", tc.host, rec.Code, body, tc.want)
		}
	}
}

// Reset password lewat CLI mencabut semua sesi lama dan password lama berhenti berlaku.
func TestPasswordReset(t *testing.T) {
	srv, _, st := newConsole(t)
	c := &client{t: t, srv: srv}
	_, _, ck := c.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Lama-1!"})
	c.jar = ck
	h, _ := HashPassword("Password-Baru-22!")
	if err := st.SetUserPassword(context.Background(), "admin@contoh.com", h); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := c.do("GET", "/api/v1/overview", nil); code != 401 {
		t.Fatalf("sesi lama setelah reset = %d, mau 401", code)
	}
	if code, _, _ := c.do("POST", "/api/v1/login", creds{"admin@contoh.com", "Password-Lama-1!"}); code != 401 {
		t.Fatalf("password lama = %d, mau 401", code)
	}
	if code, _, _ := c.do("POST", "/api/v1/login", creds{"admin@contoh.com", "Password-Baru-22!"}); code != 200 {
		t.Fatalf("password baru = %d, mau 200", code)
	}
	if err := st.SetUserPassword(context.Background(), "nobody", h); err == nil {
		t.Fatal("user tak ada harus error")
	}
}
