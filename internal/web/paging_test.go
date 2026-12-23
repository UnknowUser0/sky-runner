package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/UnknowUser0/sky-runner/internal/store"
)

// Semua daftar dipotong di server: jumlah, pencarian, urutan, dan ujung halaman.
func TestPaging(t *testing.T) {
	srv, gh, st := newConsole(t)
	admin := &client{t: t, srv: srv}
	_, _, admin.jar = admin.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	if _, err := st.Pool.Exec(t.Context(), `
		INSERT INTO tenants (installation_id, account_login, account_type, suspended)
		  SELECT i, 'tim-' || lpad(i::text, 3, '0'), 'Organization', i = 130 FROM generate_series(1, 130) i;
		UPDATE tenants SET limits = '{"max_jobs_per_day": {"enabled": true, "value": 60}}' WHERE installation_id = 1;
		INSERT INTO users (username, role) SELECT 'orang' || i || '@contoh.com', 'user' FROM generate_series(1, 23) i;
		INSERT INTO invites (token_hash, email, role, expires_at) SELECT decode(md5(i::text), 'hex'), 'undang' || i || '@contoh.com', 'user', now() + interval '1 day' FROM generate_series(1, 11) i;
		INSERT INTO notifications (audience, kind, severity, title, body, link, created_at) SELECT 'admin', 'x', 'info', 'n' || i, '', '', now() + make_interval(secs => i) FROM generate_series(1, 64) i;
		INSERT INTO hosts (id, name, token_hash, vcpu_total, memory_mib_total, disk_gib_total, status, last_heartbeat_at, agent_version, images, image_state)
		  SELECT 'h' || i, 'vps-' || lpad(i::text, 2, '0'), ('t' || i)::bytea, 8, 16384, 100, CASE WHEN i = 25 THEN 'revoked' ELSE 'active' END,
		    CASE WHEN i = 24 THEN now() - interval '1 hour' ELSE now() END, CASE WHEN i = 3 THEN 'v8' ELSE 'v9' END, '{linux-x64}', '[{"id":"linux-x64","version":"v1"}]' FROM generate_series(1, 25) i;
		-- 1..300 berjalan, 301..325 selesai. Tim 1 terbanyak; job genap berasal dari repo privat.
		INSERT INTO jobs (id, installation_id, repo_full_name, run_id, workflow_name, job_name, label, status, conclusion, queued_at, started_at, repo_private)
		  SELECT i, CASE WHEN i <= 60 THEN 1 ELSE i % 130 + 1 END, CASE WHEN i % 2 = 0 THEN 'x/rahasia-' ELSE 'x/terbuka-' END || i, 1, 'CI', 'test', 'sky-runner-small',
		    CASE WHEN i <= 300 THEN 'running' ELSE 'completed' END, CASE WHEN i > 320 THEN 'failure' WHEN i > 300 THEN 'success' END,
		    now() - make_interval(secs => (1000 - i) / 1000.0), now() - make_interval(secs => (1000 - i) / 1000.0), i % 2 = 0 FROM generate_series(1, 325) i;
		INSERT INTO vm_requests (id, installation_id, job_id, label, vcpu, memory_mib, disk_gib, timeout_minutes, status)
		  SELECT id, installation_id, id, label, 2, 4096, 20, 60, 'fulfilled' FROM jobs;
		INSERT INTO vms (id, request_id, host_id, installation_id, label, vcpu, memory_mib, disk_gib, status, job_id, started_at, created_at)
		  SELECT 'sr-' || lpad(id::text, 4, '0'), id, CASE WHEN id <= 3 THEN 'h7' ELSE 'h9' END, installation_id, label, 2, 4096, 20, CASE WHEN status = 'running' THEN 'running' ELSE 'destroyed' END, id, started_at, queued_at FROM jobs`); err != nil {
		t.Fatal(err)
	}

	get := func(path string) map[string]any {
		t.Helper()
		code, out, _ := admin.do("GET", "/api/v1"+path, nil)
		if code != 200 {
			t.Fatalf("%s = %d %v", path, code, out)
		}
		return out
	}
	for _, c := range []struct {
		path             string
		total, all, rows int
		page             int
		key              string
		first            any
	}{
		{"/tenants", 130, 130, 10, 1, "login", "tim-001"},
		{"/tenants?page=13", 130, 130, 10, 13, "login", "tim-121"},
		{"/tenants?page=99&q=TIM-01", 10, 130, 10, 1, "login", "tim-010"},
		{"/tenants?q=%25", 0, 130, 0, 1, "", nil}, // % bukan wildcard
		{"/users?role=user&page=3", 23, 23, 3, 3, "", nil},
		{"/users?role=admin", 1, 1, 1, 1, "email", "admin@contoh.com"},
		{"/users?role=user&q=orang2", 5, 23, 5, 1, "", nil},
		{"/invites?page=2", 11, 11, 1, 2, "", nil},
		{"/notifications", 64, 64, 10, 1, "title", "n64"},
		{"/notifications?page=7", 64, 64, 4, 7, "title", "n4"},
		{"/hosts?page=3", 25, 25, 5, 3, "name", "vps-21"},
		{"/hosts?sort=load", 25, 25, 10, 1, "name", "vps-09"},
		{"/hosts?sort=load;drop", 25, 25, 10, 1, "name", "vps-01"},
		{"/hosts?q=S-1", 10, 25, 10, 1, "name", "vps-10"},
		{"/jobs", 325, 325, 10, 1, "id", 325.0},
		{"/jobs?page=33", 325, 325, 5, 33, "id", 5.0},
		{"/jobs?status=failed", 5, 325, 5, 1, "id", 325.0},
		{"/jobs?status=completed&page=2", 20, 325, 10, 2, "id", 310.0},
		{"/jobs?status=running&q=vps-07", 3, 325, 3, 1, "id", 3.0},
		{"/jobs?q=terbuka-7", 6, 325, 6, 1, "id", 79.0},
		{"/running", 300, 300, 10, 1, "job_id", 1.0},
		{"/running?page=30", 300, 300, 10, 30, "job_id", 291.0},
		{"/running?owner=tim-001&q=rahasia", 32, 300, 10, 1, "job_id", 2.0},
		{"/runners?page=2", 300, 300, 10, 2, "job_id", 11.0},
		{"/runners?q=terbuka", 150, 300, 10, 1, "job_id", 1.0},
		{"/runners?q=rahasia", 0, 300, 0, 1, "", nil}, // pencarian tidak boleh membocorkan nama repo privat
	} {
		p := get(c.path)
		rows, _ := p["items"].([]any)
		if p["total"] != float64(c.total) || p["all"] != float64(c.all) || p["page"] != float64(c.page) || p["per_page"] != 10.0 || len(rows) != c.rows {
			t.Fatalf("%s: total %v all %v page %v baris %d", c.path, p["total"], p["all"], p["page"], len(rows))
		}
		if c.key != "" && rows[0].(map[string]any)[c.key] != c.first {
			t.Fatalf("%s: baris pertama %v", c.path, rows[0])
		}
	}

	if n := get("/jobs?q=tidakada")["counts"].(map[string]any); n["running"] != 300.0 || n["failed"] != 5.0 || n["completed"] != 20.0 {
		t.Fatalf("jumlah per status = %v", n)
	}
	r := get("/runners?q=terbuka")
	g := r["groups"].([]any)
	if r["hidden"] != 150.0 || r["group_count"] != 130.0 || len(g) != 100 || g[0].(map[string]any)["name"] != "tim-001" || g[0].(map[string]any)["n"] != 62.0 || r["oldest"] == nil {
		t.Fatalf("ringkasan runner = %v %v %v %v", r["hidden"], r["group_count"], len(g), g[0])
	}

	h := get("/hosts/h7")
	if h["host"].(map[string]any)["name"] != "vps-07" || len(h["active"].([]any)) != 3 || len(h["recent"].([]any)) != 3 {
		t.Fatalf("host = %v", h)
	}
	if h := get("/hosts/h9"); len(h["active"].([]any)) != 297 || len(h["recent"].([]any)) != 6 || h["recent"].([]any)[0].(map[string]any)["id"] != 325.0 {
		t.Fatalf("host h9: %d aktif, %v", len(h["active"].([]any)), h["recent"])
	}
	f := get("/overview")["fleet"].(map[string]any)
	for k, want := range map[string]float64{"total": 24, "up": 23, "open": 23, "down": 1, "stale": 1, "no_image": 0, "vcpu": 184, "used_vcpu": 600, "free_vcpu": 21*8 + 2} {
		if f[k] != want {
			t.Fatalf("fleet %s = %v, mau %v", k, f[k], want)
		}
	}
	top := f["top"].([]any)
	if len(top) != 6 || top[0].(map[string]any)["name"] != "vps-24" || top[1].(map[string]any)["name"] != "vps-09" || f["first_stale"].(map[string]any)["name"] != "vps-03" {
		t.Fatalf("fleet = %v", f)
	}
	if a := get("/tenants/alerts"); a["total"] != 2.0 || a["items"].([]any)[0].(map[string]any)["login"] != "tim-001" || a["items"].([]any)[1].(map[string]any)["login"] != "tim-130" {
		t.Fatalf("tenant perlu diperiksa = %v", a)
	}
	for _, p := range []string{"/hosts/nihil", "/tenants/999", "/tenants/x"} {
		if code, _, _ := admin.do("GET", "/api/v1"+p, nil); code != 404 {
			t.Fatalf("%s = %d, mau 404", p, code)
		}
	}

	// Perubahan dari konsol langsung terlihat walau jawabannya baru saja disimpan di cache.
	if code, _, _ := admin.do("PATCH", "/api/v1/tenants/5", map[string]any{"suspended": true}); code != 200 || get("/tenants/5")["suspended"] != true || get("/tenants/alerts")["total"] != 3.0 {
		t.Fatal("cache memberi data lama setelah perubahan")
	}

	// Jawaban cache milik satu pengguna tidak pernah sampai ke pengguna lain.
	admin.do("PUT", "/api/v1/signup", map[string]any{"open": true})
	gh.public = nil
	jar, _ := githubSignIn(t, srv.URL)
	user := &client{t: t, srv: srv, jar: jar}
	if _, err := st.Pool.Exec(t.Context(), `INSERT INTO user_installations (user_id, installation_id) SELECT id, 1 FROM users WHERE github_id = 5`); err != nil {
		t.Fatal(err)
	}
	var mine, none store.LivePage
	getList(t, user, "/api/v1/me/running", &mine)
	getList(t, admin, "/api/v1/me/running", &none)
	if mine.All != 62 || none.All != 0 || none.Items == nil {
		t.Fatalf("me/running: user %d, admin %d", mine.All, none.All)
	}
	for _, p := range []string{"/hosts", "/hosts/h7", "/tenants", "/tenants/1", "/tenants/alerts", "/jobs", "/running", "/overview", "/users", "/invites"} {
		if code, out, _ := user.do("GET", "/api/v1"+p, nil); code != 403 {
			t.Fatalf("user membuka %s = %d %v", p, code, out)
		}
	}
}

func TestClip(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x?q=+%00a%ff"+strings.Repeat("é", 200)+"&page=abc&owner=o&repo=r&by=repo", nil)
	if q := query(r); !strings.HasPrefix(q.Q, "aé") || len([]rune(q.Q)) != 100 || q.Page != 0 {
		t.Fatalf("query = %+v", q)
	}
	if f := liveFilter(r); f.Group != "repo" || f.Pick != "r" {
		t.Fatalf("filter = %+v", f)
	}
}

// Tanpa Unwrap, SetWriteDeadline diam-diam gagal dan pembukaan port yang lama terputus di 30 detik.
func TestBumpWriterReachesConnection(t *testing.T) {
	if err := http.NewResponseController(&bumpWriter{ResponseWriter: httptest.NewRecorder()}).Flush(); err != nil {
		t.Fatal(err)
	}
}
