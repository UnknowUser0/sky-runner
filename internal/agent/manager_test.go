package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeCtrl meniru controller di memori.
type fakeCtrl struct {
	mu       sync.Mutex
	jobs     []Job
	reports  map[string][]string
	destroy  []string          // dikirim sekali pada heartbeat berikutnya
	sleep    []string          // sama
	reasons  map[string]string // alasan laporan terakhir
	alive    []string          // isi heartbeat terakhir
	asleep   []string
	jitCalls int
	upgrade  bool
	results  []string
}

func (f *fakeCtrl) Goodbye(context.Context) error { return nil }

func (f *fakeCtrl) Heartbeat(_ context.Context, _ string, vms, asleep []string, _ *Report) (Orders, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alive, f.asleep = vms, asleep
	o := Orders{Destroy: f.destroy, Sleep: f.sleep, Upgrade: f.upgrade}
	f.destroy, f.sleep = nil, nil
	return o, nil
}
func (f *fakeCtrl) UpgradeResult(_ context.Context, failure string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upgrade = false
	f.results = append(f.results, failure)
	return nil
}
func (f *fakeCtrl) Claim(ctx context.Context, free Capacity, _ int) (*Job, error) {
	f.mu.Lock()
	if len(f.jobs) > 0 && f.jobs[0].VCPU <= free.VCPU {
		j := f.jobs[0]
		f.jobs = f.jobs[1:]
		f.mu.Unlock()
		return &j, nil
	}
	f.mu.Unlock()
	sleep(ctx, 5*time.Millisecond) // long-poll singkat
	return nil, nil
}
func (f *fakeCtrl) Report(_ context.Context, id, status, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reasons == nil {
		f.reasons = map[string]string{}
	}
	f.reasons[id] = reason
	f.reports[id] = append(f.reports[id], status)
	return nil
}
func (f *fakeCtrl) JITConfig(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jitCalls++
	return "jit-" + id, nil
}
func (f *fakeCtrl) UploadURL(context.Context, string, string) (string, error)   { return "", nil }
func (f *fakeCtrl) DownloadURL(context.Context, string, string) (string, error) { return "", nil }
func (f *fakeCtrl) SaveBackup(context.Context, string, Backup) error            { return nil }
func (f *fakeCtrl) BackupFailed(context.Context, string, string) error          { return nil }
func (f *fakeCtrl) RestoreInfo(context.Context, string) (Backup, error)         { return Backup{}, nil }
func (f *fakeCtrl) statuses(id string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reports[id])
}

// fakeRT meniru hypervisor: VM "berjalan" sampai test menutup exit-nya.
type fakeRT struct {
	mu        sync.Mutex
	exits     map[string]chan struct{}
	served    map[string]string
	destroyed []string
	asleep    []string
	failStart string
	slowSleep chan struct{} // bila ada, Sleep menunggu sampai ditutup
	dials     int
}

func newFakeRT() *fakeRT {
	return &fakeRT{exits: map[string]chan struct{}{}, served: map[string]string{}}
}
func (r *fakeRT) Prepare(context.Context) error { return nil }
func (r *fakeRT) Start(_ context.Context, s Spec) error {
	if s.ID == r.failStart {
		return errors.New("kvm meledak")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if s.Resume != slices.Contains(r.asleep, s.ID) {
		return errors.New("resume tidak sesuai isi disk")
	}
	r.asleep = slices.DeleteFunc(r.asleep, func(id string) bool { return id == s.ID })
	r.exits[s.ID] = make(chan struct{})
	return nil
}
func (r *fakeRT) Sleep(id string) error {
	r.mu.Lock()
	wait := r.slowSleep
	r.mu.Unlock()
	if wait != nil {
		<-wait
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.Contains(r.asleep, id) {
		r.asleep = append(r.asleep, id)
	}
	return nil
}
func (r *fakeRT) Disk(string) (string, string, error)  { return "", "", errors.New("tidak ada") }
func (r *fakeRT) Restore(Spec, string) (string, error) { return "", errors.New("tidak ada") }
func (r *fakeRT) Asleep() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.asleep)
}
func (r *fakeRT) ServeJIT(_ context.Context, id, cfg string) error {
	r.mu.Lock()
	r.served[id] = cfg
	r.mu.Unlock()
	return nil
}
func (r *fakeRT) Exited(id string) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exits[id]
}
func (r *fakeRT) Destroy(id string) error {
	r.mu.Lock()
	r.destroyed = append(r.destroyed, id)
	r.mu.Unlock()
	return nil
}

