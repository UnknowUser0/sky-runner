package agentapi_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// fakeForge meniru API Gitea dan GitLab yang dipakai adapter, dan mencatat request yang diterima.
type fakeForge struct {
	*httptest.Server
	mu      sync.Mutex
	log     []string
	down    bool
	answers map[string]string // "METHOD path" -> JSON
}

func newForge(t *testing.T, answers map[string]string) *fakeForge {
	f := &fakeForge{answers: answers}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		key := r.Method + " " + r.URL.EscapedPath()
		f.mu.Lock()
		defer f.mu.Unlock()
		f.log = append(f.log, key+" "+r.Header.Get("Authorization")+" "+string(body))
		a, ok := f.answers[key]
		switch {
		case f.down:
			w.WriteHeader(503)
		case !ok:
			w.WriteHeader(404)
		case a == "tolak":
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"token dicabut"}`)
		default:
			_, _ = io.WriteString(w, a)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeForge) saw(part string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Contains(strings.Join(f.log, "\n"), part)
}

func (e *env) connect(kind, url, owner string) forge.Info {
	e.t.Helper()
	if _, err := e.forges.Connect(context.Background(), kind, url+"/", owner, "tok-admin"); err != nil {
		e.t.Fatal(err)
	}
	l, err := e.forges.List(context.Background())
	if err != nil || len(l) != 1 {
		e.t.Fatalf("koneksi = %+v, %v", l, err)
	}
	return l[0]
}

func (e *env) post(id int64, body string, hdr ...string) int {
	e.t.Helper()
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/webhook/%d", e.srv.URL, id), strings.NewReader(body))
	for i := 0; i < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// boot menjalankan VM sampai menerima config runner.
func (e *env) boot() (string, forge.RunnerConfig) {
	e.t.Helper()
	vm := e.claim()
	if vm == nil {
		e.t.Fatal("tidak ada request yang bisa di-claim")
	}
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", e.token, map[string]string{"status": "booting"}, 204, nil)
	var out map[string]string
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/jitconfig", e.token, nil, 200, &out)
	var rc forge.RunnerConfig
	if err := json.Unmarshal([]byte(out["encoded_jit_config"]), &rc); err != nil {
		e.t.Fatal(err)
	}
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", e.token, map[string]string{"status": "ready"}, 204, nil)
	return vm.ID, rc
}

func TestGiteaFlow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	const repo = "/api/v1/repos/tim/app"
	f := newForge(t, map[string]string{
		"GET /api/v1/orgs/Tim":                                 `{"name":"tim"}`,
		"POST " + repo + "/actions/runners/registration-token": `{"token":"reg-rahasia"}`,
		"POST /api/actions/runner.v1.RunnerService/Register":   `{"runner":{"id":"9","uuid":"u-9","token":"tok-runner","ephemeral":true}}`,
		"DELETE " + repo + "/actions/runners/9":                ``,
		"GET " + repo + "/actions/runs/1":                      `{"event":"push","path":"ci.yml@refs/heads/main"}`,
		"GET " + repo + "/actions/runs/2":                      `{"event":"pull_request","path":"ci.yml@refs/pull/7/head"}`,
		"GET " + repo + "/actions/runs/3":                      `{"event":"pull_request_target","path":"ci.yml@refs/heads/main"}`,
		"GET " + repo + "/pulls/7":                             `{"head":{"repo":{"full_name":"orang/app"}}}`,
	})
	if _, err := e.forges.Connect(ctx, forge.Gitea, f.URL, "tidak-ada", "x"); err == nil {
		t.Fatal("pemilik yang tidak ada harus ditolak")
	}
	c := e.connect(forge.Gitea, f.URL, "Tim")
	seq := 0
	hook := func(action string, job, run int64, runner, repo string) {
		t.Helper()
		seq++
		body := fmt.Sprintf(`{"action":%q,"workflow_job":{"id":%d,"run_id":%d,"name":"build","labels":["sky-runner-small"],"runner_name":%q,"conclusion":"success","html_url":"javascript:alert(1)"},"repository":{"full_name":%q,"private":false}}`, action, job, run, runner, repo)
		m := hmac.New(sha256.New, []byte(c.WebhookSecret))
		m.Write([]byte(body))
		sig := hex.EncodeToString(m.Sum(nil))
		h := []string{"X-Gitea-Event", "workflow_job", "X-Gitea-Delivery", fmt.Sprint(seq), "X-Gitea-Signature"}
		if s := e.post(c.ID, body, append(h, "00"+sig[2:])...); s != 401 && !strings.HasPrefix(sig, "00") {
			t.Fatalf("signature salah = %d", s)
		}
		for range 2 { // kiriman ulang yang sama tidak berpengaruh
			if s := e.post(c.ID, body, append(h, sig)...); s != 202 {
				t.Fatalf("webhook %s = %d", action, s)
			}
		}
	}

	hook("queued", 5, 1, "", "lain/app") // di luar pemilik koneksi
	hook("queued", 5, 2, "", "tim/app")  // PR dari fork
	hook("queued", 6, 3, "", "tim/app")  // asal tidak pasti
	hook("completed", 99, 1, "runner-lain", "tim/app")
	if s := e.scalar(`SELECT string_agg(external_id || ':' || status || ':' || (id >= 4503599627370496) || ':' || html_url, ',' ORDER BY id) FROM jobs`); s != "5:rejected:true:,6:rejected:true:" {
		t.Fatalf("jobs = %s", s)
	}

	// API mati: job ditahan, lalu dilepas reconciler.
	f.mu.Lock()
	f.down = true
	f.mu.Unlock()
	hook("queued", 7, 1, "", "tim/app")
	if e.claim() != nil {
		t.Fatal("job yang belum dicek fork-nya tidak boleh mendapat VM")
	}
	f.mu.Lock()
	f.down = false
	f.mu.Unlock()
	e.rec.Once(ctx)

	vm, rc := e.boot()
	if rc != (forge.RunnerConfig{Kind: "gitea", URL: f.URL, Token: "tok-runner", ID: 9, UUID: "u-9", Name: vm, Label: "sky-runner-small"}) {
		t.Fatalf("config = %+v", rc)
	}
	if !f.saw(`"ephemeral":true`) || !f.saw("token tok-admin") {
		t.Fatalf("request = %v", f.log)
	}

	// VM yang mengambil job yang sudah ditolak dihentikan, dan job aslinya kembali antre.
	hook("in_progress", 5, 2, vm, "tim/app")
	if s := e.scalar(`SELECT status FROM vms WHERE id = $1`, vm); s != "stopping" {
		t.Fatalf("vm = %s", s)
	}
	e.call("POST", "/agent/v1/vms/"+vm+"/status", e.token, map[string]string{"status": "destroyed"}, 204, nil)
	e.rec.Once(ctx)
	if !f.saw("DELETE " + repo + "/actions/runners/9") {
		t.Fatal("runner tidak dihapus")
	}

	vm, _ = e.boot()
	hook("in_progress", 7, 1, vm, "tim/app")
	hook("completed", 7, 1, vm, "tim/app")
	hook("queued", 7, 1, "", "tim/app") // dijalankan ulang dengan nomor yang sama
	if s := e.scalar(`SELECT string_agg(status, ',' ORDER BY id) FROM jobs WHERE external_id = 7`); s != "completed,queued" {
		t.Fatalf("rerun = %s", s)
	}

	// Ganti token mempertahankan tenant dan webhook secret; memutus koneksi membatalkan antrean.
	if again := e.connect(forge.Gitea, f.URL, "Tim"); again != c {
		t.Fatalf("koneksi berubah: %+v -> %+v", c, again)
	}
	if err := e.forges.Disconnect(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if s := e.scalar(`SELECT count(*)::text FROM vm_requests WHERE status = 'pending'`); s != "0" || e.post(c.ID, "{}") != 404 {
		t.Fatalf("koneksi masih hidup, pending = %s", s)
	}
}

func TestGitLabFlow(t *testing.T) {
	e := setup(t)
	f := newForge(t, map[string]string{
		"GET /api/v4/personal_access_tokens/self": `{"scopes":["api"]}`,
		"GET /api/v4/namespaces/grup%2Fsub":       `{"kind":"group","full_path":"grup/sub"}`,
		"GET /api/v4/projects/3/jobs/50":          `{"tag_list":["sky-runner-small"]}`,
		"GET /api/v4/projects/3/jobs/51":          `{"tag_list":["docker"]}`,
		"GET /api/v4/projects/grup%2Fsub%2Fapp":   `{"id":3}`,
		"POST /api/v4/user/runners":               `{"id":70,"token":"glrt-satu"}`,
		"DELETE /api/v4/runners/70":               ``,
	})
	c := e.connect(forge.GitLab, f.URL, "grup/sub")
	hook := func(want int, status string, job int64, runner string) {
		t.Helper()
		body := fmt.Sprintf(`{"object_kind":"build","build_id":%d,"build_name":"uji","build_stage":"test","build_status":%q,"pipeline_id":8,"project_id":3,
			"runner":{"description":%q,"tags":["sky-runner-small"]},"project":{"path_with_namespace":"grup/sub/app","web_url":"https://gl.test/grup/sub/app","visibility_level":20}}`, job, status, runner)
		if s := e.post(c.ID, body, "X-Gitlab-Event", "Job Hook", "X-Gitlab-Token", "salah"); s != 401 {
			t.Fatalf("token salah = %d", s)
		}
		if s := e.post(c.ID, body, "X-Gitlab-Event", "Job Hook", "X-Gitlab-Token", c.WebhookSecret); s != want {
			t.Fatalf("webhook %s = %d", status, s)
		}
	}
	hook(202, "created", 50, "")
	hook(202, "pending", 51, "") // tag runner lain
	hook(502, "pending", 52, "") // API gagal: jangan dianggap selesai
	hook(202, "pending", 50, "")
	if s := e.scalar(`SELECT string_agg(external_id || ':' || status || ':' || html_url, ',') FROM jobs`); s != "50:queued:https://gl.test/grup/sub/app/-/jobs/50" {
		t.Fatalf("jobs = %s", s)
	}
	vm, rc := e.boot()
	if rc.Kind != "gitlab" || rc.Token != "glrt-satu" || rc.URL != f.URL {
		t.Fatalf("config = %+v", rc)
	}
	if !f.saw(`"project_id":3`) || !f.saw(`"run_untagged":false`) || !f.saw("Bearer tok-admin") {
		t.Fatalf("request = %v", f.log)
	}
	hook(202, "running", 50, vm)
	hook(202, "failed", 50, vm)
	if s := e.scalar(`SELECT j.status || ':' || j.conclusion || ':' || v.status FROM jobs j JOIN vms v ON v.job_id = j.id`); s != "completed:failure:stopping" {
		t.Fatalf("akhir = %s", s)
	}
	e.call("POST", "/agent/v1/vms/"+vm+"/status", e.token, map[string]string{"status": "destroyed"}, 204, nil)
	e.rec.Once(context.Background())
	if !f.saw("DELETE /api/v4/runners/70") {
		t.Fatal("runner tidak dihapus")
	}
	// Repo publik di GitLab tetap disembunyikan dari halaman tanpa login.
	hook(202, "pending", 50, "")
	if e.claim() != nil {
		t.Fatal("nomor job GitLab tidak pernah dipakai ulang oleh kiriman ulang yang sama")
	}
	p, err := e.st.PublicRunners(context.Background(), store.LiveFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Items {
		if r.Repo != "" {
			t.Fatalf("repo terlihat publik: %+v", r)
		}
	}
}

// Akun pengguna: webhook bertanda tangan per repo, repo berganti nama, dan token yang diperbarui sendiri.
func TestForgeAccountFlow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	f := newForge(t, map[string]string{
		"POST /login/oauth/access_token":                                 `{"access_token":"akses-1","refresh_token":"segar-1","expires_in":3600}`,
		"GET /api/v1/user":                                               `{"id":7,"login":"rina"}`,
		"GET /api/v1/repositories/40":                                    `{"id":40,"full_name":"tim/app"}`,
		"GET /api/v1/repositories/41":                                    `{"id":41,"full_name":"tim/lain"}`,
		"POST /api/v1/repos/tim/app/hooks":                               `{"id":3,"events":["workflow_job"]}`,
		"POST /api/v1/repos/tim/lain/hooks":                              `{"id":4,"events":["workflow_job"]}`,
		"GET /api/v1/repos/tim/baru/actions/runs/1":                      `{"event":"push","path":"ci.yml@refs/heads/main"}`,
		"POST /api/v1/repos/tim/baru/actions/runners/registration-token": `{"token":"reg-rahasia"}`,
		"POST /api/actions/runner.v1.RunnerService/Register":             `{"runner":{"id":"9","uuid":"u-9","token":"tok-runner","ephemeral":true}}`,
	})
	// Aplikasi disimpan langsung: server palsu ini tidak menolak code percobaan.
	if err := e.forges.SaveApp(ctx, forge.Gitea, forge.App{BaseURL: f.URL, ClientID: "app", Secret: "s"}); err == nil {
		t.Fatal("server yang menerima code palsu harus ditolak")
	}
	b, _ := e.forges.Box.Seal([]byte(fmt.Sprintf(`{"base_url":%q,"client_id":"app","secret":"s"}`, f.URL)), "forge.app.gitea")
	if err := e.st.PutSettings(ctx, map[string][]byte{"forge.app.gitea": b}); err != nil {
		t.Fatal(err)
	}
	_, id, err := e.forges.SignIn(ctx, forge.Gitea, "c", "https://sky/auth/gitea/callback", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	secrets := map[int64]string{}
	for _, repo := range []int64{40, 41} {
		if err := e.forges.Enable(ctx, id, repo, "https://sky"); err != nil {
			t.Fatal(err)
		}
		f.mu.Lock()
		last := f.log[len(f.log)-1]
		f.mu.Unlock()
		var in struct {
			Config struct{ Secret, URL string } `json:"config"`
		}
		if err := json.Unmarshal([]byte(last[strings.Index(last, "{"):]), &in); err != nil || in.Config.URL != fmt.Sprintf("https://sky/webhook/%d?repo=%d", id, repo) {
			t.Fatalf("webhook = %s (%v)", last, err)
		}
		secrets[repo] = in.Config.Secret
	}
	seq := 0
	post := func(url string, signer, repo int64, name string) int {
		t.Helper()
		seq++
		body := fmt.Sprintf(`{"action":"queued","workflow_job":{"id":%d,"run_id":1,"name":"build","labels":["sky-runner-small"]},"repository":{"id":%d,"full_name":%q,"private":false}}`, seq, repo, name)
		m := hmac.New(sha256.New, []byte(secrets[signer]))
		m.Write([]byte(body))
		req, _ := http.NewRequest("POST", fmt.Sprintf("%s/webhook/%d%s", e.srv.URL, id, url), strings.NewReader(body))
		req.Header.Set("X-Gitea-Event", "workflow_job")
		req.Header.Set("X-Gitea-Delivery", fmt.Sprint("akun-", seq))
		req.Header.Set("X-Gitea-Signature", hex.EncodeToString(m.Sum(nil)))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	jobs := func() (n int) {
		t.Helper()
		if err := e.st.Pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE installation_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Admin repo 41 yang tahu secret-nya tidak bisa memalsukan job repo 40.
	if a, b, c := post("?repo=40", 41, 40, "tim/app"), post("?repo=41", 41, 40, "tim/app"), post("", 41, 41, "tim/lain"); a != 401 || b != 202 || c != 404 || jobs() != 0 {
		t.Fatalf("job palsu: %d %d %d, job %d", a, b, c, jobs())
	}
	if s := post("?repo=99", 40, 99, "tim/x"); s != 404 {
		t.Fatalf("repo yang tidak aktif = %d", s)
	}
	// Nama baru di payload diterima hanya bila API membenarkannya.
	if post("?repo=40", 40, 40, "tim/baru"); jobs() != 0 {
		t.Fatal("nama palsu diterima")
	}
	f.mu.Lock()
	f.answers["GET /api/v1/repositories/40"] = `{"id":40,"full_name":"tim/baru"}`
	f.answers["POST /login/oauth/access_token"] = `{"access_token":"akses-2","refresh_token":"segar-2","expires_in":3600}`
	f.mu.Unlock()
	// Token habis: webhook berikutnya memperbaruinya dulu. Dua sekaligus hanya memakai refresh token sekali.
	if _, err := e.st.Pool.Exec(ctx, `UPDATE forges SET token_expires_at = now() - interval '1 minute' WHERE installation_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { _, _ = e.forges.IsFork(ctx, id, "tim/baru", 1) })
	}
	wg.Wait()
	f.mu.Lock()
	n := strings.Count(strings.Join(f.log, "\n"), "segar-1")
	f.mu.Unlock()
	if n != 1 || !f.saw("token akses-2") {
		t.Fatalf("refresh token dipakai %d kali", n)
	}
	if s := post("?repo=40", 40, 40, "tim/baru"); s != 202 || jobs() != 1 {
		t.Fatalf("job = %d, jumlah %d", s, jobs())
	}
	e.rec.Once(ctx) // cek fork
	if _, rc := e.boot(); rc.Token != "tok-runner" {
		t.Fatalf("runner = %+v", rc)
	}
	// Refresh token ditolak: pemiliknya diberi tahu, sekali per token.
	f.mu.Lock()
	f.answers["POST /login/oauth/access_token"] = "tolak"
	f.mu.Unlock()
	if _, err := e.st.Pool.Exec(ctx, `UPDATE forges SET token_expires_at = date_trunc('second', now()) WHERE installation_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := e.forges.RefreshDue(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.st.Pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE kind = 'forge_expired' AND installation_id = $1`, id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("notifikasi = %d (%v)", n, err)
	}
}
