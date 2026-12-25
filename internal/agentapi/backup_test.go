package agentapi_test

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/agentapi"
	"github.com/UnknowUser0/sky-runner/internal/s3"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// memS3 adalah bucket di memori. Hanya alamat bertanda tangan yang dilayani.
type memS3 struct {
	mu   sync.Mutex
	objs map[string][]byte
	puts int
	fail bool // menolak semua unggahan
}

func (m *memS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(r.URL.Query().Get("X-Amz-Signature")) != 64 {
		http.Error(w, "tanpa tanda tangan", http.StatusForbidden)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/kotak/")
	switch {
	case r.Method == http.MethodPut && m.fail:
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "<Error><Code>AccessDenied</Code></Error>")
	case r.Method == http.MethodPut:
		m.objs[key], _ = io.ReadAll(r.Body)
		m.puts++
	case r.Method == http.MethodDelete:
		delete(m.objs, key)
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Query().Get("list-type") == "2":
		type item struct{ Key string }
		var out struct {
			XMLName  xml.Name `xml:"ListBucketResult"`
			Contents []item
		}
		for k := range m.objs {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
				out.Contents = append(out.Contents, item{k})
			}
		}
		_ = xml.NewEncoder(w).Encode(out)
	default:
		b, ok := m.objs[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(b)
	}
}

func (m *memS3) count() (objs, puts int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.objs), m.puts
}

// diskRT adalah hypervisor tiruan dengan disk sungguhan di dir.
type diskRT struct {
	dir string
	mu  sync.Mutex
	up  map[string]chan struct{}
}

