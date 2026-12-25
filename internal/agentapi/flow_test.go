package agentapi_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/agentapi"
	"github.com/UnknowUser0/sky-runner/internal/db"
	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/reconcile"
	"github.com/UnknowUser0/sky-runner/internal/secretbox"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/webhook"
)

// fakeGitHub meniru API GitHub yang dipakai controller.
type fakeGitHub struct {
	nextRunner atomic.Int64
	deleted    []int64
	fork       map[int64]bool // run_id -> dari fork
}

func (f *fakeGitHub) GenerateJITConfig(_ context.Context, s github.Scope, r github.JITRequest) (*github.JITConfig, error) {
	if s.Org != "acme" || len(r.Labels) != 1 {
		return nil, fmt.Errorf("scope/label salah: %+v %+v", s, r)
	}
	c := &github.JITConfig{EncodedJITConfig: "jit-for-" + r.Name}
	c.Runner.ID = 100 + f.nextRunner.Add(1)
	return c, nil
}
func (f *fakeGitHub) DeleteRunner(_ context.Context, _ github.Scope, id int64) error {
	f.deleted = append(f.deleted, id)
	return nil
}
func (f *fakeGitHub) GetWorkflowRun(_ context.Context, _ int64, repo string, runID int64) (*github.WorkflowRun, error) {
	var w github.WorkflowRun
	w.Repository.FullName = repo
	head := repo
	if f.fork[runID] {
		head = "evil/" + strings.Split(repo, "/")[1]
	}
	w.HeadRepository = &struct {
		FullName string `json:"full_name"`
		Fork     bool   `json:"fork"`
	}{FullName: head}
	return &w, nil
}

type env struct {
	forges *forge.Manager
	t      *testing.T
	srv    *httptest.Server
	st     *store.Store
	gh     *fakeGitHub
	rec    *reconcile.Reconciler
	token  string
	seq    int
	concl  string // conclusion pada webhook completed (default success)
	lh     *labels.Holder
}

const secret = "whsec-test"

func setup(t *testing.T) *env {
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
	ls, err := labels.Load("../../config/labels.yaml")
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)
	gh := &fakeGitHub{fork: map[int64]bool{}}
	mux := http.NewServeMux()
	lh := labels.NewHolder(ls)
	mux.Handle("POST /webhook", &webhook.Handler{Secret: []byte(secret), Labels: lh, Store: st, Log: log})
	box, err := secretbox.New("kunci-uji-yang-cukup-panjang")
	if err != nil {
		t.Fatal(err)
	}
	forges := &forge.Manager{Store: st, Box: box, Labels: lh, Log: log}
	mux.Handle("POST /webhook/{id}", forges)
	(&agentapi.API{Store: st, JIT: gh, Forges: forges, Log: log, PollInterval: 10 * time.Millisecond}).Register(mux, func(h http.Handler) http.Handler { return h })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	e := &env{t: t, srv: srv, st: st, gh: gh, lh: lh, forges: forges,
		rec: &reconcile.Reconciler{Store: st, GitHub: gh, Forges: forges, Log: log, HeartbeatTimeout: time.Minute, BootTimeout: time.Minute, IdleTimeout: time.Minute}}

	join, err := st.CreateJoinToken(ctx, time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	var reg struct {
		HostToken string `json:"host_token"`
	}
	e.call("POST", "/agent/v1/register", "", map[string]any{"join_token": join,
		"host": map[string]any{"name": "host-1", "vcpu_total": 32, "memory_mib_total": 65536, "disk_gib_total": 500}}, 201, &reg)
	e.token = reg.HostToken
	e.pickImage()
	// Join token sekali pakai.
	e.call("POST", "/agent/v1/register", "", map[string]any{"join_token": join,
		"host": map[string]any{"name": "host-2", "vcpu_total": 1, "memory_mib_total": 1, "disk_gib_total": 1}}, 401, nil)
	return e
}

func (e *env) call(method, path, token string, body any, want int, out any) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, e.srv.URL+path, bytes.NewReader(b))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		e.t.Fatalf("%s %s = %d (want %d): %s", method, path, resp.StatusCode, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			e.t.Fatal(err)
		}
	}
}

// hook mengirim webhook workflow_job bertanda tangan. guid kosong = buat baru.
func (e *env) hook(guid, action string, jobID, runID int64, private bool, runner string) string {
	e.t.Helper()
	if guid == "" {
		e.seq++
		guid = fmt.Sprintf("00000000-0000-0000-0000-%012d", e.seq)
	}
	rn := "null"
	if runner != "" {
		rn = `"` + runner + `"`
	}
	concl := e.concl
	if concl == "" {
		concl = "success"
	}
	body := fmt.Sprintf(`{"action":%q,"workflow_job":{"id":%d,"run_id":%d,"run_attempt":1,"workflow_name":"ci","name":"build",
		"labels":["sky-runner-small"],"runner_name":%s,"conclusion":%q},
		"repository":{"full_name":"acme/app","private":%v,"owner":{"login":"acme","type":"Organization"}},
		"installation":{"id":77}}`, action, jobID, runID, rn, concl, private)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(body))
	req, _ := http.NewRequest("POST", e.srv.URL+"/webhook", strings.NewReader(body))
	req.Header.Set("X-GitHub-Event", "workflow_job")
	req.Header.Set("X-GitHub-Delivery", guid)
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(m.Sum(nil)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 202 {
		e.t.Fatalf("webhook %s = %d", action, resp.StatusCode)
	}
	return guid
}

func (e *env) claim() *store.ClaimedVM { return e.claimAs(e.token) }

// claimAs: claim sebagai host tertentu. Agent sengaja melaporkan kapasitas bebas yang
// besar; controller harus tetap memakai hitungannya sendiri.
func (e *env) claimAs(token string) *store.ClaimedVM {
	e.t.Helper()
	req, _ := json.Marshal(map[string]any{"free": map[string]int{"vcpu": 30, "memory_mib": 60000, "disk_gib": 400}, "wait_seconds": 0})
	r, _ := http.NewRequest("POST", e.srv.URL+"/agent/v1/claim", bytes.NewReader(req))
	r.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 204 {
		return nil
	}
	var vm store.ClaimedVM
	if err := json.NewDecoder(resp.Body).Decode(&vm); err != nil || resp.StatusCode != 200 {
		e.t.Fatalf("claim %d %v", resp.StatusCode, err)
	}
	return &vm
}

