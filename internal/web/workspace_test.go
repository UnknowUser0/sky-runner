package web

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// noFollow: lihat redirect apa adanya (cookie dan Location).
var noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// githubLink menjalankan alur pengaitan GitHub untuk user yang sudah punya sesi.
func githubLink(t *testing.T, base string, jar []*http.Cookie) {
	t.Helper()
	req, _ := http.NewRequest("GET", base+"/auth/github/start", nil)
	for _, ck := range jar {
		req.AddCookie(ck)
	}
	resp, err := noFollow.Do(req)
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("start = %v %v", resp, err)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	state := loc.Query().Get("state")
	if loc.Path != "/login/oauth/authorize" || loc.Query().Get("client_id") != "cid-12345678" || state == "" {
		t.Fatalf("redirect = %s", loc)
	}
	// state salah ditolak
	bad, _ := http.NewRequest("GET", base+"/auth/github/callback?code=c&state=lain", nil)
	for _, ck := range resp.Cookies() {
		bad.AddCookie(ck)
	}
	if r, _ := noFollow.Do(bad); !strings.Contains(r.Header.Get("Location"), "github_error") {
		t.Fatalf("state salah harus ditolak: %s", r.Header.Get("Location"))
	}
	// Callback tanpa cookie sesi (Strict tidak ikut dari github.com) tetap mengaitkan ke pemulanya.
	req2, _ := http.NewRequest("GET", base+"/auth/github/callback?code=c&state="+state, nil)
	for _, ck := range resp.Cookies() {
		req2.AddCookie(ck)
	}
	r, err := noFollow.Do(req2)
	if err != nil || r.Header.Get("Location") != "/dashboard" {
		t.Fatalf("callback = %v %v", r, err)
	}
}

