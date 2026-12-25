package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/images"
	"github.com/UnknowUser0/sky-runner/internal/relay"
)

// Spec adalah ukuran satu microVM.
type Spec struct {
	ID        string
	VCPU      int
	MemoryMiB int
	DiskGiB   int
	AllowFork bool // diteruskan ke guest lewat boot args
	Image     string
	Disk      string // titik mount disk VM, "" = disk utama
	Sandbox   bool   // terminal untuk pengguna konsol, bukan runner GitHub
	Resume    bool   // sandbox yang bangun: pakai disk yang disimpan Sleep
	Restore   bool   // disk itu belum ada di sini; dipulihkan dulu dari cadangan
}

// Runtime menjalankan microVM. Implementasi nyata: internal/vm (Firecracker + jailer).
type Runtime interface {
	// Prepare menyiapkan host (nftables, cgroup) dan membersihkan sisa VM lama.
	Prepare(ctx context.Context) error
	// Start membuat jaringan, disk, dan proses VM, lalu mem-boot-nya.
	Start(ctx context.Context, s Spec) error
	// ServeJIT menunggu guest mengambil JIT config lewat vsock (sekali saja).
	ServeJIT(ctx context.Context, id, config string) error
	// Dial menyambung ke port vsock di dalam sandbox.
	Dial(ctx context.Context, id string, port int) (net.Conn, error)
	// Exited ditutup saat proses VM berhenti (guest poweroff/reboot atau crash).
	Exited(id string) <-chan struct{}
	// Destroy menghapus proses, disk, jaringan, dan cgroup VM. Idempoten.
	Destroy(id string) error
	// Sleep mematikan sandbox dengan rapi dan melepas semuanya kecuali disknya. Idempoten.
	Sleep(id string) error
	// Asleep: sandbox yang hanya disknya tersimpan di host ini.
	Asleep() []string
	// Disk: berkas disk sandbox yang tidur dan versi base image asalnya.
	Disk(id string) (path, imageVersion string, err error)
	// Restore menyiapkan tempat sandbox dengan base image di imageDir, dan mengembalikan tempat menulis disknya.
	Restore(s Spec, imageDir string) (path string, err error)
}

// Sebab VM dihentikan. Sandbox yang berhenti karena sebab lain ditidurkan, bukan dihapus.
var (
	errDestroy = errors.New("diminta controller")
	errSleep   = errors.New("ditidurkan")
	errAgent   = errors.New("agent berhenti")
)

// Manager menjalankan loop claim dan heartbeat, dan satu goroutine per VM.
type Manager struct {
	Ctrl    Controller
	RT      Runtime
	Log     *slog.Logger
	Total   Capacity // kapasitas host untuk VM (sudah dikurangi cadangan host)
	Version string
	// Probe membaca kapasitas dan detail mesin saat ini (nil = tidak dilaporkan).
	// Dipanggil tiap heartbeat, jadi perubahan CPU/RAM host ikut terdeteksi tanpa restart.
	Probe func() (*Report, error)
	// Upgrade memasang versi agent dari controller; dipanggil saat diminta dan host kosong.
	// Biasanya tidak pernah kembali, karena service ini di-restart (nil = tidak didukung).
	Upgrade func(context.Context) error
	// Image menyediakan base image versi tertentu untuk sandbox yang dipulihkan, dan mengembalikan direktorinya.
	Image func(ctx context.Context, image string, want BaseImage) (dir string, err error)
	// Objects memindahkan potongan cadangan (nil = client bawaan).
	Objects *http.Client
	// MaxVMs membatasi jumlah VM bersamaan (0 = hanya dibatasi kapasitas). Harus sama
	// dengan jumlah slot runtime; tanpa ini claim bisa melebihi slot, Start gagal, dan
	// request kehilangan jatah percobaannya.
	MaxVMs int

	HeartbeatEvery time.Duration // default 10 detik
	BootTimeout    time.Duration // boot sampai guest mengambil JIT, default 5 menit
	// Grace di atas timeout job: idle timeout VM ready ditangani controller (10 menit).
	LifetimeGrace time.Duration // default 15 menit

	mu    sync.Mutex
	disks map[string]int
	vms   map[string]*vmState
	wg    sync.WaitGroup

	backup      *backupJob           // nil = tidak ada yang berjalan
	backupAfter map[string]time.Time // gagal: jangan dicoba sebelum ini

	upgrade atomic.Bool // diminta controller lewat heartbeat
}