func (e *env) scalar(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.st.Pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

func TestEndToEndHappyPath(t *testing.T) {
	e := setup(t)
	auth := e.token

	guid := e.hook("", "queued", 11, 501, true, "")
	e.hook(guid, "queued", 11, 501, true, "") // redelivery GUID sama
	if n := e.scalar(`SELECT count(*)::text FROM vm_requests`); n != "1" {
		t.Fatalf("redelivery menggandakan request: %s", n)
	}

	vm := e.claim()
	if vm == nil || vm.Label != "sky-runner-small" || vm.VCPU != 2 || !strings.HasPrefix(vm.ID, "sr-") {
		t.Fatalf("claim = %+v", vm)
	}
	if e.claim() != nil {
		t.Fatal("request yang sama tidak boleh di-claim dua kali")
	}

	e.call("POST", "/agent/v1/vms/"+vm.ID+"/jitconfig", auth, nil, 409, nil) // belum booting
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", auth, map[string]string{"status": "running"}, 409, nil)
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", auth, map[string]string{"status": "booting"}, 204, nil)
	var jit map[string]string
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/jitconfig", auth, nil, 200, &jit)
	if jit["encoded_jit_config"] != "jit-for-"+vm.ID {
		t.Fatalf("jit = %v", jit)
	}
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/jitconfig", auth, nil, 409, nil) // sekali saja
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", auth, map[string]string{"status": "ready"}, 204, nil)
	e.call("POST", "/agent/v1/vms/sr-bukanmilikku/status", auth, map[string]string{"status": "ready"}, 404, nil)
	e.call("POST", "/agent/v1/heartbeat", "srh_palsu", map[string]any{"vms": []string{}}, 401, nil)

	e.hook("", "in_progress", 11, 501, true, vm.ID)
	if s := e.scalar(`SELECT status || ':' || job_id FROM vms WHERE id = $1`, vm.ID); s != "running:11" {
		t.Fatalf("vm = %s", s)
	}
	e.hook("", "completed", 11, 501, true, vm.ID)

	var hb map[string][]string
	e.call("POST", "/agent/v1/heartbeat", auth, map[string]any{"agent_version": "t", "vms": []string{vm.ID, "sr-yatim"}}, 200, &hb)
	if strings.Join(hb["destroy"], ",") != vm.ID+",sr-yatim" && strings.Join(hb["destroy"], ",") != "sr-yatim,"+vm.ID {
		t.Fatalf("destroy = %v", hb["destroy"])
	}
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", auth, map[string]string{"status": "destroyed"}, 204, nil)
	e.call("POST", "/agent/v1/heartbeat", auth, map[string]any{"vms": []string{}}, 200, &hb)
	if len(hb["destroy"]) != 0 {
		t.Fatalf("destroy = %v", hb["destroy"])
	}

	e.rec.Once(context.Background())
	if len(e.gh.deleted) != 1 || e.scalar(`SELECT runner_cleaned::text FROM vms WHERE id = $1`, vm.ID) != "true" {
		t.Fatalf("runner tidak dibersihkan: %v", e.gh.deleted)
	}
	if s := e.scalar(`SELECT status || ':' || conclusion FROM jobs WHERE id = 11`); s != "completed:success" {
		t.Fatalf("job = %s", s)
	}
	e.hook("", "queued", 12, 502, false, "")
	if s := e.scalar(`SELECT string_agg(id || ':' || repo_private, ',' ORDER BY id) FROM jobs`); s != "11:true,12:false" {
		t.Fatalf("repo privat = %s", s)
	}
}

func TestQuotaForkAndLease(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// max_parallel = 1: job kedua menunggu sampai VM pertama selesai.
	e.hook("", "queued", 21, 600, true, "")
	if _, err := e.st.Pool.Exec(ctx, `UPDATE tenants SET limits = '{"max_parallel":{"enabled":true,"value":1},"max_jobs_per_day":{"enabled":true,"value":3}}'`); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 22, 600, true, "")
	first := e.claim()
	if first == nil || e.claim() != nil {
		t.Fatal("max_parallel tidak dihormati")
	}

	// Kuota harian: job ke-4 hari ini ditolak dengan alasan tercatat.
	e.hook("", "queued", 23, 600, true, "")
	e.hook("", "queued", 24, 600, true, "")
	if s := e.scalar(`SELECT status || ':' || reject_reason FROM jobs WHERE id = 24`); !strings.HasPrefix(s, "rejected:kuota harian 3 job") {
		t.Fatalf("job 24 = %s", s)
	}

	// Lease habis: VM provisioning gagal, request kembali ke antrean.
	if _, err := e.st.Pool.Exec(ctx, `UPDATE vm_requests SET lease_expires_at = now() - interval '1 second' WHERE status = 'claimed'`); err != nil {
		t.Fatal(err)
	}
	e.rec.Once(ctx)
	if s := e.scalar(`SELECT status FROM vms WHERE id = $1`, first.ID); s != "failed" {
		t.Fatalf("vm setelah lease habis = %s", s)
	}
	if again := e.claim(); again == nil || again.ID == first.ID {
		t.Fatal("request harus di-claim ulang dengan VM baru")
	}

	// Repo publik: job dari fork ditolak, job dari repo sendiri diterima.
	if _, err := e.st.Pool.Exec(ctx, `UPDATE tenants SET limits = '{"max_parallel":{"enabled":true,"value":10},"max_jobs_per_day":{"enabled":true,"value":100}}'`); err != nil {
		t.Fatal(err)
	}
	e.gh.fork[700] = true
	e.hook("", "queued", 31, 700, false, "") // fork
	e.hook("", "queued", 32, 701, false, "") // bukan fork
	if s := e.scalar(`SELECT count(*)::text FROM vm_requests WHERE NOT admitted`); s != "2" {
		t.Fatalf("job repo publik harus menunggu admission: %s", s)
	}
	e.rec.Once(ctx)
	if s := e.scalar(`SELECT status FROM jobs WHERE id = 31`); s != "rejected" {
		t.Fatalf("job fork = %s", s)
	}
	if s := e.scalar(`SELECT r.status || ':' || r.admitted FROM vm_requests r WHERE job_id = 32`); s != "pending:true" {
		t.Fatalf("job non-fork = %s", s)
	}
}

func TestReconcilerStopsStaleVMsAndDeadHosts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.hook("", "queued", 41, 800, true, "")
	vm := e.claim()
	for _, s := range []string{"booting", "ready"} {
		e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", e.token, map[string]string{"status": s}, 204, nil)
	}
	// VM siap tetapi tidak ada job yang diambil melewati idle timeout.
	if _, err := e.st.Pool.Exec(ctx, `UPDATE vms SET booted_at = now() - interval '2 minutes'`); err != nil {
		t.Fatal(err)
	}
	e.rec.Once(ctx)
	if s := e.scalar(`SELECT status || ':' || failure_reason FROM vms WHERE id = $1`, vm.ID); !strings.HasPrefix(s, "stopping:idle timeout") {
		t.Fatalf("vm = %s", s)
	}
	// Host berhenti mengirim heartbeat.
	e.hook("", "queued", 42, 801, true, "")
	vm2 := e.claim()
	e.call("POST", "/agent/v1/vms/"+vm2.ID+"/status", e.token, map[string]string{"status": "booting"}, 204, nil)
	if _, err := e.st.Pool.Exec(ctx, `UPDATE hosts SET last_heartbeat_at = now() - interval '5 minutes'`); err != nil {
		t.Fatal(err)
	}
	e.rec.Once(ctx)
	if s := e.scalar(`SELECT h.status || ':' || v.status FROM vms v JOIN hosts h ON h.id = v.host_id WHERE v.id = $1`, vm2.ID); s != "unhealthy:failed" {
		t.Fatalf("host:vm = %s", s)
	}
	// Agent kembali: VM failed masuk daftar destroy, host aktif lagi.
	var hb map[string][]string
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{vm2.ID}}, 200, &hb)
	if len(hb["destroy"]) != 1 || hb["destroy"][0] != vm2.ID || e.scalar(`SELECT status FROM hosts`) != "active" {
		t.Fatalf("destroy = %v", hb["destroy"])
	}
}