func TestWorkspaces(t *testing.T) {
	srv, gh, st := newConsole(t)
	admin := &client{t: t, srv: srv}
	_, _, ck := admin.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	admin.jar = ck

	// --- undangan: admin mengundang lewat email, user membuat password, lalu mengaitkan GitHub ---
	for _, bad := range []map[string]any{{"email": "bukan-email"}, {"email": "a@b"}, {"email": "x@contoh.com", "role": "root"}} {
		if code, _, _ := admin.do("POST", "/api/v1/users/invite", bad); code != 400 {
			t.Fatalf("undangan %v = %d, mau 400", bad, code)
		}
	}
	code, inv, _ := admin.do("POST", "/api/v1/users/invite", map[string]any{"email": "Octo@Contoh.com", "lang": "en"})
	link, _ := inv["link"].(string) // SMTP mati di test: tautan dikembalikan
	if code != 201 || inv["sent"] != false || !strings.Contains(link, "/dashboard#/invite/") {
		t.Fatalf("undangan = %d %v", code, inv)
	}
	tok := link[strings.Index(link, "/dashboard#/invite/")+len("/dashboard#/invite/"):]
	anon := &client{t: t, srv: srv}
	if code, out, _ := anon.do("POST", "/api/v1/invite/lookup", map[string]any{"token": tok}); code != 200 || out["email"] != "octo@contoh.com" {
		t.Fatalf("lookup = %d %v", code, out)
	}
	if code, _, _ := anon.do("POST", "/api/v1/invite/lookup", map[string]any{"token": "ngawur"}); code != 404 {
		t.Fatalf("lookup token salah = %d, mau 404", code)
	}
	if code, _, _ := anon.do("POST", "/api/v1/invite/accept", map[string]any{"token": tok, "password": "lemah"}); code != 400 {
		t.Fatalf("password lemah = %d, mau 400", code)
	}
	code, _, uck := anon.do("POST", "/api/v1/invite/accept", map[string]any{"token": tok, "password": "Password-Panjang1!"})
	if code != 200 || len(uck) == 0 {
		t.Fatalf("accept = %d", code)
	}
	if code, _, _ := anon.do("POST", "/api/v1/invite/accept", map[string]any{"token": tok, "password": "Password-Panjang1!"}); code != 404 {
		t.Fatalf("undangan dipakai dua kali = %d, mau 404", code)
	}
	if code, _, _ := admin.do("POST", "/api/v1/users/invite", map[string]any{"email": "octo@contoh.com"}); code != 409 {
		t.Fatalf("undang email yang sudah punya akun = %d, mau 409", code)
	}
	user := &client{t: t, srv: srv, jar: uck}
	githubLink(t, srv.URL, uck)
	if code, out, _ := user.do("GET", "/api/v1/state", nil); code != 200 || out["authenticated"] != true {
		t.Fatalf("state user: %v", out)
	}
	if _, out, _ := admin.do("GET", "/api/v1/notifications", nil); out["unread"] != float64(1) {
		t.Fatalf("admin harus dapat notifikasi pengguna baru: %v", out)
	}
	if code, _, _ := user.do("GET", "/api/v1/overview", nil); code != 403 {
		t.Fatalf("user membuka API admin = %d, mau 403", code)
	}
	code, out, _ := user.do("GET", "/api/v1/me", nil)
	insts, _ := out["installations"].([]any)
	if code != 200 || len(insts) != 2 || // octo dan acme; zulu akun pribadi orang lain
		out["hosts_ready"] != false { // belum ada host
		t.Fatalf("me = %d %v", code, out)
	}

	// --- pilih repo: hanya repo yang memang diberikan ke instalasi ---
	gh.repos = []github.Repo{{FullName: "octo/a"}, {FullName: "octo/b", Private: true}}
	if code, _, _ := user.do("PUT", "/api/v1/me/installations/900/repos", map[string]any{"mode": "selected", "add": []string{"evil/x"}}); code != 400 {
		t.Fatalf("repo asing = %d, mau 400", code)
	}
	if code, out, _ := user.do("PUT", "/api/v1/me/installations/900/repos", map[string]any{"mode": "selected", "add": []string{"octo/a", "evil/x"}}); code != 200 || out["count"] != float64(1) {
		t.Fatalf("simpan repo = %d %v", code, out)
	}
	if _, out, _ := user.do("GET", "/api/v1/me/installations/900/repos?allowed=1", nil); out["total"] != float64(1) || out["all"] != float64(2) || out["selected"] != float64(1) {
		t.Fatalf("repo yang diizinkan = %v", out)
	}
	if code, _, _ := user.do("PUT", "/api/v1/me/installations/900/repos", map[string]any{"mode": "selected", "remove": []string{"octo/a"}}); code != 400 {
		t.Fatalf("melepas repo terakhir = %d, mau 400", code)
	}
	if mode, repos, _ := st.TenantRepos(t.Context(), 900); mode != "selected" || len(repos) != 1 || repos[0] != "octo/a" {
		t.Fatalf("tersimpan %s %v", mode, repos)
	}
	if code, _, _ := user.do("GET", "/api/v1/me/installations/12345/repos", nil); code != 404 {
		t.Fatalf("instalasi orang lain = %d, mau 404", code)
	}
	if code, _, _ := user.do("PUT", "/api/v1/me/installations/900/repos", map[string]any{"mode": "all"}, "Origin", "https://evil.example"); code != 403 {
		t.Fatalf("lintas origin = %d, mau 403", code)
	}

	userJobs(t, st, user)
	// Admin juga melihat label nonaktif di /me/labels karena tenant miliknya tetap dilayani.
	var adminLabels []store.LabelRow
	getList(t, admin, "/api/v1/me/labels", &adminLabels)
	if len(adminLabels) != 2 || slices.IndexFunc(adminLabels, func(l store.LabelRow) bool { return l.Name == "sky-runner-off" && !l.Enabled }) < 0 {
		t.Fatalf("me/labels admin = %v", adminLabels)
	}

	// --- limit global dan override tenant, masing-masing bisa dimatikan ---
	if code, _, _ := admin.do("PUT", "/api/v1/limits", map[string]any{"limits": map[string]any{"max_parallel": map[string]any{"enabled": true, "value": 0}}}); code != 400 {
		t.Fatalf("limit 0 = %d, mau 400", code)
	}
	if code, _, _ := admin.do("PUT", "/api/v1/limits", map[string]any{"limits": map[string]any{"max_parallel": map[string]any{"enabled": false}, "max_vcpu": map[string]any{"enabled": true, "value": 2}}}); code != 200 {
		t.Fatalf("set limit global = %d", code)
	}
	tenant := func() map[string]any {
		rows, _ := st.Tenants(t.Context())
		var m map[string]any
		i := slices.IndexFunc(rows, func(r store.TenantRow) bool { return r.InstallationID == 900 })
		raw, _ := json.Marshal(rows[i])
		_ = json.Unmarshal(raw, &m)
		return m
	}
	if m := tenant(); m["max_parallel"] != float64(0) {
		t.Fatalf("global mati => tanpa batas, dapat %v", m["max_parallel"])
	}
	if code, _, _ := admin.do("PATCH", "/api/v1/tenants/900", map[string]any{"limits": map[string]any{"max_parallel": map[string]any{"mode": "custom", "value": 2}}}); code != 200 {
		t.Fatalf("override tenant = %d", code)
	}
	if m := tenant(); m["max_parallel"] != float64(2) {
		t.Fatalf("override custom = %v", m["max_parallel"])
	}
	_, _, _ = admin.do("PATCH", "/api/v1/tenants/900", map[string]any{"limits": map[string]any{"max_parallel": map[string]any{"mode": "inherit"}}})
	if m := tenant(); m["max_parallel"] != float64(0) {
		t.Fatalf("inherit = %v", m["max_parallel"])
	}
	if code, _, _ := admin.do("PATCH", "/api/v1/tenants/900", map[string]any{"limits": map[string]any{"nama_ngawur": map[string]any{"mode": "off"}}}); code != 400 {
		t.Fatalf("limit tak dikenal = %d, mau 400", code)
	}

	// --- user: tambah admin, tidak boleh menghapus diri sendiri / admin terakhir ---
	if code, _, _ := admin.do("POST", "/api/v1/users", creds{"budi@contoh.com", "Password-Panjang1!"}); code != 201 {
		t.Fatalf("tambah admin = %d", code)
	}
	if code, _, _ := admin.do("POST", "/api/v1/users", creds{"budi@contoh.com", "Password-Panjang1!"}); code != 409 {
		t.Fatalf("username kembar = %d, mau 409", code)
	}
	users, _ := st.ListUsers(t.Context())
	var adminID, ghID, budiID int64
	for _, u := range users {
		switch u.Username {
		case "admin@contoh.com":
			adminID = u.ID
		case "budi@contoh.com":
			budiID = u.ID
		case "octo@contoh.com":
			ghID = u.ID
		}
	}
	if code, _, _ := admin.do("DELETE", "/api/v1/users/"+itoa(adminID), nil); code != 409 {
		t.Fatalf("hapus diri sendiri = %d, mau 409", code)
	}
	if code, _, _ := admin.do("PATCH", "/api/v1/users/"+itoa(ghID), map[string]any{"disabled": true}); code != 200 {
		t.Fatalf("nonaktifkan user = %d", code)
	}
	if code, _, _ := user.do("GET", "/api/v1/me", nil); code != 401 {
		t.Fatalf("sesi user nonaktif = %d, mau 401", code)
	}
	if code, _, _ := admin.do("DELETE", "/api/v1/users/"+itoa(budiID), nil); code != 200 {
		t.Fatalf("hapus admin lain = %d", code)
	}
	if err := st.DeleteUser(t.Context(), adminID); err == nil {
		t.Fatal("admin terakhir tidak boleh dihapus")
	}

	// --- statistik ---
	if code, out, _ := admin.do("GET", "/api/v1/stats?range=7d", nil); code != 200 || len(out["jobs"].([]any)) == 0 {
		t.Fatalf("stats = %d %v", code, out)
	}
	if code, _, _ := admin.do("GET", "/api/v1/stats?range=1y", nil); code != 400 {
		t.Fatalf("rentang salah = %d, mau 400", code)
	}
}

