package agentapi_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/UnknowUser0/sky-runner/internal/store"
)

// sandboxHost: host dengan agent dan image yang mendukung sandbox, plus satu pengguna.
func sandboxHost(t *testing.T, e *env, agentVersion, image string) (user int64) {
	t.Helper()
	e.beat(agentVersion)
	e.call("POST", "/agent/v1/images", e.token, map[string]any{"images": []map[string]any{{"id": "linux-x64", "version": image}}}, 200, nil)
	u, err := e.st.CreateUser(context.Background(), fmt.Sprintf("u%d@example.com", e.seq), "x", "user")
	if err != nil {
		t.Fatal(err)
	}
	e.seq++
	return u.ID
}

func (e *env) beat(version string, vms ...string) (destroy []string) {
	e.t.Helper()
	var out struct{ Destroy []string }
	e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"agent_version": version, "vms": append([]string{}, vms...)}, 200, &out)
	return out.Destroy
}

func (e *env) quota(vcpu, gib, disk, perUser int) {
	e.t.Helper()
	if err := e.st.SetSandboxSettings(context.Background(), store.SandboxSettings{VCPU: vcpu, MemoryMiB: gib << 10, DiskGiB: disk, PerUser: perUser, MaxHours: 24}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) sql(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.Pool.Exec(context.Background(), q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func TestSandboxQuota(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.6.0", "image-v0.6.0")
	if _, err := e.st.CreateSandbox(ctx, u, "a", "medium", 1); !errors.Is(err, store.ErrSandboxOff) {
		t.Fatalf("jatah 0 harus mematikan fitur: %v", err)
	}
	e.quota(4, 64, 400, 1)
	for _, bad := range []struct {
		name, size string
		h          int
	}{{"A", "medium", 1}, {"a b", "medium", 1}, {"", "medium", 1}, {"a", "medium", 0}, {"a", "medium", 25}, {"a", "medium", store.SandboxForever}} {
		if _, err := e.st.CreateSandbox(ctx, u, bad.name, bad.size, bad.h); !errors.Is(err, store.ErrInvalidValue) {
			t.Fatalf("%+v = %v", bad, err)
		}
	}
	if _, err := e.st.CreateSandbox(ctx, u, "a", "medium", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.CreateSandbox(ctx, u, "b", "medium", 1); !errors.Is(err, store.ErrSandboxLimit) {
		t.Fatalf("batas per pengguna: %v", err)
	}
	e.sql(`DELETE FROM sandboxes`)

	// 20 permintaan bersamaan untuk jatah 4 vCPU = tepat 2 sandbox sedang.
	e.quota(4, 64, 400, 100)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			_, err := e.st.CreateSandbox(ctx, u, fmt.Sprintf("s%d", i), "medium", 1)
			if err == nil {
				ok.Add(1)
			} else if !errors.Is(err, store.ErrSandboxQuota) {
				t.Errorf("mau ErrSandboxQuota, dapat %v", err)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 2 {
		t.Fatalf("sandbox dibuat = %d, mau 2", ok.Load())
	}
	if _, err := e.st.CreateSandbox(ctx, u, "s0", "small", 1); err == nil {
		t.Fatal("jatah penuh harus menolak")
	}
}

// Sandbox dan job berebut host yang sama pada saat yang sama: totalnya tidak pernah melewati host.
func TestSandboxAndJobsNeverOvercommit(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.6.0", "image-v0.6.0")
	e.quota(32, 64, 500, 100)
	e.hook("", "queued", 1000, 1, true, "")
	e.openQuota()
	for i := int64(1); i < 20; i++ {
		e.hook("", "queued", 1000+i, 1, true, "")
	}
	// Antrean menahan sandbox; di sini yang diuji hitungan ruangnya, jadi aturan itu dilewati.
	e.sql(`UPDATE vm_requests SET admitted = false`)
	host := e.scalar(`SELECT id FROM hosts`)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() { _, _ = e.st.CreateSandbox(ctx, u, fmt.Sprintf("s%d", i), "medium", 1) })
		wg.Go(func() {
			_ = e.st.Admit(ctx, int64(i+1))
			_, _ = e.st.Claim(ctx, host, store.Capacity{VCPU: 99, MemoryMiB: 1 << 20, DiskGiB: 9999})
		})
	}
	wg.Wait()
	if s := e.scalar(`SELECT (sum(vcpu) <= 32 AND sum(memory_mib) <= 65536 AND count(*) > 4)::text FROM machines`); s != "true" {
		t.Fatalf("melewati kapasitas: %s", e.scalar(`SELECT sum(vcpu) || ' vCPU, ' || sum(memory_mib) || ' MiB' FROM machines`))
	}
	c, err := e.st.Capacity(ctx)
	if err != nil || fmt.Sprint(c.Used.VCPU) != e.scalar(`SELECT sum(vcpu)::text FROM machines`) {
		t.Fatalf("kapasitas publik = %+v %v", c, err)
	}
}

func TestSandboxYieldsToQueue(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.6.0", "image-v0.6.0")
	e.quota(8, 64, 400, 5)
	e.hook("", "queued", 1, 1, true, "")
	if _, err := e.st.CreateSandbox(ctx, u, "a", "small", 1); !errors.Is(err, store.ErrSandboxBusy) {
		t.Fatalf("job yang menunggu harus didahulukan: %v", err)
	}
	// Job yang tertahan batas tenant-nya sendiri tidak memblokir sandbox orang lain.
	e.sql(`UPDATE tenants SET limits = '{"max_parallel":{"enabled":true,"value":1}}'`)
	if e.claim() == nil {
		t.Fatal("job pertama harus jalan")
	}
	e.hook("", "queued", 2, 2, true, "")
	if e.claim() != nil {
		t.Fatal("max_parallel tidak dihormati")
	}
	if _, err := e.st.CreateSandbox(ctx, u, "a", "small", 1); err != nil {
		t.Fatalf("job tertahan limit tidak boleh memblokir: %v", err)
	}
}

func TestSandboxLifecycle(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.6.0", "image-v0.6.0")
	other := sandboxHost(t, e, "v0.6.0", "image-v0.6.0")
	e.quota(16, 64, 400, 5)
	report := func(id, status string) {
		t.Helper()
		e.call("POST", "/agent/v1/vms/"+id+"/status", e.token, map[string]string{"status": status}, 204, nil)
	}
	status := func(id string) string { return e.scalar(`SELECT status FROM sandboxes WHERE id = $1`, id) }
	boot := func(name string) *store.Sandbox {
		t.Helper()
		b, err := e.st.CreateSandbox(ctx, u, name, "medium", 1)
		if err != nil {
			t.Fatal(err)
		}
		vm := e.claim()
		if vm == nil || vm.ID != b.ID || vm.Kind != "sandbox" || vm.VCPU != 2 || vm.MemoryMiB != 4096 || vm.DiskGiB != 20 || vm.Image != "linux-x64" {
			t.Fatalf("claim = %+v", vm)
		}
		if e.claim() != nil {
			t.Fatal("sandbox diserahkan dua kali")
		}
		report(b.ID, "booting")
		report(b.ID, "ready")
		return b
	}

	a := boot("a")
	if s := status(a.ID); s != "running" {
		t.Fatalf("status = %s", s)
	}
	if _, err := e.st.CreateSandbox(ctx, u, "a", "small", 1); !errors.Is(err, store.ErrSandboxName) {
		t.Fatalf("nama kembar: %v", err)
	}
	if d := e.beat("v0.6.0", a.ID); len(d) != 0 {
		t.Fatalf("heartbeat menghapus sandbox yang sehat: %v", d)
	}
	hs, err := e.st.HostStats(ctx, e.scalar(`SELECT id FROM hosts`))
	if err != nil || len(hs.Active) != 1 || hs.Used.VCPU != 2 || hs.Active[0].Label != "sandbox" {
		t.Fatalf("host stats = %+v %v", hs, err)
	}

	// Milik orang lain sama dengan tidak ada.
	if _, err := e.st.UserSandbox(ctx, other, a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	if err := e.st.StopSandbox(ctx, other, a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	if err := e.st.ExtendSandbox(ctx, other, a.ID, 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}

	// Perpanjangan berhenti di 24 jam sejak dibuat.
	if err := e.st.ExtendSandbox(ctx, u, a.ID, 24); err != nil {
		t.Fatal(err)
	}
	if s := e.scalar(`SELECT (expires_at = created_at + interval '24 hours')::text FROM sandboxes WHERE id = $1`, a.ID); s != "true" {
		t.Fatal("perpanjangan melewati 24 jam")
	}
	if err := e.st.ExtendSandbox(ctx, u, a.ID, 1); !errors.Is(err, store.ErrSandboxTime) {
		t.Fatal(err)
	}

	// Peringatan sekali, lalu berhenti saat waktunya habis.
	e.sql(`UPDATE sandboxes SET expires_at = now() + interval '5 minutes' WHERE id = $1`, a.ID)
	e.rec.Once(ctx)
	e.rec.Once(ctx)
	if n, err := e.st.Notifications(ctx, u, "user", 1); err != nil || n.Total != 1 || n.Items[0].Kind != "sandbox_expiring" {
		t.Fatalf("notifikasi = %+v %v", n, err)
	}
	if n, _ := e.st.Notifications(ctx, other, "user", 1); n.Total != 0 {
		t.Fatal("notifikasi bocor ke pengguna lain")
	}
	e.sql(`UPDATE sandboxes SET expires_at = now() - interval '1 second' WHERE id = $1`, a.ID)
	e.rec.Once(ctx)
	if d := e.beat("v0.6.0", a.ID); len(d) != 1 || d[0] != a.ID {
		t.Fatalf("destroy = %v", d)
	}
	report(a.ID, "destroyed")
	if s := status(a.ID); s != "destroyed" {
		t.Fatal(s)
	}

	// Akun dinonaktifkan.
	b := boot("b")
	if err := e.st.SetUserDisabled(ctx, u, true); err != nil {
		t.Fatal(err)
	}
	e.rec.Once(ctx)
	if s := status(b.ID); s != "stopping" {
		t.Fatalf("akun nonaktif: %s", s)
	}
	if err := e.st.SetUserDisabled(ctx, u, false); err != nil {
		t.Fatal(err)
	}
	e.beat("v0.6.0") // agent sudah membersihkannya
	if s := status(b.ID); s != "destroyed" {
		t.Fatal(s)
	}

	// Agent tidak pernah mengambilnya: tempatnya dilepas.
	c, err := e.st.CreateSandbox(ctx, u, "c", "small", 1)
	if err != nil {
		t.Fatal(err)
	}
	e.sql(`UPDATE sandboxes SET created_at = now() - interval '61 seconds' WHERE id = $1`, c.ID)
	e.rec.Once(ctx)
	if s := status(c.ID); s != "failed" {
		t.Fatal(s)
	}
	if e.claim() != nil {
		t.Fatal("sandbox gagal tidak boleh diserahkan")
	}
	e.beat("v0.6.0")

	// Host mati, lalu akun dihapus: baris tetap ada sampai VM-nya hilang.
	d := boot("d")
	e.sql(`UPDATE hosts SET last_heartbeat_at = now() - interval '5 minutes'`)
	e.rec.Once(ctx)
	if s := status(d.ID); s != "failed" {
		t.Fatal(s)
	}
	if err := e.st.DeleteUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if dl := e.beat("v0.6.0", d.ID); len(dl) != 1 {
		t.Fatalf("destroy = %v", dl)
	}
}

func TestSandboxHostSupport(t *testing.T) {
	for _, c := range []struct {
		agent, image string
		ok           bool
	}{{"v0.5.1", "image-v0.6.0", false}, {"v0.6.0", "image-v0.5.0", false}, {"v0.6.0", "", false}, {"v0.6.0", "image-v0.6.0", true}, {"v0.10.2", "image-v1.0.0", true}, {"dev", "dev", true}} {
		e := setup(t)
		u := sandboxHost(t, e, c.agent, c.image)
		e.quota(8, 64, 400, 5)
		_, err := e.st.CreateSandbox(context.Background(), u, "a", "small", 1)
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, store.ErrSandboxHost)) {
			t.Errorf("agent %s image %q: %v", c.agent, c.image, err)
		}
	}
	// Host yang menunggu upgrade tidak menerima sandbox baru.
	e := setup(t)
	u := sandboxHost(t, e, "v0.6.0", "image-v0.6.0")
	e.quota(8, 64, 400, 5)
	e.sql(`UPDATE hosts SET upgrade_requested_at = now()`)
	if _, err := e.st.CreateSandbox(context.Background(), u, "a", "small", 1); !errors.Is(err, store.ErrSandboxHost) {
		t.Fatal(err)
	}
	p, err := e.st.SandboxesPage(context.Background(), store.Query{Page: 1})
	if err != nil || p.Hosts != 1 || p.Ready != 0 || p.Total.VCPU != 32 || p.Settings.VCPU != 8 {
		t.Fatalf("%+v %v", p, err)
	}
}