// rtStub adalah hypervisor tiruan untuk menguji kontrak HTTP agent <-> controller.
type rtStub struct {
	exits map[string]chan struct{}
	jit   map[string]string
	mu    chan struct{} // mutex sederhana
}

func (r *rtStub) lock()                         { r.mu <- struct{}{} }
func (r *rtStub) unlock()                       { <-r.mu }
func (r *rtStub) Prepare(context.Context) error { return nil }
func (r *rtStub) Start(_ context.Context, s agent.Spec) error {
	r.lock()
	defer r.unlock()
	r.exits[s.ID] = make(chan struct{})
	return nil
}
func (r *rtStub) ServeJIT(_ context.Context, id, cfg string) error {
	r.lock()
	defer r.unlock()
	r.jit[id] = cfg
	return nil
}
func (r *rtStub) Exited(id string) <-chan struct{} {
	r.lock()
	defer r.unlock()
	return r.exits[id]
}
func (r *rtStub) Dial(context.Context, string, int) (net.Conn, error) {
	a, b := net.Pipe()
	go func() { _, _ = io.Copy(b, b) }()
	return a, nil
}

func (r *rtStub) Destroy(string) error              { return nil }
func (r *rtStub) Sleep(string) error                { return nil }
func (*rtStub) Disk(string) (string, string, error) { return "", "", errors.New("tidak ada") }
func (*rtStub) Restore(agent.Spec, string) (string, error) {
	return "", errors.New("tidak ada")
}
func (r *rtStub) Asleep() []string { return nil }

