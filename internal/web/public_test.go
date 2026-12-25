package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// githubSignIn masuk lewat GitHub tanpa sesi; mengembalikan cookie sesi dan pesan galat.
func githubSignIn(t *testing.T, base string) ([]*http.Cookie, string) {
	t.Helper()
	resp, err := noFollow.Get(base + "/auth/github/start")
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	req, _ := http.NewRequest("GET", base+"/auth/github/callback?code=c&state="+loc.Query().Get("state"), nil)
	for _, ck := range resp.Cookies() {
		req.AddCookie(ck)
	}
	r, err := noFollow.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	back, _ := url.Parse(r.Header.Get("Location"))
	var jar []*http.Cookie
	for _, ck := range r.Cookies() {
		if ck.Name == cookieName && ck.Value != "" {
			jar = append(jar, ck)
		}
	}
	return jar, back.Query().Get("link_error")
}

func TestOpenSignup(t *testing.T) {
	srv, gh, st := newConsole(t)
	gh.connected = true
	admin := &client{t: t, srv: srv}
	_, _, admin.jar = admin.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})

	signin := func(want bool, when string) {
		t.Helper()
		if _, out, _ := (&client{t: t, srv: srv}).do("GET", "/api/v1/state", nil); out["github_signin"] != want || out["github_link"] != true {
			t.Fatalf("%s: github_signin = %v, mau %v (github_link %v)", when, out["github_signin"], want, out["github_link"])
		}
	}

	// Bawaan: tertutup, akun baru ditolak dan tidak dibuat.
	signin(false, "tertutup")
	if jar, msg := githubSignIn(t, srv.URL); len(jar) != 0 || !strings.Contains(msg, "undangan") {
		t.Fatalf("pendaftaran tertutup: cookie %v pesan %q", jar, msg)
	}
	if n, _ := st.UserCount(t.Context()); n != 1 {
		t.Fatalf("akun terbuat saat pendaftaran tertutup: %d", n)
	}
	if code, _, _ := admin.do("PUT", "/api/v1/signup", map[string]any{}); code != 400 {
		t.Fatalf("tanpa open = %d, mau 400", code)
	}
	if code, _, _ := admin.do("PUT", "/api/v1/signup", map[string]any{"open": true}); code != 200 {
		t.Fatalf("buka pendaftaran = %d", code)
	}
	signin(true, "terbuka")
	jar, msg := githubSignIn(t, srv.URL)
	if len(jar) == 0 {
		t.Fatalf("pendaftaran terbuka ditolak: %q", msg)
	}
	user := &client{t: t, srv: srv, jar: jar}
	_, out, _ := user.do("GET", "/api/v1/state", nil)
	if u, _ := out["user"].(map[string]any); u["role"] != "user" || u["github_login"] != "octo" || out["open_signup"] != true {
		t.Fatalf("akun baru = %v", out)
	}
	if code, _, _ := user.do("PUT", "/api/v1/signup", map[string]any{"open": false}); code != 403 {
		t.Fatalf("user biasa mengubah pendaftaran = %d, mau 403", code)
	}

	// Ditutup lagi: akun yang sudah ada tetap bisa masuk, tanpa akun ganda.
	admin.do("PUT", "/api/v1/signup", map[string]any{"open": false})
	signin(true, "tertutup, ada akun tanpa password")
	if jar, msg := githubSignIn(t, srv.URL); len(jar) == 0 {
		t.Fatalf("akun lama ditolak: %q", msg)
	}
	if n, _ := st.UserCount(t.Context()); n != 2 {
		t.Fatalf("jumlah akun = %d, mau 2", n)
	}
	if _, err := st.Pool.Exec(t.Context(), `UPDATE users SET disabled = true WHERE github_id = 5`); err != nil {
		t.Fatal(err)
	}
	signin(false, "tertutup, akunnya nonaktif")
	if jar, msg := githubSignIn(t, srv.URL); len(jar) != 0 || !strings.Contains(msg, "dinonaktifkan") {
		t.Fatalf("akun nonaktif: cookie %v pesan %q", jar, msg)
	}
	if _, err := st.Pool.Exec(t.Context(), `UPDATE users SET disabled = false, role = 'admin' WHERE github_id = 5`); err != nil {
		t.Fatal(err)
	}
	if jar, msg := githubSignIn(t, srv.URL); len(jar) == 0 {
		t.Fatalf("admin tanpa password terkunci: %q", msg)
	}
	if _, err := st.Pool.Exec(t.Context(), `UPDATE users SET password_hash = 'x' WHERE github_id = 5`); err != nil {
		t.Fatal(err)
	}
	if jar, msg := githubSignIn(t, srv.URL); len(jar) != 0 || !strings.Contains(msg, "punya password") {
		t.Fatalf("admin dengan password masuk lewat GitHub: %q", msg)
	}
}