// Dial: guest belum siap pada dua percobaan pertama, lalu menjawab ping.
func (r *fakeRT) Dial(_ context.Context, id string, _ int) (net.Conn, error) {
	r.mu.Lock()
	r.dials++
	n := r.dials
	r.mu.Unlock()
	if n < 3 || id == "sb-macet" {
		return nil, errors.New("belum siap")
	}
	a, b := net.Pipe()
	go func() { _, _ = io.Copy(b, b) }()
	return a, nil
}

// Sandbox tidak meminta kredensial GitHub, dan baru dilaporkan siap setelah guest menjawab.
func TestManagerSandbox(t *testing.T) {
	box := func(id string) Job {
		return Job{ID: id, Kind: "sandbox", VCPU: 1, MemoryMiB: 2048, DiskGiB: 10, TimeoutMinutes: 1440}
	}
	ctrl := &fakeCtrl{reports: map[string][]string{}, jobs: []Job{box("sb-a"), box("sb-macet")}}
	rt := newFakeRT()
	m := &Manager{Ctrl: ctrl, RT: rt, Log: slog.New(slog.DiscardHandler), BootTimeout: time.Second,
		Total: Capacity{VCPU: 8, MemoryMiB: 16384, DiskGiB: 200}, HeartbeatEvery: 10 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	waitFor(t, "sandbox siap", func() bool { return slices.Contains(ctrl.statuses("sb-a"), "ready") })
	waitFor(t, "sandbox macet gagal", func() bool { return slices.Contains(ctrl.statuses("sb-macet"), "failed") })
	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	if ctrl.jitCalls != 0 || len(rt.served) != 0 {
		t.Fatal("sandbox tidak boleh meminta JIT config")
	}
}

// Sandbox tidur karena sebab apa pun selain perintah hapus; disknya tidak pernah ikut hilang.
func TestManagerSandboxSleep(t *testing.T) {
	box := func(id string, resume bool) Job {
		return Job{ID: id, Kind: "sandbox", VCPU: 1, MemoryMiB: 2048, DiskGiB: 10, TimeoutMinutes: 1440, Resume: resume}
	}
	ctrl := &fakeCtrl{reports: map[string][]string{}, jobs: []Job{box("sb-a", false), box("sb-b", false), box("sb-c", false)}}
	rt := newFakeRT()
	m := &Manager{Ctrl: ctrl, RT: rt, Log: slog.New(slog.DiscardHandler), BootTimeout: time.Second,
		Total: Capacity{VCPU: 8, MemoryMiB: 16384, DiskGiB: 200}, HeartbeatEvery: 5 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()
	last := func(id, want string, n int) {
		t.Helper()
		waitFor(t, id+" "+want, func() bool {
			s := ctrl.statuses(id)
			return len(s) == n && s[n-1] == want
		})
	}
	order := func(f func()) { ctrl.mu.Lock(); f(); ctrl.mu.Unlock() }
	for _, id := range []string{"sb-a", "sb-b", "sb-c"} {
		last(id, "ready", 2)
	}

	// Diminta tidur, lalu dibangunkan selagi proses tidurnya belum selesai.
	slow := make(chan struct{})
	rt.mu.Lock()
	rt.slowSleep = slow
	rt.mu.Unlock()
	order(func() { ctrl.sleep = []string{"sb-a"} })
	time.Sleep(30 * time.Millisecond)
	order(func() { ctrl.jobs = []Job{box("sb-a", true)} })
	time.Sleep(30 * time.Millisecond)
	if s := ctrl.statuses("sb-a"); len(s) != 2 {
		t.Fatalf("dibangunkan sebelum selesai tidur: %v", s)
	}
	rt.mu.Lock()
	rt.slowSleep = nil
	rt.mu.Unlock()
	close(slow)
	last("sb-a", "ready", 5) // booting ready sleeping booting ready
	if !slices.Contains(m.Running(), "sb-a") {
		t.Fatal("entri lama menghapus entri baru")
	}

	// Dimatikan dari dalam: tidur, dan terlapor di heartbeat.
	rt.exit("sb-b")
	last("sb-b", "sleeping", 3)
	waitFor(t, "sb-b terlapor tidur", func() bool {
		ctrl.mu.Lock()
		defer ctrl.mu.Unlock()
		return slices.Equal(ctrl.asleep, []string{"sb-b"}) && !slices.Contains(ctrl.alive, "sb-b")
	})

	// Gagal bangun: kembali tidur dengan sebabnya, bukan dihapus.
	rt.mu.Lock()
	rt.failStart = "sb-b"
	rt.mu.Unlock()
	order(func() { ctrl.jobs = []Job{box("sb-b", true)} })
	last("sb-b", "sleeping", 4)
	order(func() {
		if ctrl.reasons["sb-b"] == "" {
			t.Error("sebab gagal bangun tidak dilaporkan")
		}
	})

	order(func() { ctrl.destroy = []string{"sb-c"} })
	last("sb-c", "destroyed", 3)
	cancel()
	<-done
	last("sb-a", "sleeping", 6)
	if !slices.Equal(rt.destroyed, []string{"sb-c"}) {
		t.Fatalf("destroyed = %v", rt.destroyed)
	}
}

// Upgrade menunggu job, lalu menidurkan sandbox yang tersisa.
func TestManagerUpgradeSleepsSandboxes(t *testing.T) {
	ctrl := &fakeCtrl{reports: map[string][]string{}, jobs: []Job{
		{ID: "sr-1", VCPU: 1, MemoryMiB: 1024, DiskGiB: 5, TimeoutMinutes: 10},
		{ID: "sb-a", Kind: "sandbox", VCPU: 1, MemoryMiB: 1024, DiskGiB: 5, TimeoutMinutes: 10}}}
	rt := newFakeRT()
	var calls atomic.Int32
	m := &Manager{Ctrl: ctrl, RT: rt, Log: slog.New(slog.DiscardHandler), BootTimeout: time.Second,
		Total: Capacity{VCPU: 8, MemoryMiB: 8192, DiskGiB: 100}, HeartbeatEvery: 5 * time.Millisecond,
		Upgrade: func(context.Context) error { calls.Add(1); return errors.New("x") }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	waitFor(t, "keduanya siap", func() bool { return len(ctrl.statuses("sr-1")) == 2 && len(ctrl.statuses("sb-a")) == 2 })
	ctrl.mu.Lock()
	ctrl.upgrade = true
	ctrl.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	if s := ctrl.statuses("sb-a"); len(s) != 2 || calls.Load() != 0 {
		t.Fatalf("sandbox ditidurkan selagi job berjalan: %v", s)
	}
	rt.exit("sr-1")
	waitFor(t, "upgrade", func() bool { return calls.Load() > 0 })
	if s := ctrl.statuses("sb-a"); s[len(s)-1] != "sleeping" {
		t.Fatalf("%v", s)
	}
}

func (r *fakeRT) exit(id string) {
	r.mu.Lock()
	close(r.exits[id])
	r.mu.Unlock()
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout menunggu: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Beberapa VM berjalan bersamaan di satu host selama kapasitas cukup; request yang
// tidak muat menunggu sampai ada VM selesai, lalu langsung berjalan.
func TestManagerRunsManyVMsWhileCapacityAllows(t *testing.T) {
	job := func(id string, vcpu int) Job {
		return Job{ID: id, VCPU: vcpu, MemoryMiB: 1024 * vcpu, DiskGiB: 10 * vcpu, TimeoutMinutes: 60}
	}
	ctrl := &fakeCtrl{reports: map[string][]string{}, jobs: []Job{job("sr-a", 2), job("sr-b", 2), job("sr-c", 2), job("sr-d", 4)}}
	rt := newFakeRT()
	m := &Manager{Ctrl: ctrl, RT: rt, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Total: Capacity{VCPU: 8, MemoryMiB: 16384, DiskGiB: 200}, HeartbeatEvery: 10 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	running := func() []string { r := m.Running(); slices.Sort(r); return r }
	waitFor(t, "tiga VM bersamaan", func() bool { return slices.Equal(running(), []string{"sr-a", "sr-b", "sr-c"}) })
	if f := m.Free(); f.VCPU != 2 {
		t.Fatalf("sisa vCPU = %d, mau 2", f.VCPU)
	}
	time.Sleep(50 * time.Millisecond) // sr-d butuh 4 vCPU: tidak boleh jalan selagi sisa 2
	if len(ctrl.statuses("sr-d")) != 0 {
		t.Fatalf("sr-d berjalan padahal kapasitas tidak cukup: %v", ctrl.statuses("sr-d"))
	}
	rt.exit("sr-a")
	waitFor(t, "sr-d berjalan setelah sr-a selesai", func() bool { return slices.Contains(running(), "sr-d") })
}

// SKY_MAX_VMS membatasi VM bersamaan walau vCPU/RAM/disk masih lega.
func TestManagerHonorsMaxVMs(t *testing.T) {
	var jobs []Job
	for _, id := range []string{"sr-a", "sr-b", "sr-c"} {
		jobs = append(jobs, Job{ID: id, VCPU: 1, MemoryMiB: 1024, DiskGiB: 10, TimeoutMinutes: 60})
	}
	ctrl := &fakeCtrl{reports: map[string][]string{}, jobs: jobs}
	rt := newFakeRT()
	m := &Manager{Ctrl: ctrl, RT: rt, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), MaxVMs: 2,
		Total: Capacity{VCPU: 16, MemoryMiB: 65536, DiskGiB: 500}, HeartbeatEvery: 10 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "dua VM berjalan", func() bool { return len(m.Running()) == 2 })
	time.Sleep(50 * time.Millisecond)
	if n := len(m.Running()); n != 2 || len(ctrl.statuses("sr-c")) != 0 {
		t.Fatalf("MaxVMs dilanggar: running=%v sr-c=%v", m.Running(), ctrl.statuses("sr-c"))
	}
	rt.exit("sr-a")
	waitFor(t, "sr-c berjalan setelah ada slot", func() bool { return len(ctrl.statuses("sr-c")) > 0 })
}

func TestManagerLifecycle(t *testing.T) {
	ctrl := &fakeCtrl{reports: map[string][]string{}, jobs: []Job{
		{ID: "sr-ok", VCPU: 2, MemoryMiB: 4096, DiskGiB: 20, TimeoutMinutes: 60},
		{ID: "sr-bad", VCPU: 2, MemoryMiB: 4096, DiskGiB: 20, TimeoutMinutes: 60},
		{ID: "sr-killed", VCPU: 2, MemoryMiB: 4096, DiskGiB: 20, TimeoutMinutes: 60},
		{ID: "sr-toobig", VCPU: 64, MemoryMiB: 4096, DiskGiB: 20, TimeoutMinutes: 60},
	}}
	rt := newFakeRT()
	rt.failStart = "sr-bad"
	m := &Manager{Ctrl: ctrl, RT: rt, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Total: Capacity{VCPU: 8, MemoryMiB: 32768, DiskGiB: 200}, HeartbeatEvery: 10 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()

	// Jalur normal: booting -> JIT -> ready, lalu guest selesai sendiri.
	waitFor(t, "sr-ok ready", func() bool { return slices.Equal(ctrl.statuses("sr-ok"), []string{"booting", "ready"}) })
	rt.mu.Lock()
	served := rt.served["sr-ok"]
	rt.mu.Unlock()
	if served != "jit-sr-ok" {
		t.Fatalf("JIT tidak dikirim ke VM yang benar: %q", served)
	}
	// sr-ok dan sr-killed berjalan bersamaan: 8 - 2 - 2 vCPU tersisa.
	waitFor(t, "kapasitas terpakai", func() bool { return m.Free().VCPU == 4 })
	rt.exit("sr-ok")
	waitFor(t, "sr-ok destroyed", func() bool { return slices.Equal(ctrl.statuses("sr-ok"), []string{"booting", "ready", "destroyed"}) })

	// Start gagal: failed lalu destroyed, tanpa meminta JIT.
	waitFor(t, "sr-bad", func() bool { return slices.Equal(ctrl.statuses("sr-bad"), []string{"failed", "destroyed"}) })

	// Controller meminta destroy lewat heartbeat.
	waitFor(t, "sr-killed ready", func() bool { return len(ctrl.statuses("sr-killed")) == 2 })
	ctrl.mu.Lock()
	ctrl.destroy = []string{"sr-killed", "sr-yatim"}
	ctrl.mu.Unlock()
	waitFor(t, "sr-killed destroyed", func() bool { return slices.Contains(ctrl.statuses("sr-killed"), "destroyed") })
	waitFor(t, "sr-yatim dibersihkan", func() bool {
		rt.mu.Lock()
		defer rt.mu.Unlock()
		return slices.Contains(rt.destroyed, "sr-yatim")
	})

	// Job yang lebih besar dari host tidak pernah di-claim.
	if s := ctrl.statuses("sr-toobig"); len(s) != 0 {
		t.Fatalf("sr-toobig = %v", s)
	}
	ctrl.mu.Lock()
	jit := ctrl.jitCalls
	ctrl.mu.Unlock()
	if jit != 2 {
		t.Fatalf("JIT diminta %d kali, harus 2 (sr-ok, sr-killed)", jit)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run tidak berhenti")
	}
	if len(m.Running()) != 0 {
		t.Fatalf("masih ada VM: %v", m.Running())
	}
}

// Upgrade menunggu VM selesai, tidak mengambil job baru selama menunggu, lalu melaporkan kegagalan
// dan kembali menerima job.
func TestManagerUpgradeWaitsForVMs(t *testing.T) {
	ctrl := &fakeCtrl{reports: map[string][]string{}, jobs: []Job{{ID: "sr-1", VCPU: 2, MemoryMiB: 1024, DiskGiB: 5, TimeoutMinutes: 10}}}
	rt := newFakeRT()
	var calls atomic.Int32
	m := &Manager{Ctrl: ctrl, RT: rt, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Total: Capacity{VCPU: 8, MemoryMiB: 8192, DiskGiB: 100}, HeartbeatEvery: 5 * time.Millisecond,
		Upgrade: func(context.Context) error { calls.Add(1); return errors.New("unduhan putus") }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "VM pertama siap", func() bool { return slices.Contains(ctrl.statuses("sr-1"), "ready") })
	ctrl.mu.Lock()
	ctrl.upgrade = true
	ctrl.mu.Unlock()
	waitFor(t, "permintaan upgrade sampai", m.upgrade.Load)
	time.Sleep(30 * time.Millisecond) // claim yang sudah berjalan selesai dulu
	ctrl.mu.Lock()
	ctrl.jobs = []Job{{ID: "sr-2", VCPU: 2, MemoryMiB: 1024, DiskGiB: 5, TimeoutMinutes: 10}}
	ctrl.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 0 || len(ctrl.statuses("sr-2")) != 0 {
		t.Fatalf("upgrade %d kali dan sr-2 %v selagi VM berjalan", calls.Load(), ctrl.statuses("sr-2"))
	}
	rt.exit("sr-1")
	waitFor(t, "job berikutnya setelah upgrade gagal", func() bool { return slices.Contains(ctrl.statuses("sr-2"), "ready") })
	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	if calls.Load() < 1 || len(ctrl.results) < 1 || ctrl.results[0] != "unduhan putus" {
		t.Fatalf("upgrade %d kali, laporan %q", calls.Load(), ctrl.results)
	}
}