// Agent asli (internal/agent, HTTPClient) melawan controller asli (API + Postgres).
func TestRealAgentAgainstController(t *testing.T) {
	e := setup(t)
	rt := &rtStub{exits: map[string]chan struct{}{}, jit: map[string]string{}, mu: make(chan struct{}, 1)}
	m := &agent.Manager{
		Ctrl: agent.NewHTTPClient(e.srv.URL, e.token), RT: rt,
		Log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Total: agent.Capacity{VCPU: 8, MemoryMiB: 16384, DiskGiB: 200}, HeartbeatEvery: 50 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()

	e.hook("", "queued", 51, 900, true, "")
	var vmID string
	deadline := time.Now().Add(5 * time.Second)
	for vmID == "" || e.scalar(`SELECT status FROM vms WHERE id = $1`, vmID) != "ready" {
		if time.Now().After(deadline) {
			t.Fatalf("VM tidak mencapai ready (vm=%q)", vmID)
		}
		time.Sleep(20 * time.Millisecond)
		if vmID == "" {
			_ = e.st.Pool.QueryRow(context.Background(), `SELECT id FROM vms LIMIT 1`).Scan(&vmID)
		}
	}
	rt.lock()
	got := rt.jit[vmID]
	rt.unlock()
	if got != "jit-for-"+vmID {
		t.Fatalf("JIT yang sampai ke VM = %q", got)
	}
	e.hook("", "in_progress", 51, 900, true, vmID)
	e.hook("", "completed", 51, 900, true, vmID)
	// Heartbeat berikutnya membawa perintah destroy; agent menghancurkan lalu melapor.
	deadline = time.Now().Add(5 * time.Second)
	for e.scalar(`SELECT status FROM vms WHERE id = $1`, vmID) != "destroyed" {
		if time.Now().After(deadline) {
			t.Fatalf("VM tidak dihancurkan, status %s", e.scalar(`SELECT status FROM vms WHERE id = $1`, vmID))
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
}

// TestAdminReads menguji query yang dipakai CLI, /metrics, dan dashboard.
func TestAdminReads(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.hook("", "queued", 41, 801, true, "")
	vm := e.claim()
	e.call("POST", "/agent/v1/vms/"+vm.ID+"/status", e.token, map[string]string{"status": "booting"}, 204, nil)

	o, err := e.st.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if o.HostsByStatus["active"] != 1 || o.VMsByStatus["booting"] != 1 || o.CapacityVCPU != 32 || o.UsedVCPU != 2 || o.JobsByStatus24h["queued"] != 1 {
		t.Fatalf("overview = %+v", o)
	}
	jobs, err := e.st.RecentJobs(ctx, 10, 77)
	if err != nil || len(jobs) != 1 || jobs[0].Repo != "acme/app" || jobs[0].VMID != vm.ID || jobs[0].Host != "host-1" {
		t.Fatalf("jobs = %+v, %v", jobs, err)
	}
	if jobs, _ := e.st.RecentJobs(ctx, 10, 999); len(jobs) != 0 {
		t.Fatalf("filter tenant tidak jalan: %+v", jobs)
	}
	j, vms, err := e.st.JobDetail(ctx, 41)
	if err != nil || j.Label != "sky-runner-small" || len(vms) != 1 || vms[0].ID != vm.ID {
		t.Fatalf("detail = %+v %+v %v", j, vms, err)
	}
	if load, err := e.st.Load(ctx); err != nil || len(load) < 48 || load[0].VCPU != 0 || load[len(load)-1].VCPU != 2 {
		t.Fatalf("load = %+v, %v", load, err)
	}
	if _, _, err := e.st.JobDetail(ctx, 4242); err == nil {
		t.Fatal("job tidak ada harus error")
	}

	four, yes := 4, true
	if err := e.st.UpdateTenant(ctx, 77, store.TenantUpdate{MaxParallel: &four, AllowForkJobs: &yes}); err != nil {
		t.Fatal(err)
	}
	neg := -1
	if err := e.st.UpdateTenant(ctx, 77, store.TenantUpdate{MaxParallel: &neg}); err == nil {
		t.Fatal("nilai negatif harus ditolak")
	}
	if err := e.st.UpdateTenant(ctx, 12345, store.TenantUpdate{MaxParallel: &four}); err == nil {
		t.Fatal("tenant tidak ada harus error")
	}
	ts, err := e.st.Tenants(ctx)
	if err != nil || len(ts) != 1 || ts[0].MaxParallel != 4 || !ts[0].AllowForkJobs || ts[0].ActiveVMs != 1 || ts[0].JobsToday != 1 {
		t.Fatalf("tenants = %+v, %v", ts, err)
	}

	hosts, err := e.st.Hosts(ctx)
	if err != nil || len(hosts) != 1 || hosts[0].ActiveVMs != 1 {
		t.Fatalf("hosts = %+v, %v", hosts, err)
	}
	if err := e.st.RevokeHost(ctx, "host-1"); err != nil {
		t.Fatal(err)
	}
	if err := e.st.RevokeHost(ctx, "tidak-ada"); err == nil {
		t.Fatal("host tidak ada harus error")
	}
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{}}, 401, nil)
	if s := e.scalar(`SELECT status FROM vms WHERE id = $1`, vm.ID); s != "failed" {
		t.Fatalf("vm setelah revoke = %s", s)
	}
	// Job belum mulai dan VM-nya hilang: request kembali ke antrean.
	e.rec.Once(ctx)
	if s := e.scalar(`SELECT status FROM vm_requests WHERE job_id = 41`); s != "pending" {
		t.Fatalf("request setelah revoke = %s", s)
	}
}

// TestArtifacts: installer mengunduh sky-agent dengan join token (tanpa memakainya
// habis) atau token host; nama di luar allowlist ditolak. Agent menanyakan versi
// base image lewat /agent/v1/base-image.
func TestArtifacts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	dir := t.TempDir()
	agentBin := dir + "/sky-agent"
	if err := os.WriteFile(agentBin, []byte("ELF-palsu"), 0o755); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	api := &agentapi.API{Store: e.st, JIT: e.gh, Log: log, Artifacts: &agentapi.Artifacts{AgentBinary: agentBin},
		Base: agentapi.BaseImage{Version: "v1.2.3", URL: "https://example.invalid/v1.2.3"}}
	api.Register(mux, func(h http.Handler) http.Handler { return h })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	get := func(path, tok string) (int, string, http.Header) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header
	}

	join, err := e.st.CreateJoinToken(ctx, time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, _ := get("/agent/v1/artifacts", ""); code != 401 {
		t.Fatalf("tanpa token = %d", code)
	}
	if code, _, _ := get("/agent/v1/artifacts", "srj_palsu"); code != 401 {
		t.Fatalf("join token palsu = %d", code)
	}
	code, body, _ := get("/agent/v1/artifacts", join)
	if code != 200 || !strings.Contains(body, `"name":"sky-agent"`) || strings.Contains(body, "rootfs") {
		t.Fatalf("manifest = %d %s", code, body)
	}
	code, body, h := get("/agent/v1/artifacts/sky-agent", join)
	sum := sha256.Sum256([]byte("ELF-palsu"))
	if code != 200 || body != "ELF-palsu" || h.Get("X-Sky-SHA256") != hex.EncodeToString(sum[:]) {
		t.Fatalf("unduh = %d %q %v", code, body, h)
	}
	if ok, _ := e.st.JoinTokenValid(ctx, join); !ok {
		t.Fatal("unduhan tidak boleh memakai habis join token")
	}
	if code, _, _ := get("/agent/v1/artifacts/sky-agent", e.token); code != 200 {
		t.Fatalf("token host = %d", code)
	}
	for _, bad := range []string{"vmlinux", "rootfs.ext4", "..%2Fetc%2Fpasswd", "credentials.json"} {
		if code, _, _ := get("/agent/v1/artifacts/"+bad, e.token); code != 404 {
			t.Fatalf("%s = %d, mau 404", bad, code)
		}
	}
	// Versi base image hanya untuk host terdaftar.
	req, _ := http.NewRequest("POST", srv.URL+"/agent/v1/base-image", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+e.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"version":"v1.2.3"`) {
		t.Fatalf("base-image = %d %s", resp.StatusCode, b)
	}
	if code, _, _ := get("/agent/v1/base-image", join); code != 405 && code != 401 {
		t.Fatalf("base-image dengan join token = %d", code)
	}

	// Join token yang sudah dipakai register tidak berlaku lagi untuk unduhan.
	e.call("POST", "/agent/v1/register", "", map[string]any{"join_token": join,
		"host": map[string]any{"name": "host-3", "vcpu_total": 4, "memory_mib_total": 4096, "disk_gib_total": 50}}, 201, nil)
	if code, _, _ := get("/agent/v1/artifacts", join); code != 401 {
		t.Fatalf("join token terpakai = %d", code)
	}
}

// Modal "Tambah host" di konsol menanyakan status join token sampai agent online.
func TestJoinTokenStatus(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	state := func(id string) store.JoinStatus {
		t.Helper()
		s, err := e.st.JoinTokenStatus(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	join, err := e.st.CreateJoinToken(ctx, time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	id := store.JoinTokenID(join)
	if s := state(id); s.State != "waiting" {
		t.Fatalf("sebelum dipasang: %+v", s)
	}
	var reg struct {
		HostID    string `json:"host_id"`
		HostToken string `json:"host_token"`
	}
	e.call("POST", "/agent/v1/register", "", map[string]any{"join_token": join,
		"host": map[string]any{"name": "host-baru", "vcpu_total": 4, "memory_mib_total": 4096, "disk_gib_total": 50}}, 201, &reg)
	if s := state(id); s.State != "registered" || s.HostName != "host-baru" {
		t.Fatalf("setelah register (base image belum siap): %+v", s)
	}
	e.call("POST", "/agent/v1/heartbeat", reg.HostToken, map[string]any{"vms": []string{}}, 200, nil)
	if s := state(id); s.State != "online" {
		t.Fatalf("setelah heartbeat pertama: %+v", s)
	}
	if err := e.st.RevokeHost(ctx, state(id).HostID); err != nil {
		t.Fatal(err)
	}
	if s := state(id); s.State != "revoked" {
		t.Fatalf("setelah dicabut: %+v", s)
	}

	old, _ := e.st.CreateJoinToken(ctx, time.Hour, "")
	if _, err := e.st.Pool.Exec(ctx, `UPDATE host_join_tokens SET expires_at = now() - interval '1 second' WHERE token_hash = decode($1, 'hex')`, store.JoinTokenID(old)); err != nil {
		t.Fatal(err)
	}
	if s := state(store.JoinTokenID(old)); s.State != "expired" {
		t.Fatalf("kedaluwarsa: %+v", s)
	}
	for _, bad := range []string{"", "zz", strings.Repeat("0", 64)} {
		if _, err := e.st.JoinTokenStatus(ctx, bad); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}

// addHost mendaftarkan host kedua dengan kapasitas yang sama seperti host-1 dan
// mengembalikan token-nya.
func (e *env) addHost(name string) string {
	e.t.Helper()
	join, err := e.st.CreateJoinToken(context.Background(), time.Hour, "")
	if err != nil {
		e.t.Fatal(err)
	}
	var reg struct {
		HostToken string `json:"host_token"`
	}
	e.call("POST", "/agent/v1/register", "", map[string]any{"join_token": join,
		"host": map[string]any{"name": name, "vcpu_total": 32, "memory_mib_total": 65536, "disk_gib_total": 500}}, 201, &reg)
	e.pickImage()
	return reg.HostToken
}

// pickImage: host baru tidak menerima job sampai admin memilih image untuknya.
func (e *env) pickImage() {
	e.t.Helper()
	if _, err := e.st.Pool.Exec(context.Background(), `UPDATE hosts SET images = '{linux-x64}'`); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) openQuota() {
	e.t.Helper()
	if _, err := e.st.Pool.Exec(context.Background(), `UPDATE tenants SET limits = '{"max_parallel":{"enabled":false},"max_jobs_per_day":{"enabled":false},"max_minutes_per_day":{"enabled":false}}'`); err != nil {
		e.t.Fatal(err)
	}
}

// Banyak VM di satu host selama muat; controller menolak yang melebihi kapasitas
// terdaftar walau agent mengaku masih punya ruang.
func TestManyVMsPerHostUntilFull(t *testing.T) {
	e := setup(t)
	e.hook("", "queued", 1000, 1, true, "")
	e.openQuota()
	for i := int64(1); i < 20; i++ { // label small = 2 vCPU / 4 GiB: host 32 vCPU / 64 GiB muat 16
		e.hook("", "queued", 1000+i, 1, true, "")
	}
	got := 0
	for e.claim() != nil {
		got++
		if got > 20 {
			t.Fatal("claim tidak berhenti")
		}
	}
	if got != 16 {
		t.Fatalf("VM di satu host = %d, mau 16 (32 vCPU / 2 vCPU)", got)
	}
	if s := e.scalar(`SELECT count(DISTINCT host_id)::text FROM vms`); s != "1" {
		t.Fatalf("host = %s", s)
	}
	// Satu VM selesai (destroyed) membebaskan ruang untuk request berikutnya.
	var id string
	if err := e.st.Pool.QueryRow(context.Background(), `SELECT id FROM vms LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.call("POST", "/agent/v1/vms/"+id+"/status", e.token, map[string]string{"status": "failed", "reason": "uji"}, 204, nil)
	if e.claim() != nil {
		t.Fatal("VM failed belum destroyed masih memakai kapasitas host")
	}
	e.call("POST", "/agent/v1/vms/"+id+"/status", e.token, map[string]string{"status": "destroyed"}, 204, nil)
	if e.claim() == nil {
		t.Fatal("ruang yang dibebaskan harus bisa dipakai lagi")
	}
}

// Dua job yang pas menghabiskan RAM dan disk host berjalan bersamaan. Disk kurang 10 GiB
// (cadangan lama 20 dari 50 GiB kosong) atau RAM kurang sedikit membuat yang kedua menunggu.
func TestTwoVMsThatExactlyFit(t *testing.T) {
	for _, tc := range []struct{ mem, disk, want int }{{10240, 40, 2}, {10240, 30, 1}, {9912, 40, 1}} {
		e := setup(t)
		ctx := context.Background()
		if _, err := e.st.Pool.Exec(ctx, `UPDATE hosts SET vcpu_total = 30, memory_mib_total = $1, disk_gib_total = $2`, tc.mem, tc.disk); err != nil {
			t.Fatal(err)
		}
		e.hook("", "queued", 3000, 1, true, "")
		e.openQuota()
		e.hook("", "queued", 3001, 1, true, "")
		if _, err := e.st.Pool.Exec(ctx, `UPDATE vm_requests SET vcpu = 15, memory_mib = 5120, disk_gib = 20`); err != nil {
			t.Fatal(err)
		}
		got := 0
		for got < 3 && e.claim() != nil {
			got++
		}
		if got != tc.want {
			t.Errorf("RAM %d MiB, disk %d GiB: %d VM, mau %d", tc.mem, tc.disk, got, tc.want)
		}
		hosts, err := e.st.Hosts(ctx)
		if err != nil || hosts[0].UsedDiskGiB != 20*tc.want {
			t.Errorf("disk terpakai: %+v %v", hosts, err)
		}
	}
}

// Host yang lebih lengang mendapat request baru lebih dulu; host yang sibuk mengalah
// hanya selama request masih muda, sehingga antrean tidak pernah macet.
func TestPlacementPrefersLeastLoadedHost(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	host2 := e.addHost("host-2")
	e.hook("", "queued", 2000, 1, true, "")
	e.openQuota()

	// Sama-sama kosong: siapa pun yang datang lebih dulu boleh.
	if e.claim() == nil {
		t.Fatal("host-1 (sama lengang) harus mendapat request pertama")
	}
	// Sekarang host-1 lebih terisi; request baru milik host-2.
	e.hook("", "queued", 2001, 1, true, "")
	if e.claim() != nil {
		t.Fatal("host-1 yang lebih sibuk harus mengalah selama ada host lebih lengang")
	}
	if vm := e.claimAs(host2); vm == nil {
		t.Fatal("host-2 yang lengang harus mendapat request")
	}
	if s := e.scalar(`SELECT string_agg(h.name, ',' ORDER BY h.name) FROM vms v JOIN hosts h ON h.id = v.host_id`); s != "host-1,host-2" {
		t.Fatalf("sebaran VM = %s", s)
	}

	// Host lengang mati (tanpa heartbeat): host sibuk tidak perlu mengalah.
	e.hook("", "queued", 2002, 1, true, "")
	if _, err := e.st.Pool.Exec(ctx, `UPDATE hosts SET last_heartbeat_at = now() - interval '5 minutes' WHERE name = 'host-2'`); err != nil {
		t.Fatal(err)
	}
	if e.claim() == nil {
		t.Fatal("host lain tanpa heartbeat tidak boleh menahan request")
	}

	// Request yang sudah tua tidak lagi ditahan, walau host lain lebih lengang.
	if _, err := e.st.Pool.Exec(ctx, `UPDATE hosts SET last_heartbeat_at = now() WHERE name = 'host-2'`); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 2003, 1, true, "")
	if e.claim() != nil {
		t.Fatal("request muda harus ditahan untuk host-2 yang lebih lengang")
	}
	if _, err := e.st.Pool.Exec(ctx, `UPDATE vm_requests SET created_at = now() - interval '1 minute' WHERE status = 'pending'`); err != nil {
		t.Fatal(err)
	}
	if e.claim() == nil {
		t.Fatal("request yang sudah tua harus bisa diambil host mana pun yang muat")
	}
}

