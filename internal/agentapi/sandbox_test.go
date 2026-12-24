package agentapi_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	if err := e.st.SetSandboxSettings(context.Background(), store.SandboxSettings{VCPU: vcpu, MemoryMiB: gib << 10, DiskGiB: disk, PerUser: perUser}); err != nil {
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
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	if _, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "medium", 1); !errors.Is(err, store.ErrSandboxOff) {
		t.Fatalf("jatah 0 harus mematikan fitur: %v", err)
	}
	e.quota(4, 64, 400, 1)
	for _, bad := range []struct {
		name, size string
		h          int
	}{{"A", "medium", 1}, {"a b", "medium", 1}, {"", "medium", 1}, {"a", "medium", 0}, {"a", "medium", store.SandboxForever}} {
		if _, err := e.st.CreateSandbox(ctx, u, bad.name, "ubuntu", bad.size, bad.h); !errors.Is(err, store.ErrInvalidValue) {
			t.Fatalf("%+v = %v", bad, err)
		}
	}
	if _, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "medium", 5); !errors.Is(err, store.ErrSandboxHours) {
		t.Fatalf("durasi di luar pilihan: %v", err)
	}
	if _, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "medium", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.CreateSandbox(ctx, u, "b", "ubuntu", "medium", 1); !errors.Is(err, store.ErrSandboxLimit) {
		t.Fatalf("batas per pengguna: %v", err)
	}
	e.sql(`DELETE FROM sandboxes`)

	// 20 permintaan bersamaan untuk jatah 4 vCPU = tepat 2 sandbox sedang.
	e.quota(4, 64, 400, 100)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			_, err := e.st.CreateSandbox(ctx, u, fmt.Sprintf("s%d", i), "ubuntu", "medium", 1)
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
	if _, err := e.st.CreateSandbox(ctx, u, "s0", "ubuntu", "small", 1); err == nil {
		t.Fatal("jatah penuh harus menolak")
	}
}

// Sandbox dan job berebut host yang sama pada saat yang sama: totalnya tidak pernah melewati host.
func TestSandboxAndJobsNeverOvercommit(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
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
		wg.Go(func() { _, _ = e.st.CreateSandbox(ctx, u, fmt.Sprintf("s%d", i), "ubuntu", "medium", 1) })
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
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	e.quota(8, 64, 400, 5)
	e.hook("", "queued", 1, 1, true, "")
	if _, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "small", 1); !errors.Is(err, store.ErrSandboxBusy) {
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
	if _, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "small", 1); err != nil {
		t.Fatalf("job tertahan limit tidak boleh memblokir: %v", err)
	}
}