type vmState struct {
	spec   Spec
	cancel context.CancelCauseFunc
	done   chan struct{} // ditutup setelah semua sumber dayanya dilepas
}

func (m *Manager) defaults() {
	if m.HeartbeatEvery == 0 {
		m.HeartbeatEvery = 10 * time.Second
	}
	if m.BootTimeout == 0 {
		m.BootTimeout = 5 * time.Minute
	}
	if m.LifetimeGrace == 0 {
		m.LifetimeGrace = 15 * time.Minute
	}
	m.mu.Lock()
	if m.vms == nil {
		m.vms = map[string]*vmState{}
	}
	m.backupAfter = map[string]time.Time{}
	if m.Objects == nil {
		m.Objects = &http.Client{Timeout: 30 * time.Minute}
	}
	m.mu.Unlock()
}

// Run berjalan sampai ctx selesai, lalu menidurkan semua sandbox dan menghancurkan VM job yang masih hidup.
func (m *Manager) Run(ctx context.Context) error {
	m.defaults()
	if err := m.RT.Prepare(ctx); err != nil {
		return err
	}
	go m.heartbeatLoop(ctx)
	m.claimLoop(ctx)

	m.mu.Lock()
	for _, v := range m.vms {
		v.cancel(errAgent)
	}
	m.mu.Unlock()
	m.wg.Wait()
	// VM sudah bersih; beri tahu controller supaya status host langsung berubah.
	gctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Ctrl.Goodbye(gctx); err != nil {
		m.Log.Warn("goodbye gagal", "err", err)
	}
	return nil
}

// Free adalah kapasitas tersisa setelah VM yang berjalan. Disk: sisa di disk yang paling lega, karena
// satu VM berada utuh di satu disk; controller yang menentukan disknya.
func (m *Manager) Free() Capacity {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.Total
	used := map[string]int{}
	for _, v := range m.vms {
		f.VCPU -= v.spec.VCPU
		f.MemoryMiB -= v.spec.MemoryMiB
		used[v.spec.Disk] += v.spec.DiskGiB
	}
	f.DiskGiB -= used[""]
	for d, gib := range m.disks {
		f.DiskGiB = max(f.DiskGiB, gib-used[d])
	}
	return f
}

// Running mengembalikan id VM yang dikelola agent ini.
func (m *Manager) Running() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.vms))
	for id := range m.vms {
		ids = append(ids, id)
	}
	return ids
}

func (m *Manager) claimLoop(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		// Di loop ini, supaya tidak ada claim yang sedang berjalan saat agent diganti.
		if m.Upgrade != nil && m.upgrade.Load() {
			if len(m.Running()) > 0 {
				m.sleepSandboxes()
				sleep(ctx, time.Second)
				continue
			}
			m.runUpgrade(ctx)
			continue
		}
		free := m.Free()
		if free.VCPU < 1 || free.MemoryMiB < 512 || (m.MaxVMs > 0 && len(m.Running()) >= m.MaxVMs) {
			sleep(ctx, 2*time.Second) // penuh: tunggu VM selesai
			continue
		}
		// Saat VM masih berjalan, kapasitas bisa lepas kapan saja; long-poll pendek
		// supaya request yang baru muat tidak menunggu sampai 25 detik.
		wait := 25
		if len(m.Running()) > 0 {
			wait = 5
		}
		job, err := m.Ctrl.Claim(ctx, free, wait)
		if err != nil {
			if ctx.Err() == nil {
				m.Log.Warn("claim gagal", "err", err, "retry_in", backoff)
				sleep(ctx, backoff)
				backoff = min(backoff*2, 30*time.Second)
			}
			continue
		}
		backoff = time.Second
		if job != nil {
			m.start(ctx, *job)
		}
	}
}

// sleepSandboxes dipanggil sebelum upgrade: job ditunggu sampai selesai, lalu sandbox ditidurkan karena
// VM-nya tidak bisa melewati restart agent.
func (m *Manager) sleepSandboxes() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.vms {
		if !v.spec.Sandbox {
			return
		}
	}
	for _, v := range m.vms {
		v.cancel(errSleep)
	}
}