func TestDrainingHostGetsNoWork(t *testing.T) {
	e := setup(t)
	e.hook("", "queued", 3000, 1, true, "")
	if _, err := e.st.Pool.Exec(context.Background(), `UPDATE hosts SET status = 'draining'`); err != nil {
		t.Fatal(err)
	}
	if e.claim() != nil {
		t.Fatal("host draining tidak boleh menerima pekerjaan baru")
	}
	if _, err := e.st.Pool.Exec(context.Background(), `UPDATE hosts SET status = 'active'`); err != nil {
		t.Fatal(err)
	}
	if e.claim() == nil {
		t.Fatal("host aktif harus menerima pekerjaan")
	}

	// Lewat API admin yang sama dengan CLI `sky-runner hosts drain|undrain`.
	ctx := context.Background()
	e.hook("", "queued", 3001, 1, true, "")
	if err := e.st.SetHostDraining(ctx, "host-1", true); err != nil {
		t.Fatal(err)
	}
	if e.claim() != nil || e.scalar(`SELECT status FROM hosts`) != "draining" {
		t.Fatal("drain harus menghentikan claim")
	}
	// Heartbeat tidak boleh membatalkan drain.
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{}}, 200, nil)
	if e.scalar(`SELECT status FROM hosts`) != "draining" {
		t.Fatal("heartbeat menghapus status draining")
	}
	if err := e.st.SetHostDraining(ctx, "host-1", false); err != nil || e.claim() == nil {
		t.Fatalf("undrain: %v", err)
	}
	if err := e.st.SetHostDraining(ctx, "tidak-ada", true); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("host tidak ada: %v", err)
	}
}

