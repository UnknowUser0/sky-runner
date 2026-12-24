package agentapi_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/store"
)

func TestHostDisks(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	id := e.scalar(`SELECT id FROM hosts`)
	host := func() store.HostRow {
		t.Helper()
		hs, err := e.st.Hosts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return hs[0]
	}
	disk := func(path string, gib int, ready bool) map[string]any {
		return map[string]any{"path": path, "mount": path, "device": "/dev/x", "size_gib": gib, "free_gib": gib, "vm_gib": gib, "ready": ready}
	}
	beat := func(disks ...map[string]any) {
		t.Helper()
		info := map[string]any{"arch": "amd64"}
		if disks != nil {
			info["disks"] = disks
		}
		e.call("POST", "/agent/v1/heartbeat", e.token, map[string]any{"agent_version": "v0.8.0", "vms": []string{},
			"host": map[string]any{"vcpu_total": 32, "memory_mib_total": 65536, "disk_gib_total": 30, "info": info}}, 200, nil)
	}
	wanted := func() []string {
		t.Helper()
		var out struct{ Disks []string }
		e.call("POST", "/agent/v1/images", e.token, map[string]any{"images": []map[string]any{{"id": "linux-x64", "version": "image-v0.8.0"}}}, 200, &out)
		return out.Disks
	}
	diskOf := func(b *store.Sandbox) string { return e.scalar(`SELECT disk FROM sandboxes WHERE id = $1`, b.ID) }
	e.quota(32, 64, 1000, 20)

	// Agent lama: satu disk seperti biasa, dan pilihan disk ditolak.
	beat()
	if err := e.st.SetHostDisks(ctx, id, []string{""}); !errors.Is(err, store.ErrConflict) || len(host().Disks) != 0 {
		t.Fatalf("agent lama: %v %+v", err, host().Disks)
	}

	// Disk kedua hanya dipakai setelah dipilih, lalu setelah image-nya siap.
	bad := disk("/mnt/c", 500, false)
	bad["problem"] = "nodev"
	beat(disk("", 30, true), disk("/mnt/b", 30, false), bad)
	if h := host(); h.DiskGiB != 30 || len(h.Disks) != 3 || !h.Disks[0].Selected || h.Disks[1].Selected {
		t.Fatalf("awal: %d %+v", h.DiskGiB, h.Disks)
	}
	for _, p := range [][]string{{"", "/mnt/c"}, {"", "/etc"}} {
		if err := e.st.SetHostDisks(ctx, id, p); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("%v: %v", p, err)
		}
	}
	if err := e.st.SetHostDisks(ctx, id, nil); !errors.Is(err, store.ErrInvalidValue) {
		t.Fatalf("tanpa disk: %v", err)
	}
	if err := e.st.SetHostDisks(ctx, id, []string{"", "/mnt/b"}); err != nil {
		t.Fatal(err)
	}
	if h := host(); h.DiskGiB != 60 || !slices.Equal(wanted(), []string{"", "/mnt/b"}) {
		t.Fatalf("terpilih: %d %v", h.DiskGiB, wanted())
	}
	a, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "medium", 1) // 20 GiB
	if err != nil || diskOf(a) != "" {
		t.Fatalf("disk yang belum siap terpakai: %v", err)
	}
	if _, err := e.st.CreateSandbox(ctx, u, "b", "ubuntu", "medium", 1); !errors.Is(err, store.ErrSandboxBusy) {
		t.Fatalf("disk utama sisa 10 GiB: %v", err)
	}
	beat(disk("", 30, true), disk("/mnt/b", 30, true))
	b, err := e.st.CreateSandbox(ctx, u, "b", "ubuntu", "medium", 1)
	if err != nil || diskOf(b) != "/mnt/b" {
		t.Fatalf("disk kedua: %v", err)
	}

	// Sisa 10 + 10 GiB: jumlahnya 20, tetapi tidak ada satu disk pun yang memuat 20 GiB.
	if _, err := e.st.CreateSandbox(ctx, u, "c", "ubuntu", "medium", 1); !errors.Is(err, store.ErrSandboxBusy) {
		t.Fatalf("satu disk kelebihan muatan: %v", err)
	}
	e.hook("", "queued", 7001, 1, true, "")
	e.sql(`UPDATE vm_requests SET disk_gib = 20`)
	for range 2 { // dua sandbox yang sudah dipesan diserahkan lebih dulu, lengkap dengan disknya
		if vm := e.claim(); vm == nil || vm.Kind != "sandbox" || vm.Disk != e.scalar(`SELECT disk FROM sandboxes WHERE id = $1`, vm.ID) {
			t.Fatalf("claim sandbox = %+v", vm)
		}
	}
	if vm := e.claim(); vm != nil {
		t.Fatalf("job 20 GiB tidak muat di disk mana pun: %+v", vm)
	}
	e.sql(`UPDATE sandboxes SET status = 'destroyed' WHERE id = $1`, b.ID)
	if vm := e.claim(); vm == nil || vm.Disk != "/mnt/b" || e.scalar(`SELECT disk FROM vms WHERE id = $1`, vm.ID) != "/mnt/b" {
		t.Fatalf("job ke disk kedua: %+v", vm)
	}

	// Disk terlepas: tidak dihitung dan tidak dipakai, tetapi pilihannya tetap.
	beat(disk("", 30, true))
	if h := host(); h.DiskGiB != 30 || len(h.Disks) != 2 || !h.Disks[1].Missing || h.Disks[1].UsedGiB != 20 {
		t.Fatalf("terlepas: %d %+v", h.DiskGiB, h.Disks)
	}
	beat(disk("", 30, true), disk("/mnt/b", 30, true))
	if err := e.st.SetHostDisks(ctx, id, []string{"/mnt/b"}); err != nil || host().DiskGiB != 30 {
		t.Fatalf("tanpa disk utama: %v %d", err, host().DiskGiB)
	}
}