func (m *Manager) runUpgrade(ctx context.Context) {
	m.Log.Info("upgrade agent dimulai", "versi_sekarang", m.Version)
	err := m.Upgrade(ctx)
	if err != nil {
		sleep(ctx, time.Second) // saat service di-restart, systemd-run bisa mati sesaat sebelum ctx selesai
	}
	if ctx.Err() != nil {
		return // sedang di-restart oleh installer
	}
	failure := ""
	if err != nil {
		failure = err.Error()
		m.Log.Error("upgrade agent gagal", "err", err)
	}
	m.upgrade.Store(false)
	if err := m.Ctrl.UpgradeResult(ctx, failure); err != nil {
		m.Log.Warn("laporan upgrade gagal", "err", err)
	}
}

func (m *Manager) start(parent context.Context, j Job) {
	life := time.Duration(j.TimeoutMinutes)*time.Minute + m.LifetimeGrace
	tctx, stopTimer := context.WithTimeout(context.WithoutCancel(parent), life)
	ctx, cancel := context.WithCancelCause(tctx)
	spec := Spec{ID: j.ID, VCPU: j.VCPU, MemoryMiB: j.MemoryMiB, DiskGiB: j.DiskGiB, AllowFork: j.AllowForkJobs, Image: cmp.Or(j.Image, images.Default), Disk: j.Disk, Sandbox: j.Kind == "sandbox", Resume: j.Resume, Restore: j.Restore}
	v := &vmState{spec: spec, cancel: cancel, done: make(chan struct{})}
	m.mu.Lock()
	prev := m.vms[j.ID]
	m.vms[j.ID] = v
	m.mu.Unlock()
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		defer close(v.done)
		defer stopTimer()
		if prev != nil { // sandbox dibangunkan sebelum proses tidurnya selesai
			prev.cancel(errSleep)
			<-prev.done
		}
		m.stopBackup(j.ID)
		// Saat agent berhenti, VM juga dihentikan (proses VM anak dari service agent).
		stop := context.AfterFunc(parent, func() { cancel(errAgent) })
		defer stop()
		m.lifecycle(ctx, spec)
		m.mu.Lock()
		if m.vms[spec.ID] == v {
			delete(m.vms, spec.ID)
		}
		m.mu.Unlock()
	}()
}

// lifecycle: provisioning -> booting -> (JIT) -> ready -> jalan -> destroyed, atau sleeping untuk sandbox.
// Status running/stopping diputuskan controller dari webhook GitHub.
func (m *Manager) lifecycle(ctx context.Context, s Spec) {
	log := m.Log.With("vm", s.ID)
	report := func(status, reason string) {
		// Laporan dikirim walau ctx VM sudah habis, supaya controller tahu hasil akhirnya.
		rctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for i := range 5 {
			err := m.Ctrl.Report(rctx, s.ID, status, reason)
			var se *StatusError
			if err == nil || (errors.As(err, &se) && se.Code < 500) {
				if err != nil {
					log.Warn("laporan ditolak controller", "status", status, "err", err)
				}
				return
			}
			sleep(rctx, time.Duration(i+1)*time.Second)
		}
		log.Error("laporan gagal terkirim", "status", status)
	}
	destroy := func() {
		if err := m.RT.Destroy(s.ID); err != nil {
			// Sisa sumber daya dibersihkan lagi oleh Prepare saat agent restart.
			log.Error("destroy tidak bersih", "err", err)
		}
		report("destroyed", "")
		log.Info("VM dihancurkan")
	}
	disk := !s.Restore // disknya utuh di host ini
	doze := func(reason string) {
		if !disk { // pemulihan belum selesai; cadangannya masih ada
			if err := m.RT.Destroy(s.ID); err != nil {
				log.Error("sisa pemulihan tidak bersih", "err", err)
			}
			report("sleeping", reason)
			return
		}
		if err := m.RT.Sleep(s.ID); err != nil {
			log.Error("tidur tidak bersih", "err", err)
		}
		report("sleeping", reason)
		log.Info("sandbox tidur")
	}
	fail := func(stage string, err error) {
		log.Error("VM gagal", "stage", stage, "err", err)
		if cause := context.Cause(ctx); s.Resume && cause != errDestroy { // isinya milik pengguna: jangan dihapus karena gagal boot
			if cause != nil {
				doze("") // dihentikan di tengah jalan, bukan gagal
				return
			}
			doze(stage + ": " + err.Error())
			return
		}
		report("failed", stage+": "+err.Error())
		destroy()
	}

	log.Info("membuat VM", "image", s.Image, "vcpu", s.VCPU, "memory_mib", s.MemoryMiB, "disk_gib", s.DiskGiB, "disk", cmp.Or(s.Disk, "utama"))
	if s.Restore {
		if err := m.restore(ctx, s); err != nil {
			fail("pulihkan", err)
			return
		}
		disk = true
		log.Info("disk sandbox dipulihkan dari cadangan")
	}
	if err := m.RT.Start(ctx, s); err != nil {
		fail("start", err)
		return
	}
	report("booting", "")

	bootCtx, cancelBoot := context.WithTimeout(ctx, m.BootTimeout)
	defer cancelBoot()
	// Guest yang mati saat boot (kernel panic, init gagal) tidak perlu ditunggu sampai BootTimeout.
	vmDown := m.RT.Exited(s.ID)
	go func() {
		select {
		case <-vmDown:
			cancelBoot()
		case <-bootCtx.Done():
		}
	}()
	var err error
	if s.Sandbox {
		err = m.waitSandbox(bootCtx, s.ID)
	} else {
		var cfg string
		if cfg, err = m.Ctrl.JITConfig(bootCtx, s.ID); err != nil {
			fail("jitconfig", err)
			return
		}
		err = m.RT.ServeJIT(bootCtx, s.ID, cfg)
		cfg = "" // jangan simpan credential lebih lama dari perlu
	}
	if err != nil {
		select {
		case <-vmDown:
			err = errors.New("VM berhenti sebelum siap; lihat log konsol di /var/lib/sky-runner/logs/" + s.ID + ".log")
		default:
		}
		fail("boot", err)
		return
	}
	report("ready", "")
	log.Info("VM siap")

	select {
	case <-m.RT.Exited(s.ID):
		log.Info("VM berhenti sendiri")
	case <-ctx.Done():
		log.Info("VM dihentikan", "reason", context.Cause(ctx))
	}
	if s.Sandbox && context.Cause(ctx) != errDestroy {
		doze("")
		return
	}
	destroy()
}