func TestHeartbeatUpdatesSpecsAndGoodbye(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{}, "host": map[string]any{
		"vcpu_total": 12, "memory_mib_total": 24576, "disk_gib_total": 300, "info": map[string]any{"cpu_model": "Xeon", "kvm": true}}}, 200, nil)
	hosts, err := e.st.Hosts(ctx)
	if err != nil || len(hosts) != 1 || hosts[0].VCPU != 12 || hosts[0].MemoryMiB != 24576 || hosts[0].DiskGiB != 300 ||
		!strings.Contains(string(hosts[0].Info), "Xeon") || hosts[0].Status != "active" {
		t.Fatalf("spesifikasi tidak ikut heartbeat: %+v, %v", hosts, err)
	}
	// Heartbeat lama tanpa laporan tidak boleh menimpa angka yang ada.
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{}}, 200, nil)
	if hosts, _ = e.st.Hosts(ctx); hosts[0].VCPU != 12 {
		t.Fatalf("heartbeat tanpa laporan menimpa spesifikasi: %+v", hosts)
	}
	e.call("POST", "/agent/v1/goodbye", e.token, nil, 204, nil)
	if hosts, _ = e.st.Hosts(ctx); hosts[0].Status != "unhealthy" {
		t.Fatalf("setelah goodbye status = %q, mau unhealthy", hosts[0].Status)
	}
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{}}, 200, nil)
	if hosts, _ = e.st.Hosts(ctx); hosts[0].Status != "active" {
		t.Fatalf("agent yang kembali harus aktif lagi: %q", hosts[0].Status)
	}
}

func TestSpecAndRepoLimits(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.hook("", "queued", 91, 600, true, "") // membuat tenant 77
	e.openQuota()

	// Batas spesifikasi per tenant: label small (2 vCPU) melebihi max_vcpu = 1.
	if err := e.st.UpdateTenant(ctx, 77, store.TenantUpdate{Limits: map[string]store.LimitOverride{"max_vcpu": {Mode: "custom", Value: 1}}}); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 92, 600, true, "")
	if s := e.scalar(`SELECT status || ':' || reject_reason FROM jobs WHERE id = 92`); !strings.HasPrefix(s, "rejected:ukuran VM") {
		t.Fatalf("job 92 = %s", s)
	}
	// Dimatikan: job diterima lagi.
	if err := e.st.UpdateTenant(ctx, 77, store.TenantUpdate{Limits: map[string]store.LimitOverride{"max_vcpu": {Mode: "off"}}}); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 93, 600, true, "")
	if s := e.scalar(`SELECT status FROM jobs WHERE id = 93`); s == "rejected" {
		t.Fatal("limit dimatikan, job tidak boleh ditolak")
	}

	// Repo hanya yang dipilih.
	if err := e.st.SetTenantRepos(ctx, 77, "selected", []string{"acme/lain"}); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 94, 600, true, "")
	if s := e.scalar(`SELECT status || ':' || reject_reason FROM jobs WHERE id = 94`); !strings.HasPrefix(s, "rejected:repo ini belum") {
		t.Fatalf("job 94 = %s", s)
	}
	if err := e.st.SetTenantRepos(ctx, 77, "selected", []string{"acme/app"}); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 95, 600, true, "")
	if s := e.scalar(`SELECT status FROM jobs WHERE id = 95`); s == "rejected" {
		t.Fatal("repo dipilih, job tidak boleh ditolak")
	}
}

func TestDeregister(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.call("POST", "/agent/v1/deregister", e.token, nil, 204, nil)
	if hosts, _ := e.st.Hosts(ctx); len(hosts) != 1 || hosts[0].Status != "revoked" {
		t.Fatalf("host harus dicabut: %+v", hosts)
	}
	// Token langsung mati.
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{}}, 401, nil)
}

func TestHostStats(t *testing.T) {
	e := setup(t)
	e.hook("", "queued", 71, 600, true, "")
	e.claim()
	var st struct {
		Name   string             `json:"name"`
		Active []map[string]any   `json:"active"`
		Used   struct{ VCPU int } `json:"used"`
		Total  struct{ VMs int }  `json:"total"`
	}
	e.call("POST", "/agent/v1/stats", e.token, nil, 200, &st)
	if st.Name == "" || len(st.Active) != 1 || st.Used.VCPU == 0 || st.Total.VMs != 1 {
		t.Fatalf("stats = %+v", st)
	}
}

// Laporan agent dijumlahkan per menit; yang tidak masuk akal diabaikan tanpa menggagalkan heartbeat.
func TestHostUsage(t *testing.T) {
	e, ctx := setup(t), context.Background()
	beat := func(usage map[string]any) {
		e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"vms": []string{},
			"host": map[string]any{"vcpu_total": 8, "memory_mib_total": 16384, "disk_gib_total": 200, "info": map[string]any{"usage": usage}}}, 200, nil)
	}
	id := e.scalar(`SELECT id FROM hosts`)
	beat(nil)
	beat(map[string]any{"sec": 10, "cpu": 101, "mem": 1, "disk": 1})
	beat(map[string]any{"sec": 10, "cpu": 1, "mem": 1, "disk": 1, "rx": uint64(1) << 63})
	if u, err := e.st.HostUsage(ctx, id, "1h"); err != nil || u.Now != nil || u.RxTotal != 0 || len(u.Points) != 60 || u.Points[59].CPU != nil {
		t.Fatalf("%+v %v", u, err)
	}
	beat(map[string]any{"sec": 10, "cpu": 20, "mem": 50, "disk": 40, "read": 1000, "write": 0, "rx": 3000, "tx": 100})
	beat(map[string]any{"sec": 30, "cpu": 40, "mem": 60, "disk": 40, "read": 3000, "write": 400, "rx": 1000, "tx": 100})
	// Dua baris berarti menitnya berganti di antara dua laporan; angkanya tidak bisa dipastikan.
	if e.scalar(`SELECT count(*)::text FROM host_usage`) == "1" {
		u, err := e.st.HostUsage(ctx, id, "24h")
		if err != nil || u.Now == nil || *u.Now.CPU != 30 || *u.Now.Mem != 55 || *u.Now.Read != 100 || *u.Now.Write != 10 || u.RxTotal != 4000 || u.TxTotal != 200 || len(u.Points) != 96 {
			t.Fatalf("%+v %v", u, err)
		}
	}
	if _, err := e.st.HostUsage(ctx, "h-tidak-ada", "1h"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := e.st.HostUsage(ctx, id, "1y"); !errors.Is(err, store.ErrInvalidValue) {
		t.Fatal(err)
	}
	e.sql(`UPDATE host_usage SET t = t - interval '9 days'`)
	if err := e.st.Housekeeping(ctx); err != nil || e.scalar(`SELECT count(*)::text FROM host_usage`) != "0" {
		t.Fatal("data lama tidak dibersihkan", err)
	}
}