func TestSandboxSizes(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.8.0", "image-v0.8.0")
	e.sql(`INSERT INTO settings (key, value) VALUES ('sandbox', '{"vcpu":8,"memory_mib":65536,"disk_gib":400,"per_user":5,"max_hours":6}')`)
	c, err := e.st.SandboxSettings(ctx) // disimpan sebelum ukuran dan durasi bisa diatur
	if err != nil || len(c.Sizes) != 3 || !slices.Equal(c.HoursFor(false), []int{1, 4, 12, 24}) || c.SleepDays != 7 {
		t.Fatalf("%+v %v", c, err)
	}
	e.sql(`UPDATE settings SET value = '{"vcpu":8,"memory_mib":65536,"disk_gib":400,"per_user":5,"max_hours":6,"hours":[2,6]}' WHERE key = 'sandbox'`)
	if c, err = e.st.SandboxSettings(ctx); err != nil || !slices.Equal(c.HoursFor(false), []int{2, 6}) { // sebelum v0.8.0
		t.Fatalf("%+v %v", c, err)
	}
	size := func(name string, vcpu, mib, disk int, off bool) store.SandboxSize {
		return store.SandboxSize{Name: name, Capacity: store.Capacity{VCPU: vcpu, MemoryMiB: mib, DiskGiB: disk}, Off: off}
	}
	// medium dan large dihapus, dua ditambah.
	c.Sizes = []store.SandboxSize{size("small", 3, 1536, 15, false), size(" Uji beban ", 2, 1024, 10, true), size("Kecil sekali", 1, 512, 5, false)}
	c.Durations = []store.SandboxDuration{{Hours: 3}, {Hours: 9, Off: true}, {Hours: 2}}
	if err := e.st.SetSandboxSettings(ctx, c); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.st.SandboxSettings(ctx); !slices.Equal(got.HoursFor(false), []int{2, 3}) || !slices.Equal(got.HoursFor(true), []int{2, 3, 9}) || len(got.SizesFor(false)) != 2 || len(got.SizesFor(true)) != 3 {
		t.Fatalf("%+v", got)
	}
	if b, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "small", 2); err != nil || b.VCPU != 3 || b.MemoryMiB != 1536 || b.DiskGiB != 15 {
		t.Fatalf("%+v %v", b, err)
	}
	for _, gone := range []string{"large", "Uji beban"} { // dihapus, nonaktif
		if _, err := e.st.CreateSandbox(ctx, u, "b", "ubuntu", gone, 2); !errors.Is(err, store.ErrSandboxSize) {
			t.Fatalf("%s: %v", gone, err)
		}
	}
	if _, err := e.st.CreateSandbox(ctx, u, "b", "ubuntu", "small", 9); !errors.Is(err, store.ErrSandboxHours) {
		t.Fatal(err)
	}
	// Admin memakai ukuran nonaktif, dan boleh tidak pernah tidur.
	e.sql(`UPDATE users SET role = 'admin' WHERE id = $1`, u)
	b, err := e.st.CreateSandbox(ctx, u, "abadi", "ubuntu", "Uji beban", store.SandboxForever)
	if err != nil || b.Hours != nil {
		t.Fatalf("%+v %v", b, err)
	}
	e.sql(`UPDATE sandboxes SET claimed_at = now(), status = 'running', created_at = now() - interval '400 days' WHERE id = $1`, b.ID)
	if _, err := e.st.ReconcileSandboxes(ctx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if b, err = e.st.UserSandbox(ctx, u, b.ID); err != nil || b.Status != "running" {
		t.Fatalf("%+v %v", b, err)
	}
	e.sql(`UPDATE sandboxes SET claimed_at = NULL, status = 'provisioning' WHERE id = $1`, b.ID)
	e.sql(`UPDATE sandboxes SET claimed_at = now() WHERE id <> $1`, b.ID)
	if vm, err := e.st.Claim(ctx, e.scalar(`SELECT id FROM hosts`), store.Capacity{VCPU: 8, MemoryMiB: 65536, DiskGiB: 400}); err != nil || vm == nil || vm.ID != b.ID || vm.TimeoutMinutes < 365*24*60 {
		t.Fatalf("batas waktu di agent: %+v %v", vm, err)
	}
	for name, change := range map[string]func(*store.SandboxSettings){
		"tanpa ukuran":  func(c *store.SandboxSettings) { c.Sizes = []store.SandboxSize{} },
		"nama kembar":   func(c *store.SandboxSettings) { c.Sizes[1].Name = "SMALL" },
		"tanpa nama":    func(c *store.SandboxSettings) { c.Sizes[0].Name = " " },
		"vCPU nol":      func(c *store.SandboxSettings) { c.Sizes[0].VCPU = 0 },
		"tanpa durasi":  func(c *store.SandboxSettings) { c.Durations = []store.SandboxDuration{} },
		"durasi kembar": func(c *store.SandboxSettings) { c.Durations[0].Hours = c.Durations[1].Hours },
		"lewat 30 hari": func(c *store.SandboxSettings) { c.Durations[0].Hours = 721 },
		"nol jam":       func(c *store.SandboxSettings) { c.Durations[0].Hours = 0 },
		"disimpan lama": func(c *store.SandboxSettings) { c.SleepDays = 366 },
	} {
		c, _ := e.st.SandboxSettings(ctx)
		change(&c)
		if err := e.st.SetSandboxSettings(ctx, c); !errors.Is(err, store.ErrInvalidValue) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
