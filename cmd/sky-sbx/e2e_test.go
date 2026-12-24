package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/UnknowUser0/sky-runner/internal/relay"
)

// ssh menjalankan binary ini sebagai ProxyCommand.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "proxy" {
		main()
		return
	}
	os.Exit(m.Run())
}

type stdio struct {
	io.ReadCloser
	io.WriteCloser
}

func (s stdio) Close() error { s.WriteCloser.Close(); return s.ReadCloser.Close() }

// stub meniru controller dan sandbox: login langsung disetujui, dan SSH dilayani sshd asli.
type stub struct {
	dir     string
	badHost atomic.Bool // melaporkan kunci host yang salah
	drop    atomic.Bool // memutus sambungan berikutnya
	asleep  atomic.Bool // permintaan kunci berikutnya: masih dibangunkan
	conns   atomic.Int32
}

func newStub(t *testing.T) *stub {
	home, _ := os.UserHomeDir() // StrictModes menolak kunci di /tmp
	dir, err := os.MkdirTemp(home, ".sky-cli-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	_ = os.Chmod(dir, 0o711) // sshd membaca authorized_keys sebagai user tujuan
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", dir+"/host_key").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	conf := "HostKey " + dir + "/host_key\nAuthorizedKeysFile " + dir + "/authorized_keys\nUsePAM no\nPasswordAuthentication no\nPidFile none\n"
	if err := os.WriteFile(dir+"/conf", []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	return &stub{dir: dir}
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	path := strings.TrimPrefix(r.URL.Path, "/api/cli/v1")
	if !strings.HasPrefix(path, "/login") && r.Header.Get("Authorization") != "Bearer izin" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + path {
	case "POST /login":
		var in struct{ Key string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		_ = os.WriteFile(s.dir+"/authorized_keys", []byte(in.Key+"\n"), 0o644)
		reply(map[string]string{"code": "KODE", "secret": "s"})
	case "POST /login/poll":
		reply(map[string]string{"token": "izin"})
	case "GET /sandboxes":
		reply(map[string]any{"items": []sandbox{{ID: "sb-uji", Name: "uji", Status: "running", SleepAt: new(time.Now().Add(time.Hour))}}})
	case "POST /sandboxes/sb-uji/ssh":
		if s.asleep.CompareAndSwap(true, false) { // jawaban pertama: masih dibangunkan
			w.WriteHeader(http.StatusTooEarly)
			reply(map[string]string{"error": "tunggu"})
			return
		}
		b, _ := os.ReadFile(s.dir + "/host_key.pub")
		if s.badHost.Load() {
			b = []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA" + "I" + strings.Repeat("A", 43))
		}
		reply(map[string]string{"host_key": strings.TrimSpace(string(b)), "user": "sbx_uji"})
	case "GET /sandboxes/sb-uji/ssh":
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		s.conns.Add(1)
		cmd := exec.Command("/usr/sbin/sshd", "-i", "-f", s.dir+"/conf")
		in, _ := cmd.StdinPipe()
		out, _ := cmd.StdoutPipe()
		if cmd.Start() != nil {
			ws.CloseNow()
			return
		}
		conn := relay.NetConn(ws)
		if s.drop.CompareAndSwap(true, false) {
			time.AfterFunc(700*time.Millisecond, func() { conn.Close() })
		}
		relay.Pipe(conn, stdio{out, in})
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// Memakai ssh, ssh-keygen, dan sshd asli.
func TestRealSSH(t *testing.T) {
	if _, err := os.Stat("/usr/sbin/sshd"); err != nil {
		t.Skip("butuh sshd")
	}
	s := newStub(t)
	srv := httptest.NewServer(s)
	defer srv.Close()
	t.Setenv("HOME", s.dir) // login menulis ~/.ssh/config
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(s.dir, "setelan 100% saya"))
	t.Setenv("PATH", os.Getenv("PATH")+":/tidak ada") // xdg-open boleh gagal
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	old := sshUser
	sshUser = u.Username
	defer func() { sshUser = old }()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := run(ctx, []string{"login", "--server", srv.URL + "/dashboard"}); err != nil {
		t.Fatal("login:", err)
	}
	if err := run(ctx, []string{"list"}); err != nil {
		t.Fatal("list:", err)
	}

	// Perintah jarak jauh dan kode keluarnya.
	mark := filepath.Join(s.dir, rand.Text())
	s.asleep.Store(true)
	if err := run(ctx, []string{"ssh", "uji", "touch", mark}); err != nil {
		t.Fatal("ssh:", err)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("perintah tidak dijalankan:", err)
	}
	if err := run(ctx, []string{"ssh", "uji", "exit 7"}); err == nil || err.(*exec.ExitError).ExitCode() != 7 {
		t.Fatal("kode keluar:", err)
	}
	if err := run(ctx, []string{"ssh", "lain"}); err != errNoSandbox {
		t.Fatal("nama yang tidak ada:", err)
	}

	// ssh biasa ke sbx_ID@sky-sbx. Nama itu hanya ada di sandbox (dan di container uji).
	direct := func() ([]byte, error) {
		return exec.CommandContext(ctx, "ssh", "-F", filepath.Join(s.dir, "setelan 100% saya", "sky-sbx", "ssh_config"), "-o", "BatchMode=yes",
			"sbx_uji@"+sshHost, "id -un; id -Gn; echo $USER").CombinedOutput()
	}
	_, noAlias := user.Lookup("sbx_uji")
	if noAlias == nil {
		if out, err := direct(); err != nil {
			t.Fatalf("ssh langsung: %v %s", err, out)
		} else {
			t.Logf("ssh langsung: %q", out)
		}
	}

	// Kunci host yang tidak cocok ditolak.
	s.badHost.Store(true)
	mark = filepath.Join(s.dir, rand.Text())
	if err := run(ctx, []string{"ssh", "uji", "touch", mark}); err == nil {
		t.Fatal("kunci host palsu diterima")
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("perintah berjalan di host palsu")
	}
	if out, err := direct(); err == nil || !strings.Contains(string(out), "HOST IDENTIFICATION HAS CHANGED") && !strings.Contains(string(out), "verification failed") {
		t.Fatalf("ssh langsung menerima kunci host palsu: %v %s", err, out)
	}
	s.badHost.Store(false)

	// Dua port sekaligus, dan tersambung lagi setelah putus.
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "halo") }))
	defer web.Close()
	remote := web.Listener.Addr().(*net.TCPAddr).Port
	a, b := freePort(t), freePort(t)
	get := func(port int) bool {
		c := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		res, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d", port))
		if err != nil {
			return false
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		return string(out) == "halo"
	}
	s.drop.Store(true)
	before := s.conns.Load()
	fctx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		done <- run(fctx, []string{"forward", "uji", fmt.Sprintf("%d:%d", a, remote), fmt.Sprintf("%d:%d", b, remote)})
	}()
	for s.conns.Load() < before+2 || !get(a) || !get(b) {
		if !sleep(ctx, 100*time.Millisecond) {
			t.Fatal("port tidak diteruskan setelah tersambung lagi")
		}
	}
	// Port lokal yang terpakai langsung ditolak, tidak dicoba terus.
	if err := run(ctx, []string{"forward", "uji", fmt.Sprintf("%d:80", a)}); err == nil || !strings.Contains(err.Error(), "tidak bisa dipakai") {
		t.Fatal("port bentrok:", err)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal("berhenti:", err)
	}
}
