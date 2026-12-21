package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeCtrl meniru controller di memori.
type fakeCtrl struct {
	mu       sync.Mutex
	jobs     []Job
	reports  map[string][]string
	destroy  []string // dikirim sekali pada heartbeat berikutnya
	jitCalls int
}

func (f *fakeCtrl) Heartbeat(_ context.Context, _ string, _ []string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.destroy
	f.destroy = nil
	return d, nil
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
func (f *fakeCtrl) Report(_ context.Context, id, status, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports[id] = append(f.reports[id], status)
	return nil
}
func (f *fakeCtrl) JITConfig(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jitCalls++
	return "jit-" + id, nil
}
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
	failStart string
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
	r.exits[s.ID] = make(chan struct{})
	r.mu.Unlock()
	return nil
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