// waitSandbox menunggu sampai guest melayani koneksi.
func (m *Manager) waitSandbox(ctx context.Context, id string) error {
	for {
		c, err := m.RT.Dial(ctx, id, relay.PortControl)
		if err == nil {
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			_, err = io.WriteString(c, `{"op":"ping"}`+"\n")
			if err == nil {
				_, err = c.Read(make([]byte, 1))
			}
			c.Close()
		}
		if err == nil {
			return nil
		}
		sleep(ctx, 200*time.Millisecond)
		if ctx.Err() != nil {
			return fmt.Errorf("sandbox tidak siap tepat waktu: %w", err)
		}
	}
}

// report membaca ulang mesin dan memperbarui Total agar penempatan VM memakai angka terbaru.
func (m *Manager) report() *Report {
	if m.Probe == nil {
		return nil
	}
	rep, err := m.Probe()
	if err != nil {
		m.Log.Warn("baca kapasitas host gagal", "err", err)
		return nil
	}
	m.mu.Lock()
	m.Total, m.disks = rep.Total, rep.Disks
	m.mu.Unlock()
	return rep
}

func (m *Manager) heartbeatLoop(ctx context.Context) {
	t := time.NewTicker(m.HeartbeatEvery)
	defer t.Stop()
	for {
		running := m.Running()
		// Yang sedang ditidurkan ada di kedua daftar sebentar; selama itu ia masih dihitung hidup.
		asleep := slices.DeleteFunc(m.RT.Asleep(), func(id string) bool { return slices.Contains(running, id) })
		do, err := m.Ctrl.Heartbeat(ctx, m.Version, running, asleep, m.report())
		if err == nil {
			m.upgrade.Store(do.Upgrade)
		} else if ctx.Err() == nil {
			m.Log.Warn("heartbeat gagal", "err", err)
		}
		stop := func(id string, why error) bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			v, ok := m.vms[id]
			if ok {
				v.cancel(why) // lifecycle yang membereskan dan melapor
			}
			return ok
		}
		for _, id := range do.Sleep {
			stop(id, errSleep)
		}
		for _, id := range do.Destroy {
			if stop(id, errDestroy) {
				continue
			}
			m.stopBackup(id)
			// Tidak dikenal agent ini: sisa dari proses agent sebelumnya.
			if err := m.RT.Destroy(id); err != nil {
				m.Log.Warn("destroy VM yatim gagal", "vm", id, "err", err)
			}
		}
		m.startBackup(ctx, do.Backup)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