func (r *diskRT) path(id string) string         { return filepath.Join(r.dir, id) }
func (r *diskRT) Prepare(context.Context) error { return nil }
func (r *diskRT) Start(_ context.Context, s agent.Spec) error {
	if s.Resume {
		if _, err := os.Stat(r.path(s.ID)); err != nil {
			return err
		}
	} else if err := os.WriteFile(r.path(s.ID), []byte("baru"), 0o600); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.up[s.ID] = make(chan struct{})
	return nil
}
func (r *diskRT) ServeJIT(context.Context, string, string) error { return nil }
func (r *diskRT) Dial(context.Context, string, int) (net.Conn, error) {
	a, b := net.Pipe()
	go func() { _, _ = io.Copy(b, b) }()
	return a, nil
}
func (r *diskRT) Exited(id string) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.up[id]
}
func (r *diskRT) Destroy(id string) error {
	_ = r.Sleep(id)
	if err := os.Remove(r.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
func (r *diskRT) Sleep(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.up, id)
	return nil
}
func (r *diskRT) Asleep() (out []string) {
	es, _ := os.ReadDir(r.dir)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range es {
		if r.up[e.Name()] == nil {
			out = append(out, e.Name())
		}
	}
	return out
}
func (r *diskRT) Disk(id string) (string, string, error) { return r.path(id), "image-v0.8.0", nil }
func (r *diskRT) Restore(s agent.Spec, dir string) (string, error) {
	if dir != "linux-x64 image-v0.8.0 https://rilis.test/image-v0.8.0" {
		return "", errors.New("base image salah: " + dir)
	}
	return r.path(s.ID), nil
}

// Sandbox dicadangkan saat tidur, dilanjutkan host lain saat host-nya mati, dan salinan lamanya dibuang.
func TestSandboxBackup(t *testing.T) {
	e, ctx := setup(t), context.Background()
	u := sandboxHost(t, e, "v0.11.0", "image-v0.8.0")
	e.quota(8, 16, 400, 5)
	mem := &memS3{objs: map[string][]byte{}}
	s3srv := httptest.NewServer(mem)
	defer s3srv.Close()
	bucket, err := s3.New(s3srv.URL, "kotak", "auto", "kunci", "rahasia")
	if err != nil {
		t.Fatal(err)
	}
	e.st.Backups = true
	backups := &agentapi.Backups{Store: e.st, Bucket: bucket, ImageURL: "https://rilis.test/{version}"}
	mux := http.NewServeMux()
	log := slog.New(slog.DiscardHandler)
	(&agentapi.API{Store: e.st, JIT: e.gh, Log: log, PollInterval: 10 * time.Millisecond, Backups: backups}).Register(mux, func(h http.Handler) http.Handler { return h })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tokenB := e.addHost("host-b")
	idA, idB := e.scalar(`SELECT id FROM hosts WHERE name = 'host-1'`), e.scalar(`SELECT id FROM hosts WHERE name = 'host-b'`)
	e.sql(`UPDATE hosts SET images = '{linux-x64}'`)
	run := func(token string, rt *diskRT) (stop func()) {
		m := &agent.Manager{Ctrl: agent.NewHTTPClient(srv.URL, token), RT: rt, Log: log, Version: "v0.11.0", HeartbeatEvery: 20 * time.Millisecond,
			Total: agent.Capacity{VCPU: 8, MemoryMiB: 16384, DiskGiB: 200},
			Image: func(_ context.Context, id string, want agent.BaseImage) (string, error) {
				return id + " " + want.Version + " " + want.URL, nil
			}}
		ctx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { _ = m.Run(ctx); close(done) }()
		return func() { cancel(); <-done }
	}
	newRT := func() *diskRT { return &diskRT{dir: t.TempDir(), up: map[string]chan struct{}{}} }
	rtA, rtB := newRT(), newRT()
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for range 4000 { // CI dengan -race jauh lebih lambat
			if ok() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: %s", what, e.scalar(`SELECT coalesce(json_agg(json_build_object('s', status, 'host', host_id, 'home', home_host_id, 'sebab', failure_reason, 'cadangan', backup_error))::text, '') FROM sandboxes`))
	}
	var id string
	get := func() *store.Sandbox {
		t.Helper()
		b, err := e.st.UserSandbox(ctx, u, id)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	is := func(want string) {
		t.Helper()
		eventually("menunggu "+want, func() bool { return get().Status == want })
	}
	fresh := func() bool { b := get(); return b.Status == "sleeping" && b.BackupAt != nil && !b.BackupOld }
	wake := func() {
		t.Helper()
		if err := e.st.WakeSandbox(ctx, u, id); err != nil {
			t.Fatal(err)
		}
	}
	pause := func() {
		t.Helper()
		if err := e.st.PauseSandbox(ctx, u, id); err != nil {
			t.Fatal(err)
		}
	}
	gone := func(host string) {
		e.sql(`UPDATE hosts SET last_heartbeat_at = now() - interval '6 minutes', status = 'unhealthy' WHERE id = $1`, host)
	}

	stopA := run(e.token, rtA)
	b, err := e.st.CreateSandbox(ctx, u, "a", "ubuntu", "small", 4)
	if err != nil {
		t.Fatal(err)
	}
	id = b.ID
	is("running")
	// Tiga potongan: berisi, kosong, dan ekor yang tidak penuh.
	const chunk = 64 << 20
	isi := make([]byte, 2*chunk+100<<10)
	copy(isi, "awal")
	copy(isi[2*chunk+70<<10:], "akhir")
	write := func(rt *diskRT) {
		t.Helper()
		if err := os.WriteFile(rt.path(id), isi, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	same := func(rt *diskRT) {
		t.Helper()
		if got, err := os.ReadFile(rt.path(id)); err != nil || !bytes.Equal(got, isi) {
			t.Fatalf("isi disk berbeda (%d byte, %v)", len(got), err)
		}
	}
	write(rtA)

	// Unggahan ditolak: sebabnya sampai ke admin, tanpa alamat bertanda tangan.
	mem.mu.Lock()
	mem.fail = true
	mem.mu.Unlock()
	pause()
	is("sleeping")
	eventually("sebab gagal", func() bool { return e.scalar(`SELECT coalesce(backup_error, '') FROM sandboxes`) != "" })
	if s := e.scalar(`SELECT backup_error FROM sandboxes`); s != "S3 PUT: 403 Forbidden AccessDenied" {
		t.Fatal(s)
	}
	mem.mu.Lock()
	mem.fail = false
	mem.mu.Unlock()
	wake()
	is("running")
	write(rtA)
	pause()
	// Jeda coba lagi (satu menit) berlaku per agent; agent yang dimulai ulang langsung mencoba.
	is("sleeping")
	stopA()
	stopA = run(e.token, rtA)
	eventually("cadangan pertama", fresh)
	if objs, puts := mem.count(); objs != 2 || puts != 2 {
		t.Fatalf("objek = %d, unggahan = %d", objs, puts)
	}

	// Hanya potongan yang berubah yang diunggah, dan yang lama dibuang.
	wake()
	is("running")
	copy(isi, "ubah")
	write(rtA)
	pause()
	eventually("cadangan kedua", fresh)
	if objs, puts := mem.count(); objs != 2 || puts != 3 {
		t.Fatalf("objek = %d, unggahan = %d", objs, puts)
	}

	// Host lain tidak bisa menyentuh cadangannya.
	hash := strings.Repeat("a", 64)
	other := agent.NewHTTPClient(srv.URL, tokenB)
	if _, err := other.UploadURL(ctx, id, hash); err == nil {
		t.Fatal("host lain mendapat alamat unggah")
	}
	if _, err := other.DownloadURL(ctx, id, hash); err == nil {
		t.Fatal("host lain mendapat alamat unduh")
	}
	own := agent.NewHTTPClient(srv.URL, e.token)
	if _, err := own.UploadURL(ctx, id, "../"+hash[3:]); err == nil {
		t.Fatal("nama potongan tidak diperiksa")
	}
	if err := own.SaveBackup(ctx, id, agent.Backup{ImageVersion: "image-v0.8.0", Size: 1, Chunks: []string{hash}}); err == nil {
		t.Fatal("cadangan dengan potongan yang tidak ada diterima")
	}

	// Host mati: yang cadangannya masih sesuai langsung pindah.
	stopA()
	if g := get(); g.HostGone {
		t.Fatal("agent yang baru berhenti belum dianggap hilang")
	}
	stopB := run(tokenB, rtB)
	eventually("agent b", func() bool { return e.scalar(`SELECT agent_version FROM hosts WHERE id = $1`, idB) == "v0.11.0" })
	e.sql(`UPDATE hosts SET info = '{"arch":"amd64"}' WHERE id = $1`, idB)
	wake()
	time.Sleep(200 * time.Millisecond)
	if g := get(); g.HostID != idA {
		t.Fatal("pindah sebelum host-nya dianggap hilang")
	}
	gone(idA)
	if g := get(); !g.HostGone || g.BackupOld {
		t.Fatalf("%+v", g)
	}
	wake()
	is("running")
	if g := get(); g.HostID != idB {
		t.Fatal("tidak pindah host")
	}
	same(rtB)

	// Host lama kembali: salinannya dibuang.
	stopA = run(e.token, rtA)
	eventually("salinan lama dibuang", func() bool { return len(rtA.Asleep()) == 0 })
	is("running")
	stopA()

	// Host mati saat sandbox menyala: cadangan lebih lama dari isinya, jadi harus disetujui dulu.
	stopB()
	is("sleeping")
	gone(idB)
	if g := get(); !g.HostGone || !g.BackupOld {
		t.Fatalf("%+v", g)
	}
	stopA = run(e.token, rtA)
	e.sql(`UPDATE hosts SET status = 'active', info = '{"arch":"amd64"}' WHERE id = $1`, idA)
	wake()
	time.Sleep(200 * time.Millisecond)
	if g := get(); g.HostID != idB {
		t.Fatal("cadangan basi dipakai tanpa persetujuan")
	}
	if err := e.st.RestoreSandbox(ctx, u, id); err != nil {
		t.Fatal(err)
	}
	is("running")
	if g := get(); g.HostID != idA {
		t.Fatal("tidak dipulihkan di host lain")
	}
	same(rtA)
	if err := e.st.RestoreSandbox(ctx, u, id); !errors.Is(err, store.ErrSandboxRestore) {
		t.Fatal(err)
	}
	pause()
	eventually("cadangan dari host baru", fresh)

	// Potongan rusak di bucket: gagal dengan sebabnya, dan disk asli di host lama tidak ikut hilang.
	stopA()
	gone(idA)
	mem.mu.Lock()
	mem.objs = map[string][]byte{}
	mem.mu.Unlock()
	rtB = newRT()
	stopB = run(tokenB, rtB)
	e.sql(`UPDATE hosts SET status = 'active' WHERE id = $1`, idB)
	wake()
	eventually("pemulihan gagal", func() bool { return get().WakeFail })
	if l := rtB.Asleep(); len(l) != 0 {
		t.Fatalf("sisa pemulihan: %v", l)
	}
	stopB()
	stopA = run(e.token, rtA)
	eventually("kembali ke disk asli", func() bool { return get().HostID == idA })
	if !slices.Contains(rtA.Asleep(), id) {
		t.Fatal("disk asli dibuang sebelum pemulihan berhasil")
	}
	same(rtA)
	// Potongan yang hilang dari bucket diunggah lagi, bukan dianggap masih ada.
	eventually("cadangan rusak diketahui", func() bool {
		return strings.Contains(e.scalar(`SELECT coalesce(backup_error, '') FROM sandboxes`), "belum terunggah")
	})
	stopA()
	stopA = run(e.token, rtA)
	eventually("dicadangkan lagi", fresh)
	if objs, _ := mem.count(); objs != 2 {
		t.Fatalf("objek = %d", objs)
	}

	// Host dicabut: yang punya cadangan tidak dianggap hilang, dan barisnya tidak bisa ikut terhapus.
	stopA()
	if err := e.st.RevokeHost(ctx, idA); err != nil {
		t.Fatal(err)
	}
	if g := get(); g.Status != "sleeping" || !g.HostGone || g.BackupOld {
		t.Fatalf("%+v", g)
	}
	if err := e.st.DeleteHost(ctx, idA); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}

	// Sandbox dihapus: isinya di bucket langsung dibuang, walau host-nya tidak pernah melapor lagi.
	if err := e.st.StopSandbox(ctx, u, id); err != nil {
		t.Fatal(err)
	}
	if _, err := backups.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if objs, _ := mem.count(); objs != 0 || e.scalar(`SELECT status FROM sandboxes`) != "stopping" {
		t.Fatalf("objek = %d", objs)
	}
	// Unggahan yang masih berjalan saat dihapus disapu setelah semua alamat unggah kedaluwarsa.
	mem.mu.Lock()
	mem.objs["sandboxes/"+id+"/"+hash] = []byte("telat")
	mem.mu.Unlock()
	e.rec.PurgeBackups = backups.Purge
	e.rec.Once(ctx)
	if objs, _ := mem.count(); objs != 1 || e.scalar(`SELECT status FROM sandboxes`) != "destroyed" {
		t.Fatalf("objek = %d", objs)
	}
	e.sql(`UPDATE sandboxes SET updated_at = now() - interval '2 hours'`)
	e.rec.Once(ctx)
	if objs, _ := mem.count(); objs != 0 {
		t.Fatalf("objek = %d", objs)
	}
	if err := e.st.DeleteHost(ctx, idA); err != nil {
		t.Fatal(err)
	}
}
