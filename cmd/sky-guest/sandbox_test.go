//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/relay"
)

func TestPortsMatchRelay(t *testing.T) {
	if portTerminal != relay.PortTerminal || portControl != relay.PortControl || portSSH != relay.PortSSH {
		t.Fatal("port vsock guest dan relay berbeda")
	}
}

func frame(kind byte, b []byte) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{kind}, uint16(len(b))), b...)
}

// tab adalah satu tab browser: menyimpan semua yang diterima.
type tab struct {
	net.Conn
	mu   sync.Mutex
	got  bytes.Buffer
	done chan struct{}
}

func openTab(term *terminal) *tab {
	a, b := net.Pipe()
	x := &tab{Conn: a, done: make(chan struct{})}
	go term.serve(b)
	go func() {
		defer close(x.done)
		buf := make([]byte, 4096)
		for {
			n, err := a.Read(buf)
			x.mu.Lock()
			x.got.Write(buf[:n])
			x.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return x
}

func (x *tab) text() string { x.mu.Lock(); defer x.mu.Unlock(); return x.got.String() }

func (x *tab) expect(t *testing.T, want string) {
	t.Helper()
	for range 500 {
		if strings.Contains(x.text(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	s := x.text()
	t.Fatalf("tidak ada %q di: %q", want, s[max(0, len(s)-300):])
}

func (x *tab) send(s string) { _, _ = x.Write(frame('d', []byte(s))) }

// Satu untuk seluruh proses, seperti di PID 1: dua loop akan berebut anak.
var testReaper = sync.OnceValue(func() *reaper { r := newReaper(); go r.loop(); return r })

func TestTerminal(t *testing.T) {
	r := testReaper()
	term := &terminal{start: r.start, shell: func() *exec.Cmd {
		c := exec.Command("/bin/bash", "--norc", "--noprofile")
		c.Env = []string{"PATH=/usr/bin:/bin", "TERM=xterm", "PS1=$ "}
		return c
	}}
	a := openTab(term)
	_, _ = a.Write(frame('r', []byte{0, 123, 0, 45}))
	a.send("stty size; tty; X=masih-hidup\r")
	a.expect(t, "45 123")
	a.expect(t, "/dev/pts/")
	a.Close()

	// Tab ditutup: shell yang sama masih ada, dan keluaran lama diputar ulang.
	b := openTab(term)
	b.expect(t, "45 123")
	b.send("echo [$X]\r")
	b.expect(t, "[masih-hidup]")

	// Dua tab melihat sesi yang sama; Ctrl+C sampai ke proses di depan.
	c := openTab(term)
	b.send("sleep 60\r")
	time.Sleep(200 * time.Millisecond)
	c.send("\x03")
	c.send("echo dari-$((40+2))\r")
	b.expect(t, "dari-42")
	c.expect(t, "dari-42")

	// Riwayat dibatasi dan dimulai di awal baris.
	b.send("clear; seq 1 100000; echo sele$((1))sai\r")
	b.expect(t, "sele1sai")
	term.mu.Lock()
	n, first := len(term.replay), string(term.replay[:bytes.IndexByte(term.replay, '\n')])
	term.mu.Unlock()
	if n > replayBytes || n < replayBytes/2 || strings.Trim(first, "0123456789\r") != "" {
		t.Fatalf("riwayat %d byte, baris pertama %q", n, first)
	}

	// Bingkai rusak memutus tab itu saja.
	_, _ = c.Write([]byte{'x', 0, 0})
	<-c.done
	// exit menutup tab; tab berikutnya mendapat shell baru.
	b.send("exit\r")
	b.expect(t, "[shell selesai]")
	<-b.done
	d := openTab(term)
	d.send("echo [$X]\r")
	d.expect(t, "[]")
	d.Close()
}

func ask(k *control, line string) string {
	a, b := net.Pipe()
	go k.serve(b)
	_, _ = io.WriteString(a, line+"\n")
	out, _ := io.ReadAll(a)
	return strings.TrimSpace(string(out))
}

func TestControl(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "host_key.pub"), []byte("ssh-ed25519 HOST sandbox\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for f, s := range map[string]string{"passwd": "root:x:0:0::/root:/bin/bash\nrunner:x:1001:1001::/home/runner:/bin/bash\n", "group": "runner:x:1001:\ndocker:x:110:runner\nadm:x:4:syslog\n"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// cloudflared tiruan: alamat API muncul lebih dulu dan tidak boleh dianggap alamat terowongan.
	bin := filepath.Join(dir, "cloudflared")
	script := `#!/bin/bash
a="$*"
echo "INF Requesting new quick Tunnel on https://api.trycloudflare.com/tunnel" >&2
[[ "$*" == *:9 ]] && exit 1
echo "INF |  https://satu-dua-tiga-${a##*:}.trycloudflare.com  |" >&2
echo "INF Registered tunnel connection connIndex=0" >&2
exec sleep 60
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := testReaper()
	live, halted := true, false
	k := &control{dir: dir, etc: dir, tunnels: &tunnels{start: r.start, live: func(context.Context, string) bool { return live }, bin: bin, home: filepath.Join(dir, "home")}, halt: func() { halted = true }}
	for _, c := range [][2]string{
		{`{"op":"ping"}`, `{}`},
		{`{"op":"halt"}`, `{}`},
		{`{"op":"key","key":"ssh-ed25519 AAAA a"}`, `{"host_key":"ssh-ed25519 HOST sandbox"}`},
		{`{"op":"key","key":"ssh-ed25519 AAAA a"}`, `{"host_key":"ssh-ed25519 HOST sandbox"}`},
		{`{"op":"key","key":"ssh-ed25519 AAAA a","user":"sbx_ab2"}`, `"user":"sbx_ab2"`},
		{`{"op":"key","key":"ssh-ed25519 AAAA a","user":"sbx_ab2"}`, `"user":"sbx_ab2"`},
		{`{"op":"key","key":"ssh-ed25519 AAAA a","user":"sbx_a:x:0:0"}`, `error`},
		{`{"op":"key","key":"ssh-ed25519 AAAA a","user":"root"}`, `error`},
		{`{"op":"key","key":"ssh-ed25519 AAAA\ncommand=\"x\" ssh-ed25519 B"}`, `error`},
		{`{"op":"key","key":"command=\"id\" ssh-ed25519 B"}`, `error`},
		{`{"op":"open","port":3000}`, `{"ports":[{"port":3000,"url":"https://satu-dua-tiga-3000.trycloudflare.com"}]}`},
		{`{"op":"open","port":3000}`, `{"ports":[{"port":3000,"url":"https://satu-dua-tiga-3000.trycloudflare.com"}]}`},
		{`{"op":"open","port":0}`, `1 dan 65535`},
		{`{"op":"open","port":65536}`, `1 dan 65535`},
		{`{"op":"open","port":9}`, `menolak`},
		{`{"op":"open","port":3001}`, `3001`},
		{`{"op":"open","port":3002}`, `3002`},
		{`{"op":"open","port":3003}`, `Paling banyak 3`},
		{`{"op":"close","port":3001}`, `"port":3002`},
		{`{"op":"open","port":3003}`, `3003`},
		{`{"op":"rm"}`, `error`},
		{`bukan json`, `error`},
	} {
		if got := ask(k, c[0]); !strings.Contains(got, c[1]) {
			t.Errorf("%s = %s, mau %s", c[0], got, c[1])
		}
	}
	if !halted {
		t.Error("halt tidak dijalankan")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "authorized_keys")); string(b) != "ssh-ed25519 AAAA a\n" {
		t.Fatalf("authorized_keys = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "passwd")); strings.Count(string(b), "sbx_") != 1 || !strings.HasSuffix(string(b), "\nsbx_ab2:x:1001:1001::/home/runner:/bin/bash\n") {
		t.Fatalf("passwd = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "group")); string(b) != "runner:x:1001:\ndocker:x:110:runner,sbx_ab2\nadm:x:4:syslog\n" {
		t.Fatalf("group = %q", b)
	}
	for _, p := range []int{3000, 3002, 3003} {
		k.tunnels.close(p)
	}
	live = false // terdaftar, tetapi namanya tidak pernah terbit di DNS
	if got := ask(k, `{"op":"open","port":3000}`); !strings.Contains(got, "belum menyiapkan") || len(k.tunnels.list()) != 0 {
		t.Fatalf("alamat mati dibagikan: %s", got)
	}
}

func TestAnswersWaitsForEdge(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n++; n == 1 {
			w.WriteHeader(530)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if !answers(ctx, srv.Client(), srv.URL) || n != 2 {
		t.Fatalf("berhenti setelah %d jawaban, mau 2", n)
	}
	srv.Close()
	ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if answers(ctx, srv.Client(), srv.URL) {
		t.Fatal("alamat mati dianggap hidup")
	}
}