func TestNotifications(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	count := func(kind string) string {
		return e.scalar(`SELECT count(*)::text FROM notifications WHERE kind = $1`, kind)
	}
	e.hook("", "queued", 81, 600, true, "") // tenant 77 lahir
	e.openQuota()

	// Job gagal -> satu notifikasi untuk pemilik tenant, tidak berlipat saat webhook diulang.
	e.concl = "failure"
	e.hook("", "queued", 82, 600, true, "")
	e.hook("", "completed", 82, 600, true, "")
	e.hook("", "completed", 82, 600, true, "")
	if n := count("job_failed"); n != "1" {
		t.Fatalf("job_failed = %s, mau 1", n)
	}
	e.concl = ""

	// Job ditolak oleh batas spesifikasi.
	if err := e.st.UpdateTenant(ctx, 77, store.TenantUpdate{Limits: map[string]store.LimitOverride{"max_vcpu": {Mode: "custom", Value: 1}}}); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 83, 600, true, "")
	if n := count("job_rejected"); n != "1" {
		t.Fatalf("job_rejected = %s, mau 1", n)
	}

	// Kuota harian hampir habis (>= 80%): sekali per hari walau job terus datang.
	if err := e.st.UpdateTenant(ctx, 77, store.TenantUpdate{Limits: map[string]store.LimitOverride{
		"max_vcpu": {Mode: "off"}, "max_jobs_per_day": {Mode: "custom", Value: 5}}}); err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i < 3; i++ { // sudah ada beberapa job hari ini; batas 5 -> segera >= 80%
		e.hook("", "queued", 90+i, 600, true, "")
	}
	if n := count("quota_low"); n != "1" {
		t.Fatalf("quota_low = %s, mau 1", n)
	}

	// Host mati -> notifikasi admin sekali.
	e.scalar(`UPDATE hosts SET last_heartbeat_at = now() - interval '1 hour' RETURNING id`)
	if _, err := e.st.MarkUnhealthyHosts(ctx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if n := count("host_down"); n != "1" {
		t.Fatalf("host_down = %s, mau 1", n)
	}
	// Admin melihatnya; pemilik tenant tidak, dan sebaliknya.
	var uid int64
	if err := e.st.Pool.QueryRow(ctx, `INSERT INTO users (username, password_hash, role) VALUES ('a@x.co', 'x', 'admin') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	np, err := e.st.Notifications(ctx, uid, "admin", 1)
	if err != nil || np.Unread != 0 { // notif_seen_at = waktu pembuatan akun; yang lama tidak dihitung
		t.Fatalf("unread = %+v %v", np, err)
	}
	for _, it := range np.Items {
		if it.Kind != "host_down" {
			t.Fatalf("admin tidak boleh melihat notifikasi tenant: %+v", it)
		}
	}
}

// Nama dari konsol menang atas nama mesin; host dicabut tidak menahan namanya
// dan bisa dihapus, tetapi host aktif tidak.
func TestHostNameFromTokenAndDelete(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.st.CreateJoinToken(ctx, time.Hour, "Nama Salah!"); !errors.Is(err, store.ErrInvalidValue) {
		t.Fatalf("nama tak valid: %v", err)
	}
	reg := func(token, machineName string, want int) string {
		var out struct {
			HostID string `json:"host_id"`
		}
		var dst any
		if want == 201 {
			dst = &out
		}
		e.call("POST", "/agent/v1/register", "", map[string]any{"join_token": token,
			"host": map[string]any{"name": machineName, "vcpu_total": 4, "memory_mib_total": 8192, "disk_gib_total": 50}}, want, dst)
		return out.HostID
	}
	tok, err := e.st.CreateJoinToken(ctx, time.Hour, "kvm-sg-09")
	if err != nil {
		t.Fatal(err)
	}
	id := reg(tok, "debian-vm", 201)
	if got := e.scalar(`SELECT name FROM hosts WHERE id = $1`, id); got != "kvm-sg-09" {
		t.Fatalf("nama host = %q, mau kvm-sg-09", got)
	}
	if err := e.st.DeleteHost(ctx, id); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("hapus host aktif: %v", err)
	}
	if err := e.st.RevokeHost(ctx, id); err != nil {
		t.Fatal(err)
	}
	tok2, _ := e.st.CreateJoinToken(ctx, time.Hour, "kvm-sg-09")
	id2 := reg(tok2, "debian-vm", 201) // nama yang sama boleh dipakai lagi setelah dicabut
	if err := e.st.DeleteHost(ctx, id); err != nil {
		t.Fatalf("hapus host dicabut: %v", err)
	}
	if got := e.scalar(`SELECT count(*) FROM hosts WHERE id = $1`, id); got != "0" {
		t.Fatalf("host masih ada: %s", got)
	}
	tok3, _ := e.st.CreateJoinToken(ctx, time.Hour, "kvm-sg-09")
	reg(tok3, "x", 409) // masih dipakai host aktif id2
	_ = id2
}

// Tenant milik admin tidak kena limit; milik user biasa tetap.
func TestAdminTenantUnlimited(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.hook("", "queued", 5000, 1, true, "")
	var inst int64
	if err := e.st.Pool.QueryRow(ctx, `SELECT installation_id FROM tenants LIMIT 1`).Scan(&inst); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Pool.Exec(ctx, `UPDATE tenants SET limits = '{"max_jobs_per_day":{"enabled":true,"value":1},"max_parallel":{"enabled":true,"value":1}}'`); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 5001, 1, true, "")
	if got := e.scalar(`SELECT status FROM jobs WHERE id = 5001`); got != "rejected" {
		t.Fatalf("user biasa lewat limit: %s", got)
	}
	if _, err := e.st.Pool.Exec(ctx, `WITH u AS (INSERT INTO users (username, role, password_hash) VALUES ('boss@test.local', 'admin', 'x') RETURNING id)
		INSERT INTO user_installations (user_id, installation_id) SELECT id, $1 FROM u`, inst); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 5002, 1, true, "")
	if got := e.scalar(`SELECT status FROM jobs WHERE id = 5002`); got == "rejected" {
		t.Fatal("tenant admin ditolak limit")
	}
	rows, err := e.st.Tenants(ctx)
	if err != nil || len(rows) == 0 || !rows[0].Unlimited || rows[0].MaxJobs != 0 {
		t.Fatalf("tenant admin: %+v %v", rows, err)
	}
}

// Label nonaktif: job user biasa ditolak, job dari tenant milik admin tetap dilayani.
func TestOffLabelOnlyForAdminTenant(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if err := e.st.SeedLabels(ctx, e.lh.Get().Sizes()); err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpdateLabel(ctx, "sky-runner-small", store.LabelRow{Name: "sky-runner-small", VCPU: 2, MemoryMiB: 4096, DiskGiB: 20}); err != nil {
		t.Fatal(err)
	}
	set, err := e.st.LabelSet(ctx) // sama seperti konsol setelah label diubah
	if err != nil {
		t.Fatal(err)
	}
	e.lh.Set(set)

	e.hook("", "queued", 6000, 1, true, "") // hook memakai sky-runner-small
	if got := e.scalar(`SELECT status || ':' || coalesce(reject_reason, '') FROM jobs WHERE id = 6000`); got != "rejected:label sedang dinonaktifkan admin: sky-runner-small" {
		t.Fatalf("user biasa memakai label nonaktif: %s", got)
	}
	if n := e.scalar(`SELECT count(*)::text FROM vm_requests WHERE job_id = 6000`); n != "0" {
		t.Fatalf("job ditolak tetap membuat vm_request: %s", n)
	}

	if _, err := e.st.Pool.Exec(ctx, `WITH u AS (INSERT INTO users (username, role, password_hash) VALUES ('boss@test.local', 'admin', 'x') RETURNING id)
		INSERT INTO user_installations (user_id, installation_id) SELECT id, 77 FROM u`); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 6001, 1, true, "")
	if got := e.scalar(`SELECT status FROM jobs WHERE id = 6001`); got != "queued" {
		t.Fatalf("tenant admin ditolak label nonaktif: %s", got)
	}
	if got := e.scalar(`SELECT label || ':' || vcpu FROM vm_requests WHERE job_id = 6001`); got != "sky-runner-small:2" {
		t.Fatalf("vm_request tenant admin: %s", got)
	}
}

// Upgrade dari konsol: job baru ditahan, agent diberi tahu lewat heartbeat, dan permintaan
// selesai saat versinya berubah atau agent melaporkan hasil.
func TestHostUpgrade(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	beat := func(version string) bool {
		t.Helper()
		var out struct{ Upgrade bool }
		e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"agent_version": version, "vms": []string{}}, 200, &out)
		return out.Upgrade
	}
	host := func() store.HostRow {
		t.Helper()
		hs, err := e.st.Hosts(ctx)
		if err != nil || len(hs) != 1 {
			t.Fatalf("hosts = %+v, %v", hs, err)
		}
		return hs[0]
	}
	id := host().ID

	beat("v0.4.6")
	if err := e.st.SetHostUpgrade(ctx, id, true); !errors.Is(err, store.ErrConflict) || host().CanUpgrade {
		t.Fatalf("agent lama harus ditolak: %v", err)
	}
	if beat("v0.5.0") {
		t.Fatal("upgrade diminta tanpa permintaan")
	}
	if err := e.st.SetHostUpgrade(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	e.hook("", "queued", 4000, 1, true, "")
	if h := host(); !h.Upgrading || !h.CanUpgrade || e.claim() != nil || !beat("v0.5.0") {
		t.Fatalf("host yang menunggu upgrade: %+v", h)
	}
	e.call("POST", "/agent/v1/upgrade-result", e.token, map[string]string{"error": "unduhan putus"}, 204, nil)
	if h := host(); h.Upgrading || h.UpgradeError != "unduhan putus" || beat("v0.5.0") || e.claim() == nil {
		t.Fatalf("setelah gagal: %+v", h)
	}
	if err := e.st.SetHostUpgrade(ctx, id, true); err != nil || !beat("v0.5.0") || beat("v0.5.1") {
		t.Fatalf("versi baru harus menyelesaikan permintaan: %v", err)
	}
	if h := host(); h.Upgrading || h.UpgradeError != "" {
		t.Fatalf("setelah berhasil: %+v", h)
	}
	if err := e.st.SetHostUpgrade(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetHostUpgrade(ctx, id, false); err != nil || beat("v0.5.1") {
		t.Fatalf("batal: %v", err)
	}
	if err := e.st.HostGoodbye(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetHostUpgrade(ctx, id, true); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("host terputus harus ditolak: %v", err)
	}
}

// Job hanya dikirim ke host yang dipilih untuk image-nya dan sudah mengunduhnya.
func TestHostImages(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id := e.scalar(`SELECT id FROM hosts`)
	row := func() map[string]store.HostImage {
		t.Helper()
		hs, err := e.st.Hosts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]store.HostImage{}
		for _, i := range hs[0].Images {
			out[i.ID] = i
		}
		return out
	}
	info := func(version, arch string) {
		t.Helper()
		e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"agent_version": version, "vms": []string{},
			"host": map[string]any{"vcpu_total": 32, "memory_mib_total": 65536, "disk_gib_total": 500, "info": map[string]any{"arch": arch}}}, 200, nil)
	}
	// report mengirim laporan agent dan mengembalikan image yang diminta controller.
	report := func(have ...map[string]any) string {
		t.Helper()
		if have == nil {
			have = []map[string]any{}
		}
		var out struct{ Wanted []string }
		e.call("POST", "/agent/v1/images", e.token, map[string]any{"images": have}, 200, &out)
		return strings.Join(out.Wanted, ",")
	}
	img := func(id, version string) map[string]any { return map[string]any{"id": id, "version": version} }

	// Agent lama tidak melapor: hanya x64 yang bisa dipilih.
	info("v0.4.6", "amd64")
	if err := e.st.SetHostImages(ctx, id, []string{"linux-arm64"}); !errors.Is(err, store.ErrConflict) || row()["linux-arm64"].Blocked == "" {
		t.Fatalf("agent lama harus ditolak: %v", err)
	}
	info("v0.5.0", "amd64")
	if w := report(); w != "linux-x64" {
		t.Fatalf("wanted = %q", w)
	}
	if err := e.st.SetHostImages(ctx, id, []string{"windows"}); !errors.Is(err, store.ErrInvalidValue) {
		t.Fatalf("image tak dikenal: %v", err)
	}
	if err := e.st.SetHostImages(ctx, id, []string{"linux-arm64"}); err != nil {
		t.Fatal(err)
	}
	if r := row(); !r["linux-arm64"].Emulated || !r["linux-arm64"].Selected || r["linux-x64"].Selected {
		t.Fatalf("host x86 = %+v", r)
	}
	if w := report(img("linux-x64", "v1")); w != "linux-arm64" {
		t.Fatalf("wanted = %q", w)
	}

	e.hook("", "queued", 5001, 1, true, "")
	if vm := e.claim(); vm != nil {
		t.Fatal("job x64 tidak boleh ke host yang hanya dipilih untuk arm")
	}
	if _, err := e.st.Pool.Exec(ctx, `UPDATE vm_requests SET image = 'linux-arm64'`); err != nil {
		t.Fatal(err)
	}
	if vm := e.claim(); vm != nil {
		t.Fatal("image belum terunduh: job harus menunggu")
	}
	// Host lain yang lebih lengang tetapi tidak bisa menjalankan image ini tidak membuat host ini mengalah.
	other := e.addHost("host-x64")
	if _, err := e.st.Pool.Exec(ctx, `UPDATE hosts SET images = '{linux-arm64}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	report(img("linux-arm64", "v1"))
	if vm := e.claimAs(other); vm != nil {
		t.Fatal("host x64 mengambil job arm")
	}
	if vm := e.claim(); vm == nil || vm.Image != "linux-arm64" {
		t.Fatalf("claim = %+v", vm)
	}

	// Host ARM: x64 tidak bisa dipilih.
	info("v0.5.0", "arm64")
	if err := e.st.SetHostImages(ctx, id, []string{"linux-x64"}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("x64 di host ARM: %v", err)
	}
	if r := row()["linux-arm64"]; r.Emulated || r.Blocked != "" {
		t.Fatalf("host ARM = %+v", r)
	}
}