func TestRunnersCapacityAndLogs(t *testing.T) {
	srv, gh, st := newConsole(t)
	admin := &client{t: t, srv: srv}
	_, _, admin.jar = admin.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	admin.do("PUT", "/api/v1/signup", map[string]any{"open": true})
	jar, _ := githubSignIn(t, srv.URL)
	user := &client{t: t, srv: srv, jar: jar} // octo: akun pribadi octo (900) dan anggota acme (910)
	if _, err := st.Pool.Exec(t.Context(), `
		INSERT INTO tenants (installation_id, account_login, account_type) VALUES (920, 'zulu', 'User');
		INSERT INTO jobs (id, installation_id, repo_full_name, run_id, workflow_name, job_name, label, status, started_at, repo_private) VALUES
		  (1, 920, 'zulu/rahasia', 1, 'deploy-rahasia', 'job-rahasia', 'sky-runner-small', 'running', now(), true),
		  (2, 920, 'zulu/terbuka', 1, 'CI', 'test', 'sky-runner-small', 'running', now(), false),
		  (3, 900, 'octo/privat', 1, 'CI', 'test', 'sky-runner-small', 'completed', now(), true),
		  (4, 910, 'acme/boleh', 1, 'CI', 'test', 'sky-runner-small', 'completed', now(), true),
		  (5, 910, 'acme/tidak', 1, 'CI', 'test', 'sky-runner-small', 'completed', now(), true),
		  (6, 920, 'zulu/dulu-publik', 1, 'CI', 'test', 'sky-runner-small', 'completed', now(), false);
		INSERT INTO hosts (id, name, token_hash, vcpu_total, memory_mib_total, disk_gib_total, status, last_heartbeat_at) VALUES
		  ('h1', 'vps-a', 'a', 8, 16384, 100, 'active', now()), ('h2', 'vps-b', 'b', 4, 8192, 50, 'active', now()),
		  ('h3', 'vps-mati', 'c', 64, 65536, 900, 'active', now() - interval '1 hour');
		INSERT INTO vm_requests (id, installation_id, job_id, label, vcpu, memory_mib, disk_gib, timeout_minutes, status)
		  SELECT i, 920, i, 'sky-runner-small', 2, 4096, 20, 60, 'fulfilled' FROM generate_series(1, 2) i;
		INSERT INTO vms (id, request_id, host_id, installation_id, label, vcpu, memory_mib, disk_gib, status, job_id, started_at)
		  SELECT 'sr-' || i, i, 'h' || i, 920, 'sky-runner-small', 2, 4096, 20, 'running', i, now() FROM generate_series(1, 2) i`); err != nil {
		t.Fatal(err)
	}
	gh.public = map[string]bool{"zulu/terbuka": true}
	gh.access = map[string]string{"acme/boleh": "octo"}

	raw := func(c *client, path string) string {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for _, ck := range c.jar {
			req.AddCookie(ck)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s = %v %v", path, resp, err)
		}
		defer resp.Body.Close()
		var v json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return string(v)
	}
	// Terbuka tanpa login. Repo privat: hanya nama akun; berlaku juga untuk admin.
	anon := &client{t: t, srv: srv}
	for _, c := range []*client{anon, user, admin} {
		body := raw(c, "/api/v1/runners")
		if strings.Contains(body, "rahasia") || !strings.Contains(body, "zulu/terbuka") || strings.Count(body, `"owner":"zulu"`) != 2 {
			t.Fatalf("runner aktif = %s", body)
		}
	}
	cap := raw(anon, "/api/v1/capacity")
	if cap != `{"total":{"vcpu":12,"memory_mib":24576,"disk_gib":150},"used":{"vcpu":4,"memory_mib":8192,"disk_gib":40},"running":2,"queued":0,"servers":[`+
		`{"status":"running","vms":1,"vcpu":8,"used_vcpu":2,"memory_mib":16384,"used_memory_mib":4096},`+
		`{"status":"running","vms":1,"vcpu":4,"used_vcpu":2,"memory_mib":8192,"used_memory_mib":4096},`+
		`{"status":"down","vms":0,"vcpu":64,"used_vcpu":0,"memory_mib":65536,"used_memory_mib":0}]}` {
		t.Fatalf("kapasitas = %s", cap)
	}
	for _, c := range []struct {
		who  *client
		id   string
		want int
	}{
		{user, "1", 404},  // privat milik orang lain
		{user, "2", 200},  // publik milik orang lain
		{user, "3", 200},  // privat milik sendiri
		{user, "4", 200},  // privat organisasi, punya akses di GitHub
		{user, "5", 404},  // privat organisasi, tanpa akses
		{user, "6", 404},  // dulu publik, sekarang privat
		{admin, "1", 404}, // admin konsol bukan pemilik
		{admin, "2", 200},
		{user, "77", 404}, {user, "x", 404},
		{anon, "2", 401},
	} {
		if code, out, _ := c.who.do("GET", "/api/v1/logs/"+c.id, nil); code != c.want {
			t.Fatalf("log %s = %d %v, mau %d", c.id, code, out, c.want)
		}
	}
}