// userJobs: riwayat berhalaman, filter, rincian, dan label; hanya milik instalasi sendiri.
func userJobs(t *testing.T, st *store.Store, user *client) {
	t.Helper()
	if _, err := st.Pool.Exec(t.Context(), `
		INSERT INTO tenants (installation_id, account_login, account_type) VALUES (901, 'zulu', 'User');
		INSERT INTO jobs (id, installation_id, repo_full_name, run_id, workflow_name, job_name, label, status, conclusion, reject_reason, queued_at)
		SELECT i, 900, CASE WHEN i % 2 = 0 THEN 'octo/a' ELSE 'octo/b' END, 7, 'CI', 'test', 'sky-runner-small',
		  CASE WHEN i = 12 THEN 'running' WHEN i = 11 THEN 'rejected' ELSE 'completed' END,
		  CASE WHEN i < 11 THEN CASE WHEN i <= 3 THEN 'failure' ELSE 'success' END END,
		  CASE WHEN i = 11 THEN 'kuota' END, now() - make_interval(mins => 100 - i)
		FROM generate_series(1, 12) i;
		INSERT INTO jobs (id, installation_id, repo_full_name, run_id, label, status) VALUES (99, 901, 'lain/x', 8, 'sky-runner-small', 'running');
		INSERT INTO labels (name, vcpu, memory_mib, disk_gib, enabled) VALUES ('sky-runner-on', 2, 4096, 20, true), ('sky-runner-off', 4, 8192, 40, false)`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		q           string
		total, rows int
		first       float64
	}{
		{"", 12, 10, 12}, {"?page=2", 12, 2, 2}, {"?page=9", 12, 2, 2}, {"?page=-1", 12, 10, 12}, {"?status=running", 1, 1, 12}, {"?status=success", 7, 7, 10},
		{"?status=failed", 3, 3, 3}, {"?status=rejected", 1, 1, 11}, {"?repo=octo/a&status=failed", 1, 1, 2}, {"?repo=lain/x", 0, 0, 0}, {"?status=ngawur", 0, 0, 0},
	} {
		code, out, _ := user.do("GET", "/api/v1/me/jobs"+c.q, nil)
		rows, _ := out["jobs"].([]any)
		if code != 200 || out["total"] != float64(c.total) || len(rows) != c.rows || out["running"] != float64(1) || out["all"] != float64(12) || len(out["repos"].([]any)) != 2 {
			t.Fatalf("me/jobs%s = %d %v", c.q, code, out)
		}
		if c.rows > 0 && rows[0].(map[string]any)["id"] != c.first {
			t.Fatalf("me/jobs%s baris pertama = %v", c.q, rows[0])
		}
	}
	code, out, _ := user.do("GET", "/api/v1/me/jobs/12", nil)
	if j, _ := out["job"].(map[string]any); code != 200 || j["workflow"] != "CI" || j["url"] != "https://github.com/octo/a/actions/runs/7/job/12" {
		t.Fatalf("rincian = %d %v", code, out)
	}
	for _, id := range []string{"99", "12345", "x"} {
		if code, _, _ := user.do("GET", "/api/v1/me/jobs/"+id, nil); code != 404 {
			t.Fatalf("job %s = %d, mau 404", id, code)
		}
	}
	// Job berjalan milik tenant lain (99) hanya terlihat admin.
	if l, err := st.RunningJobs(t.Context(), 0, store.LiveFilter{}); err != nil || l.All != 2 || len(l.Items) != 2 {
		t.Fatalf("semua job berjalan = %v %v", l, err)
	}
	if code, _, _ := user.do("GET", "/api/v1/running", nil); code != 403 {
		t.Fatalf("running untuk user biasa = %d, mau 403", code)
	}
	var run store.LivePage
	getList(t, user, "/api/v1/me/running?by=repo", &run)
	if run.All != 1 || len(run.Items) != 1 || run.Items[0].JobID != 12 || len(run.Groups) != 1 || run.Groups[0].Name != "octo/a" {
		t.Fatalf("me/running = %+v", run)
	}
	var ls []store.LabelRow
	getList(t, user, "/api/v1/me/labels", &ls)
	if len(ls) != 1 || ls[0].Name != "sky-runner-on" {
		t.Fatalf("me/labels = %v", ls)
	}
}

