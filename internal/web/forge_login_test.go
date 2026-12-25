package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakePlatform meniru GitLab dan Gitea sekaligus. Code OAuth adalah nomor akun yang masuk.
type fakePlatform struct {
	*httptest.Server
	mu    sync.Mutex
	hooks map[string]string // alamat hook -> URL webhook
}

func newPlatform(t *testing.T) *fakePlatform {
	f := &fakePlatform{hooks: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		p := r.URL.Path
		acct := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), "token "), "akses-")
		switch {
		case strings.HasSuffix(p, "/oauth/token") || strings.HasSuffix(p, "/access_token"):
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			switch {
			case in["client_secret"] != "rahasia-app":
				w.WriteHeader(401)
				_, _ = io.WriteString(w, `{"error":"invalid_client","error_description":"Client authentication failed"}`)
			case in["code"] == "cek-sky-runner":
				w.WriteHeader(400)
				_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"The provided authorization grant is invalid"}`)
			default:
				_, _ = io.WriteString(w, `{"access_token":"akses-`+in["code"]+`","refresh_token":"segar","expires_in":7200}`)
			}
		case p == "/api/v4/user" || p == "/api/v1/user":
			_, _ = io.WriteString(w, `{"id":`+acct+`,"username":"akun`+acct+`","login":"akun`+acct+`"}`)
		case p == "/api/v4/projects":
			_, _ = io.WriteString(w, `[{"id":71,"path_with_namespace":"tim/sub/app","visibility":"private"},{"id":72,"path_with_namespace":"tim/web","visibility":"public"},{"id":73,"path_with_namespace":"tim/tanpa-ci","builds_access_level":"disabled"}]`)
		case p == "/api/v4/projects/71":
			_, _ = io.WriteString(w, `{"id":71,"path_with_namespace":"tim/sub/app","visibility":"private"}`)
		case p == "/api/v1/user/repos" && r.URL.Query().Get("page") == "1":
			_, _ = io.WriteString(w, `[{"id":71,"full_name":"akun9/alat","permissions":{"admin":true}},{"id":80,"full_name":"orang/baca-saja","permissions":{"admin":false}}]`)
		case p == "/api/v1/user/repos":
			_, _ = io.WriteString(w, `[]`)
		case p == "/api/v1/repositories/71":
			_, _ = io.WriteString(w, `{"id":71,"full_name":"akun9/alat"}`)
		case r.Method == "POST" && strings.HasSuffix(p, "/hooks"):
			var in struct {
				URL    string            `json:"url"`
				Config map[string]string `json:"config"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.hooks[p+"/5"] = in.URL + in.Config["url"]
			_, _ = io.WriteString(w, `{"id":5,"events":["workflow_job"]}`)
		case r.Method == "DELETE" && f.hooks[p] != "":
			delete(f.hooks, p)
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

// signIn menjalankan alur OAuth; jar kosong = belum masuk. Mengembalikan cookie sesi baru, alamat akhir, dan galat.
func signIn(t *testing.T, base, kind, code string, jar []*http.Cookie) ([]*http.Cookie, *url.URL) {
	t.Helper()
	req, _ := http.NewRequest("GET", base+"/auth/"+kind+"/start", nil)
	for _, ck := range jar {
		req.AddCookie(ck)
	}
	resp, err := noFollow.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	if loc.Path == "/dashboard" {
		return nil, loc
	}
	req, _ = http.NewRequest("GET", base+"/auth/"+kind+"/callback?code="+code+"&state="+loc.Query().Get("state"), nil)
	for _, ck := range resp.Cookies() {
		req.AddCookie(ck)
	}
	r, err := noFollow.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	back, _ := url.Parse(r.Header.Get("Location"))
	var out []*http.Cookie
	for _, ck := range r.Cookies() {
		if ck.Name == cookieName && ck.Value != "" {
			out = append(out, ck)
		}
	}
	return out, back
}

func TestForgeLogin(t *testing.T) {
	srv, gh, st := newConsole(t)
	gh.connected = true
	f := newPlatform(t)
	admin := &client{t: t, srv: srv}
	_, _, admin.jar = admin.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	fails := func(b *url.URL, part string) {
		t.Helper()
		if msg := b.Query().Get("link_error"); !strings.Contains(msg, part) {
			t.Fatalf("pesan = %q, mau memuat %q", msg, part)
		}
	}

	_, back := signIn(t, srv.URL, "gitlab", "7", nil)
	fails(back, "belum diatur")
	app := map[string]string{"base_url": f.URL, "client_id": "app-gitlab", "client_secret": "salah"}
	if code, out, _ := admin.do("PUT", "/api/v1/forges/apps/gitlab", app); code != 400 || !strings.Contains(out["error"].(string), "menolak") {
		t.Fatalf("secret salah = %d %v", code, out)
	}
	app["client_secret"] = "rahasia-app"
	for _, k := range []string{"gitlab", "gitea"} {
		if code, out, _ := admin.do("PUT", "/api/v1/forges/apps/"+k, app); code != 200 {
			t.Fatalf("simpan %s = %d %v", k, code, out)
		}
	}
	// Tanpa secret: yang tersimpan dipakai, tetapi hanya untuk server yang sama.
	if code, _, _ := admin.do("PUT", "/api/v1/forges/apps/gitlab", map[string]string{"base_url": f.URL, "client_id": "app-gitlab"}); code != 200 {
		t.Fatalf("simpan ulang tanpa secret = %d", code)
	}
	if code, _, _ := admin.do("PUT", "/api/v1/forges/apps/gitlab", map[string]string{"base_url": "https://lain.invalid", "client_id": "app-gitlab"}); code != 400 {
		t.Fatalf("secret lama untuk server lain = %d, mau 400", code)
	}
	if _, out, _ := admin.do("GET", "/api/v1/forges", nil); strings.Contains(strings.ToLower(toJSON(out)), "rahasia-app") {
		t.Fatal("client secret bocor ke konsol")
	}

	// Pendaftaran tertutup lalu terbuka.
	jar, back := signIn(t, srv.URL, "gitlab", "7", nil)
	if fails(back, "undangan"); len(jar) != 0 {
		t.Fatal("masuk saat pendaftaran tertutup")
	}
	admin.do("PUT", "/api/v1/signup", map[string]any{"open": true})
	jar, back = signIn(t, srv.URL, "gitlab", "7", nil)
	if len(jar) == 0 || !strings.HasPrefix(back.Fragment, "/repos/") {
		t.Fatalf("daftar lewat gitlab ditolak: %v", back)
	}
	user := &client{t: t, srv: srv, jar: jar}

	// Satu akun, tiga platform; lalu masuk lewat Gitea membuka akun yang sama.
	if _, back = signIn(t, srv.URL, "gitea", "9", jar); back.Query().Get("link_error") != "" {
		t.Fatalf("kaitkan gitea: %v", back)
	}
	jarGH, msg := githubSignIn(t, srv.URL) // akun GitHub lain yang belum terkait: akun terpisah
	if len(jarGH) == 0 {
		t.Fatalf("github: %s", msg)
	}
	ghUser := &client{t: t, srv: srv, jar: jarGH}
	if _, back = signIn(t, srv.URL, "gitlab", "7", jarGH); true {
		fails(back, "pengguna lain")
	}
	_, o1, _ := user.do("GET", "/api/v1/state", nil)
	jar2, _ := signIn(t, srv.URL, "gitea", "9", nil)
	_, o2, _ := (&client{t: t, srv: srv, jar: jar2}).do("GET", "/api/v1/state", nil)
	u1, u2 := o1["user"].(map[string]any), o2["user"].(map[string]any)
	if u1["id"] != u2["id"] || toJSON(u2["logins"]) != `{"gitea":"akun9","gitlab":"akun7"}` {
		t.Fatalf("akun = %v dan %v", u1, u2)
	}
	if _, back = signIn(t, srv.URL, "gitlab", "8", jar); true { // akun GitLab kedua
		fails(back, "akun7")
	}

	// Repo: hanya yang bisa diatur; aktif = webhook terpasang.
	_, me, _ := user.do("GET", "/api/v1/me", nil)
	ids := map[string]string{}
	for _, x := range me["installations"].([]any) {
		m := x.(map[string]any)
		ids[m["provider"].(string)] = strconv.FormatInt(int64(m["installation_id"].(float64)), 10)
	}
	repos := func(kind string) string {
		t.Helper()
		_, out, _ := user.do("GET", "/api/v1/me/installations/"+ids[kind]+"/repos", nil)
		s := ""
		for _, x := range out["items"].([]any) {
			m := x.(map[string]any)
			s += m["full_name"].(string) + map[bool]string{true: "+", false: ""}[m["selected"].(bool)] + " "
		}
		return s
	}
	if a, b := repos("gitlab"), repos("gitea"); a != "tim/sub/app tim/web " || b != "akun9/alat " {
		t.Fatalf("repo = %q dan %q", a, b)
	}
	repo := "/api/v1/me/installations/" + ids["gitlab"] + "/repos/71"
	if code, _, _ := ghUser.do("PUT", repo, nil); code != 404 {
		t.Fatalf("mengaktifkan repo di akun orang lain = %d, mau 404", code)
	}
	for range 2 { // dua kali = satu webhook
		if code, out, _ := user.do("PUT", repo, nil); code != 200 {
			t.Fatalf("aktifkan = %d %v", code, out)
		}
	}
	if code, out, _ := user.do("PUT", "/api/v1/me/installations/"+ids["gitea"]+"/repos/71", nil); code != 409 {
		// Server palsu ini sama untuk kedua platform, jadi repo 71 sudah dipesan akun GitLab.
		t.Fatalf("repo yang sama di akun lain = %d %v, mau 409", code, out)
	}
	if h := f.hooks["/api/v4/projects/71/hooks/5"]; h != srv.URL+"/webhook/"+ids["gitlab"]+"?repo=71" || len(f.hooks) != 1 {
		t.Fatalf("webhook = %v", f.hooks)
	}
	if code, out, _ := user.do("PUT", "/api/v1/me/installations/"+ids["gitlab"]+"/repos/72", nil); code != 400 || !strings.Contains(out["error"].(string), "Maintainer") {
		t.Fatalf("tanpa akses = %d %v", code, out)
	}
	if s := repos("gitlab"); s != "tim/sub/app+ tim/web " {
		t.Fatalf("setelah aktif = %q", s)
	}
	if code, _, _ := user.do("DELETE", repo, nil); code != 200 || len(f.hooks) != 0 || repos("gitlab") != "tim/sub/app tim/web " {
		t.Fatalf("matikan = %d, hook %v", code, f.hooks)
	}

	// Memutus akun ikut menghapus webhook; cara masuk terakhir tidak bisa diputus.
	user.do("PUT", repo, nil)
	if code, _, _ := user.do("DELETE", "/api/v1/me/logins/gitlab", nil); code != 200 || len(f.hooks) != 0 {
		t.Fatalf("putuskan = %d, hook %v", code, f.hooks)
	}
	if code, _, _ := user.do("DELETE", "/api/v1/me/logins/gitea", nil); code != 409 {
		t.Fatalf("putuskan kaitan terakhir = %d, mau 409", code)
	}
	// Kaitkan GitHub ke akun ini tidak menghapus kaitan Gitea (sinkron instalasi hanya milik GitHub).
	uid := int64(u1["id"].(float64))
	if err := st.SyncUserInstallations(t.Context(), uid, nil); err != nil {
		t.Fatal(err)
	}
	if u, _ := st.UserOwns(t.Context(), uid, mustInt(ids["gitea"])); !u {
		t.Fatal("kaitan Gitea hilang saat sinkron GitHub")
	}

	// Akun tanpa password yang dijadikan admin tetap masuk lewat platformnya, juga saat pendaftaran ditutup.
	role := func(r string) {
		t.Helper()
		if code, out, _ := admin.do("PATCH", "/api/v1/users/"+strconv.FormatInt(uid, 10), map[string]any{"role": r}); code != 200 {
			t.Fatalf("peran %s = %d %v", r, code, out)
		}
	}
	role("admin")
	admin.do("PUT", "/api/v1/signup", map[string]any{"open": false})
	if _, out, _ := (&client{t: t, srv: srv}).do("GET", "/api/v1/state", nil); toJSON(out["forge_signin"]) != `["gitea"]` {
		t.Fatalf("tombol masuk = %v", out["forge_signin"])
	}
	jar, back = signIn(t, srv.URL, "gitea", "9", nil)
	if code, _, _ := (&client{t: t, srv: srv, jar: jar}).do("GET", "/api/v1/overview", nil); code != 200 {
		t.Fatalf("admin tanpa password = %d, %v", code, back)
	}
	role("user")
	admin.do("PUT", "/api/v1/signup", map[string]any{"open": true})

	// Admin dengan password boleh mengaitkan, tetapi tidak boleh masuk lewat platform.
	if _, back = signIn(t, srv.URL, "gitlab", "1", admin.jar); back.Fragment != "/settings/account" || back.Query().Get("link_error") != "" {
		t.Fatalf("admin mengaitkan: %v", back)
	}
	jar, back = signIn(t, srv.URL, "gitlab", "1", nil)
	if fails(back, "email dan password"); len(jar) != 0 {
		t.Fatal("admin masuk lewat gitlab")
	}
	// Akun yang dihapus admin tidak meninggalkan token.
	if code, _, _ := admin.do("DELETE", "/api/v1/users/"+strconv.FormatInt(uid, 10), nil); code != 200 {
		t.Fatalf("hapus akun = %d", code)
	}
	var left int
	if err := st.Pool.QueryRow(t.Context(), `SELECT count(*) FROM forges WHERE token IS NOT NULL OR refresh_token IS NOT NULL`).Scan(&left); err != nil || left != 1 {
		t.Fatalf("token tersisa = %d (%v), mau 1 milik admin", left, err)
	}
	// State dari platform lain ditolak.
	req, _ := http.NewRequest("GET", srv.URL+"/auth/gitea/callback?code=9&state=gitlab.abc", nil)
	req.AddCookie(&http.Cookie{Name: oauthCookie, Value: "gitlab.abc"})
	r, err := noFollow.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	back, _ = url.Parse(r.Header.Get("Location"))
	fails(back, "kedaluwarsa")
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
func mustInt(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