func TestSandboxLifecycle(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	other := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	e.quota(16, 64, 400, 5)
	report := func(id, status string) {
		t.Helper()
		e.call("POST", "/agent/v1/vms/"+id+"/status", e.token, map[string]string{"status": status}, 204, nil)
	}
	status := func(id string) string { return e.scalar(`SELECT status FROM sandboxes WHERE id = $1`, id) }
	boot := func(name string) *store.Sandbox {
		t.Helper()
		b, err := e.st.CreateSandbox(ctx, u, name, "ubuntu", "medium", 1)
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
	if _, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "small", 1); !errors.Is(err, store.ErrSandboxName) {
		t.Fatalf("nama kembar: %v", err)
	}
	if d := e.beat("v0.8.0", a.ID); len(d) != 0 {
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

	if err := e.st.StopSandbox(ctx, u, a.ID); err != nil {
		t.Fatal(err)
	}
	if d := e.beat("v0.8.0", a.ID); len(d) != 1 || d[0] != a.ID {
		t.Fatalf("destroy = %v", d)
	}
	report(a.ID, "destroyed")
	if s := status(a.ID); s != "destroyed" {
		t.Fatal(s)
	}

	// Agent tidak pernah mengambilnya: tempatnya dilepas.
	c, err := e.st.CreateSandbox(ctx, u, "c", "ubuntu", "small", 1)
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
	e.beat("v0.8.0")

	// Host dicabut: disknya tidak terjangkau lagi.
	d := boot("d")
	if err := e.st.RevokeHost(ctx, e.scalar(`SELECT id FROM hosts`)); err != nil {
		t.Fatal(err)
	}
	if s := status(d.ID); s != "failed" {
		t.Fatal(s)
	}
}

// Tidur melepas vCPU dan RAM tetapi bukan disk, bangun di host yang sama, dan selamat dari agent atau
// host yang mati.
func TestSandboxSleep(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	e.quota(4, 8, 400, 5)
	report := func(id, status, reason string, code int) {
		t.Helper()
		e.call("POST", "/agent/v1/vms/"+id+"/status", e.token, map[string]string{"status": status, "reason": reason}, code, nil)
	}
	type beat struct{ Destroy, Sleep []string }
	hb := func(vms, asleep []string) (out beat) {
		t.Helper()
		e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"agent_version": "v0.8.0", "vms": append([]string{}, vms...), "asleep": asleep}, 200, &out)
		return out
	}
	get := func(id string) *store.Sandbox {
		t.Helper()
		b, err := e.st.UserSandbox(ctx, u, id)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	is := func(id, want string) {
		t.Helper()
		if b := get(id); b.Status != want {
			t.Fatalf("status = %s, mau %s", b.Status, want)
		}
	}
	up := func(id string, resume bool) {
		t.Helper()
		vm := e.claim()
		if vm == nil || vm.ID != id || vm.Resume != resume {
			t.Fatalf("claim = %+v", vm)
		}
		report(id, "booting", "", 204)
		report(id, "ready", "", 204)
		is(id, "running")
	}
	wake := func(id string) {
		t.Helper()
		if err := e.st.WakeSandbox(ctx, u, id); err != nil {
			t.Fatal(err)
		}
	}
	a, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "medium", 4)
	if err != nil {
		t.Fatal(err)
	}
	up(a.ID, false)
	if b := get(a.ID); *b.Hours != 4 || time.Until(*b.SleepAt) < 239*time.Minute {
		t.Fatalf("%+v", b)
	}

	// Terminal yang tersambung menunda tidur; tanpa itu ia ditidurkan.
	idle := `UPDATE sandboxes SET active_at = now() - interval '4 hours 1 second' WHERE id = $1`
	e.sql(idle, a.ID)
	if err := e.st.TouchSandbox(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	e.rec.Once(ctx)
	is(a.ID, "running")
	e.sql(idle, a.ID)
	e.sql(`UPDATE sandboxes SET ports = '[{"port":80,"url":"x"}]'`)
	e.rec.Once(ctx)
	is(a.ID, "suspending")
	if b := hb([]string{a.ID}, nil); len(b.Destroy) != 0 || len(b.Sleep) != 1 || b.Sleep[0] != a.ID {
		t.Fatalf("heartbeat = %+v", b)
	}
	report(a.ID, "sleeping", "", 204)
	if b := get(a.ID); b.Status != "sleeping" || len(b.Ports) != 0 || b.Waking || b.DeleteAt == nil || time.Until(*b.DeleteAt) < 167*time.Hour {
		t.Fatalf("%+v", b)
	}
	if s := e.scalar(`SELECT sum(vcpu) || ' ' || sum(memory_mib) || ' ' || sum(disk_gib) FROM machines`); s != "0 0 20" {
		t.Fatalf("pemakaian saat tidur = %s", s)
	}
	if b := hb(nil, []string{a.ID, "sb-asing"}); len(b.Destroy) != 1 || b.Destroy[0] != "sb-asing" {
		t.Fatalf("heartbeat = %+v", b)
	}
	if vm := e.claim(); vm != nil {
		t.Fatalf("bangun tanpa diminta: %+v", vm)
	}

	// Jatah penuh: menunggu, lalu bangun begitu ada tempat.
	b, err := e.st.CreateSandbox(ctx, u, "b", "ubuntu", "medium", 1)
	if err != nil {
		t.Fatal(err)
	}
	c, err := e.st.CreateSandbox(ctx, u, "c", "ubuntu", "medium", 1)
	if err != nil {
		t.Fatal(err)
	}
	up(b.ID, false)
	up(c.ID, false)
	wake(a.ID)
	if !get(a.ID).Waking || e.claim() != nil {
		t.Fatal("harus menunggu jatah")
	}
	if err := e.st.StopSandbox(ctx, u, c.ID); err != nil {
		t.Fatal(err)
	}
	report(c.ID, "destroyed", "", 204)
	host := e.scalar(`SELECT id FROM hosts`)
	if vm, err := e.st.Claim(ctx, host, store.Capacity{VCPU: 1, MemoryMiB: 1 << 20, DiskGiB: 999}); err != nil || vm != nil {
		t.Fatalf("host penuh: %+v %v", vm, err)
	}
	up(a.ID, true)

	// Gagal bangun: kembali tidur dengan sebabnya, dan tidak dicoba terus.
	report(a.ID, "sleeping", "", 204)
	wake(a.ID)
	if vm := e.claim(); vm == nil || !vm.Resume {
		t.Fatalf("%+v", vm)
	}
	report(a.ID, "sleeping", "boot: macet", 204)
	if b := get(a.ID); !b.WakeFail || b.Waking || e.claim() != nil {
		t.Fatalf("%+v", b)
	}
	wake(a.ID)
	if get(a.ID).WakeFail {
		t.Fatal("sebab lama masih tampil")
	}
	up(a.ID, true)

	// Agent dimulai ulang tanpa sempat melapor, lalu host mati: isinya tetap ada.
	e.sql(`UPDATE sandboxes SET claimed_at = now() - interval '5 minutes'`)
	hb([]string{b.ID}, []string{a.ID})
	is(a.ID, "sleeping")
	e.sql(`UPDATE hosts SET last_heartbeat_at = now() - interval '5 minutes'`)
	e.rec.Once(ctx)
	is(a.ID, "sleeping")
	is(b.ID, "sleeping")
	if x := hb([]string{b.ID}, []string{a.ID}); len(x.Destroy) != 0 || len(x.Sleep) != 1 { // ternyata hanya jaringannya yang putus
		t.Fatalf("heartbeat = %+v", x)
	}
	hb(nil, nil) // disknya terlepas sebentar
	is(b.ID, "sleeping")

	// Yang tidak pernah tidur bangun sendiri, kecuali akunnya nonaktif.
	e.sql(`UPDATE sandboxes SET idle_minutes = NULL, slept_at = now() - interval '1 minute' WHERE id = $1`, b.ID)
	if err := e.st.SetUserDisabled(ctx, u, true); err != nil {
		t.Fatal(err)
	}
	if e.claim() != nil {
		t.Fatal("akun nonaktif dibangunkan")
	}
	if err := e.st.SetUserDisabled(ctx, u, false); err != nil {
		t.Fatal(err)
	}
	up(b.ID, true)
	e.sql(`UPDATE sandboxes SET active_at = now() - interval '400 days' WHERE id = $1`, b.ID)
	e.rec.Once(ctx)
	is(b.ID, "running")
	if err := e.st.SetUserDisabled(ctx, u, true); err != nil {
		t.Fatal(err)
	}
	e.rec.Once(ctx)
	is(b.ID, "suspending")
	if err := e.st.SetUserDisabled(ctx, u, false); err != nil {
		t.Fatal(err)
	}

	// Terlalu lama tidur: diperingatkan sekali, lalu dihapus.
	e.sql(`UPDATE sandboxes SET slept_at = now() - interval '6 days 1 hour' WHERE id = $1`, a.ID)
	e.rec.Once(ctx)
	e.rec.Once(ctx)
	is(a.ID, "sleeping")
	if n, err := e.st.Notifications(ctx, u, "user", 1); err != nil || n.Total != 1 || n.Items[0].Kind != "sandbox_deleting" {
		t.Fatalf("notifikasi = %+v %v", n, err)
	}
	e.sql(`UPDATE sandboxes SET slept_at = now() - interval '7 days 1 hour' WHERE id = $1`, a.ID)
	e.rec.Once(ctx)
	is(a.ID, "stopping")
	if x := hb([]string{b.ID}, []string{a.ID}); len(x.Destroy) != 1 || x.Destroy[0] != a.ID {
		t.Fatalf("heartbeat = %+v", x)
	}
	hb([]string{b.ID}, nil)
	if s := e.scalar(`SELECT status FROM sandboxes WHERE id = $1`, a.ID); s != "destroyed" {
		t.Fatal(s)
	}
	report(b.ID, "sleeping", "", 204)
	if err := e.st.DeleteUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	e.rec.Once(ctx)
	if s := e.scalar(`SELECT status FROM sandboxes WHERE id = $1`, b.ID); s != "stopping" {
		t.Fatalf("akun dihapus: %s", s)
	}
}