// getList membaca jawaban berbentuk array; client.do hanya membaca objek.
func getList(t *testing.T, user *client, path string, out any) {
	t.Helper()
	req, _ := http.NewRequest("GET", user.srv.URL+path, nil)
	for _, ck := range user.jar {
		req.AddCookie(ck)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil || resp.StatusCode != 200 {
		t.Fatalf("%s = %d %v", path, resp.StatusCode, err)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestLabelsCRUD(t *testing.T) {
	srv, _, st := newConsole(t)
	admin := &client{t: t, srv: srv}
	_, _, ck := admin.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	admin.jar = ck
	if err := st.SeedLabels(t.Context(), map[string]labels.Size{"sky-runner-small": {VCPU: 2, MemoryMiB: 4096, DiskGiB: 20}}); err != nil {
		t.Fatal(err)
	}
	big := map[string]any{"name": "sky-runner-xl", "vcpu": 16, "memory_mib": 32768, "disk_gib": 160}
	if code, _, _ := admin.do("POST", "/api/v1/labels", big); code != 201 {
		t.Fatalf("tambah = %d", code)
	}
	if code, _, _ := admin.do("POST", "/api/v1/labels", big); code != 409 {
		t.Fatalf("kembar = %d, mau 409", code)
	}
	for _, bad := range []map[string]any{{"name": "ubuntu", "vcpu": 2, "memory_mib": 4096, "disk_gib": 20}, {"name": "sky-runner-x", "vcpu": 0, "memory_mib": 4096, "disk_gib": 20}} {
		if code, _, _ := admin.do("POST", "/api/v1/labels", bad); code != 400 {
			t.Fatalf("label tidak valid %v = %d, mau 400", bad, code)
		}
	}
	// Ubah ukuran sekaligus ganti nama.
	if code, _, _ := admin.do("PUT", "/api/v1/labels/sky-runner-xl", map[string]any{"name": "sky-runner-huge", "vcpu": 32, "memory_mib": 65536, "disk_gib": 200}); code != 200 {
		t.Fatalf("ubah = %d", code)
	}
	if set, _ := st.LabelSet(t.Context()); set.Match([]string{"sky-runner-huge"}).Size.VCPU != 32 || set.Match([]string{"sky-runner-xl"}).Reject == "" {
		t.Fatal("ubah nama/ukuran tidak berlaku")
	}
	if code, _, _ := admin.do("PUT", "/api/v1/labels/sky-runner-nope", map[string]any{"vcpu": 2, "memory_mib": 4096, "disk_gib": 20}); code != 404 {
		t.Fatalf("ubah yang tak ada = %d, mau 404", code)
	}
	// Nonaktifkan: tidak dilayani, tetap terdaftar, bisa diaktifkan lagi; label aktif terakhir tidak boleh dimatikan.
	off := map[string]any{"name": "sky-runner-huge", "vcpu": 32, "memory_mib": 65536, "disk_gib": 200, "enabled": false}
	if code, _, _ := admin.do("PUT", "/api/v1/labels/sky-runner-huge", off); code != 200 {
		t.Fatalf("nonaktifkan = %d", code)
	}
	// Tetap dikenali tetapi bertanda Off: store hanya melayaninya untuk tenant milik admin.
	if set, _ := st.LabelSet(t.Context()); !set.Match([]string{"sky-runner-huge"}).Off {
		t.Fatal("label nonaktif tidak bertanda Off")
	}
	if code, _, _ := admin.do("PUT", "/api/v1/labels/sky-runner-small", map[string]any{"vcpu": 2, "memory_mib": 4096, "disk_gib": 20, "enabled": false}); code != 409 {
		t.Fatalf("matikan label aktif terakhir = %d, mau 409", code)
	}
	// Ubah ukuran tanpa field enabled tidak menyalakan lagi label yang mati.
	if code, _, _ := admin.do("PUT", "/api/v1/labels/sky-runner-huge", map[string]any{"vcpu": 16, "memory_mib": 65536, "disk_gib": 200}); code != 200 {
		t.Fatalf("ubah label nonaktif = %d", code)
	}
	if set, _ := st.LabelSet(t.Context()); !set.Match([]string{"sky-runner-huge"}).Off {
		t.Fatal("ubah ukuran menyalakan label nonaktif")
	}
	if code, _, _ := admin.do("DELETE", "/api/v1/labels/sky-runner-huge", nil); code != 200 {
		t.Fatalf("hapus = %d", code)
	}
	if code, _, _ := admin.do("DELETE", "/api/v1/labels/sky-runner-small", nil); code != 409 {
		t.Fatalf("hapus label terakhir = %d, mau 409", code)
	}
}

// SSE: tanpa login ditolak; setelah login, perubahan data (label baru) memicu event "change".
func TestEventsStream(t *testing.T) {
	eventPoll.Store(int64(50 * time.Millisecond))
	t.Cleanup(func() { eventPoll.Store(int64(2 * time.Second)) })
	srv, _, _ := newConsole(t)
	admin := &client{t: t, srv: srv}
	if code, _, _ := admin.do("GET", "/api/v1/events", nil); code != 401 {
		t.Fatalf("tanpa login = %d, mau 401", code)
	}
	_, _, ck := admin.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	admin.jar = ck

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/events", nil)
	for _, c := range ck {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("buka stream: %v %v", err, resp)
	}
	defer resp.Body.Close()
	go func() {
		time.Sleep(300 * time.Millisecond) // beri hub waktu mengambil sidik jari awal
		admin.do("POST", "/api/v1/labels", map[string]any{"name": "sky-runner-live", "vcpu": 2, "memory_mib": 4096, "disk_gib": 20})
	}()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "data: ") && strings.Contains(sc.Text(), "labels") {
			return
		}
	}
	t.Fatalf("event labels tidak datang: %v", sc.Err())
}
