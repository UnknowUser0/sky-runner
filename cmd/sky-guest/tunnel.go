//go:build linux

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	maxTunnels    = 3
	tunnelTimeout = 52 * time.Second // Cloudflare butuh 12 sampai 42 detik; konsol menunggu 56
	nobody        = 65534
)

var tunnelURL = regexp.MustCompile(`https://[a-z0-9]+(?:-[a-z0-9]+)+\.trycloudflare\.com`)

// tunnels menjalankan satu cloudflared per port HTTP yang dipublikasikan.
type tunnels struct {
	start     func(*exec.Cmd) (<-chan unix.WaitStatus, error)
	bin, home string
	live      func(ctx context.Context, url string) bool // published, diganti oleh tes

	mu    sync.Mutex
	ports map[int]*tunnel
}

type tunnel struct {
	url  string
	proc *os.Process
}

// open idempoten: port yang sudah terbuka memakai alamat yang sama.
func (t *tunnels) open(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("Port harus antara 1 dan 65535.")
	}
	// Satu per satu: permintaan kembar menunggu, bukan membuat dua terowongan.
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ports[port] != nil {
		return nil
	}
	if len(t.ports) >= maxTunnels {
		return fmt.Errorf("Paling banyak %d port per sandbox. Tutup salah satu dulu.", maxTunnels)
	}
	if err := os.MkdirAll(t.home, 0o755); err != nil {
		return err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	// HOME kosong: quick tunnel menolak jalan bila ada berkas konfigurasi cloudflared.
	cmd := exec.Command(t.bin, "tunnel", "--no-autoupdate", "--url", fmt.Sprintf("http://127.0.0.1:%d", port))
	cmd.Dir, cmd.Env, cmd.Stderr = t.home, []string{"HOME=" + t.home}, pw
	if os.Getuid() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: nobody, Gid: nobody}}
	}
	done, err := t.start(cmd)
	pw.Close()
	if err != nil {
		pr.Close()
		return err
	}
	ready := make(chan string, 1)
	go func() {
		defer pr.Close()
		if u := readTunnelURL(pr); u != "" {
			ready <- u
		}
		_, _ = io.Copy(io.Discard, pr) // cloudflared berhenti bila log-nya tidak dibaca
	}()
	ctx, cancel := context.WithTimeout(context.Background(), tunnelTimeout)
	defer cancel()
	var url string
	select {
	case url = <-ready:
	case <-done:
		// Hampir selalu 429: Cloudflare membatasi pembuatan alamat per IP, yaitu per host.
		return errors.New("Cloudflare menolak, biasanya karena terlalu banyak alamat baru dari host ini. Coba lagi beberapa menit lagi.")
	case <-ctx.Done():
	}
	if url == "" || !t.live(ctx, url) {
		_ = cmd.Process.Kill()
		return errors.New("Cloudflare belum menyiapkan alamatnya. Coba lagi sebentar lagi.")
	}
	x := &tunnel{url: url, proc: cmd.Process}
	if t.ports == nil {
		t.ports = map[int]*tunnel{}
	}
	t.ports[port] = x
	go func() {
		<-done
		t.mu.Lock()
		if t.ports[port] == x {
			delete(t.ports, port)
		}
		t.mu.Unlock()
	}()
	return nil
}

type openPort struct {
	Port int    `json:"port"`
	URL  string `json:"url"`
}

func (t *tunnels) list() []openPort {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []openPort{}
	for p, x := range t.ports {
		out = append(out, openPort{p, x.url})
	}
	slices.SortFunc(out, func(a, b openPort) int { return a.Port - b.Port })
	return out
}

func (t *tunnels) close(port int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if x := t.ports[port]; x != nil {
		_ = x.proc.Kill()
		delete(t.ports, port)
	}
}

// readTunnelURL menunggu alamat dan koneksi pertama ke Cloudflare; sebelum itu alamatnya belum hidup.
func readTunnelURL(r io.Reader) string {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 256<<10)
	url := ""
	for sc.Scan() {
		if url == "" {
			url = tunnelURL.FindString(sc.Text())
		}
		if url != "" && strings.Contains(sc.Text(), "Registered tunnel connection") {
			return url
		}
	}
	return ""
}

// published menunggu alamat benar-benar bisa dibuka: namanya terbit di DNS, lalu tepi Cloudflare
// berhenti menjawab 530 (terowongan belum dikenal). Keduanya bisa makan puluhan detik.
func published(ctx context.Context, url string) bool {
	host := strings.TrimPrefix(url, "https://")
	hc := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			ip, err := lookup(ctx, host)
			if err != nil {
				return nil, err
			}
			return new(net.Dialer).DialContext(ctx, network, net.JoinHostPort(ip, "443"))
		}},
	}
	return answers(ctx, hc, url)
}

// answers mengulang sampai url dijawab selain 530. Jawaban 502 berarti terowongannya hidup,
// hanya server pengguna belum jalan.
func answers(ctx context.Context, hc *http.Client, url string) bool {
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
		if err != nil {
			return false
		}
		if resp, err := hc.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode != 530 {
				return true
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
}

// lookup bertanya ke server DNS trycloudflare.com sendiri: bertanya lewat resolver umum terlalu
// cepat membuat jawaban "tidak ada" tersimpan di sana dan ikut dilihat pengunjung.
func lookup(ctx context.Context, host string) (string, error) {
	r := net.DefaultResolver
	if ns, err := r.LookupNS(ctx, "trycloudflare.com"); err == nil && len(ns) > 0 {
		r = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, net.JoinHostPort(ns[0].Host, "53"))
		}}
	}
	ips, err := r.LookupIP(ctx, "ip4", host+".")
	if err != nil {
		return "", err
	}
	return ips[0].String(), nil
}