// Agent lama belum bisa menidurkan: sandbox dari sebelum pembaruan berhenti pada waktunya semula.
func TestSandboxOldAgent(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	e.quota(4, 8, 400, 5)
	b, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "medium", 4)
	if err != nil {
		t.Fatal(err)
	}
	e.sql(`UPDATE hosts SET agent_version = 'v0.7.1'`)
	e.sql(`UPDATE sandboxes SET status = 'running', booted_at = now(), claimed_at = now(), active_at = now() - interval '235 minutes'`)
	e.rec.Once(ctx)
	if n, err := e.st.Notifications(ctx, u, "user", 1); err != nil || n.Total != 1 || n.Items[0].Kind != "sandbox_expiring" {
		t.Fatalf("notifikasi = %+v %v", n, err)
	}
	e.sql(`UPDATE sandboxes SET active_at = now() - interval '241 minutes'`)
	e.rec.Once(ctx)
	if d := e.beat("v0.7.1", b.ID); len(d) != 1 || d[0] != b.ID {
		t.Fatalf("destroy = %v", d)
	}
}

func TestSandboxHostSupport(t *testing.T) {
	for _, c := range []struct {
		agent, image string
		ok           bool
	}{{"v0.7.1", "image-v0.8.0", false}, {"v0.8.0", "image-v0.7.0", false}, {"v0.8.0", "", false}, {"v0.8.0", "image-v0.8.0", true}, {"v0.10.2", "image-v1.0.0", true}, {"dev", "dev", true}} {
		e := setup(t)
		u := sandboxHost(t, e, c.agent, c.image)
		e.quota(8, 64, 400, 5)
		_, err := e.st.CreateSandbox(context.Background(), u, "a", "ubuntu", "small", 1)
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, store.ErrSandboxHost)) {
			t.Errorf("agent %s image %q: %v", c.agent, c.image, err)
		}
	}
	// OS dipilih per sandbox, dan hanya host yang punya image-nya yang dipakai.
	func() {
		e, ctx := setup(t), context.Background()
		u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
		e.quota(8, 64, 400, 5)
		id := e.scalar(`SELECT id FROM hosts`)
		both := []string{"linux-x64", "debian-x64"}
		if err := e.st.SetHostImages(ctx, id, both); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("agent v0.8 belum mengenal Debian: %v", err)
		}
		ready := func(want bool) {
			t.Helper()
			l, err := e.st.SandboxOSes(ctx)
			if err != nil || len(l) != 2 || l[1] != (store.SandboxOS{ID: "debian", Ready: want}) {
				t.Fatalf("%+v %v", l, err)
			}
		}
		have := func(ids ...string) {
			l := []map[string]any{}
			for _, i := range ids {
				l = append(l, map[string]any{"id": i, "version": "image-v0.8.0"})
			}
			e.call("POST", "/agent/v1/images", e.token, map[string]any{"images": l}, 200, nil)
		}
		e.beat("v0.9.0") // laporan image dikosongkan saat agent berganti versi
		have("linux-x64")
		if err := e.st.SetHostImages(ctx, id, both); err != nil {
			t.Fatal(err)
		}
		ready(false)
		if _, err := e.st.CreateSandbox(ctx, u, "a", "debian", "small", 1); !errors.Is(err, store.ErrSandboxHost) {
			t.Fatal(err)
		}
		have(both...)
		ready(true)
		if _, err := e.st.CreateSandbox(ctx, u, "a", "windows", "small", 1); !errors.Is(err, store.ErrInvalidValue) {
			t.Fatal(err)
		}
		if b, err := e.st.CreateSandbox(ctx, u, "a", "debian", "small", 1); err != nil || b.Image != "debian-x64" {
			t.Fatalf("%+v %v", b, err)
		}
		if vm := e.claim(); vm == nil || vm.Image != "debian-x64" {
			t.Fatalf("%+v", vm)
		}
	}()
	// Host yang menunggu upgrade tidak menerima sandbox baru.
	e := setup(t)
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	e.quota(8, 64, 400, 5)
	e.sql(`UPDATE hosts SET upgrade_requested_at = now()`)
	if _, err := e.st.CreateSandbox(context.Background(), u, "a", "ubuntu", "small", 1); !errors.Is(err, store.ErrSandboxHost) {
		t.Fatal(err)
	}
	p, err := e.st.SandboxesPage(context.Background(), store.Query{Page: 1})
	if err != nil || p.Hosts != 1 || p.Ready != 0 || p.Total.VCPU != 32 || p.Settings.VCPU != 8 {
		t.Fatalf("%+v %v", p, err)
	}
}
