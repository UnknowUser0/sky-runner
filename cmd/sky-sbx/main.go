// sky-sbx menghubungkan komputer pengguna ke sandbox sky-runner: SSH dan penerusan port.
// SSH-nya memakai program `ssh` di komputer itu; CLI hanya menyediakan jalurnya (perintah proxy).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/coder/websocket"

	"github.com/UnknowUser0/sky-runner/internal/relay"
)

const usage = `Pemakaian:
  sky-sbx login [--server <alamat konsol>]   masuk, disetujui lewat browser
  sky-sbx list                               daftar sandbox Anda
  sky-sbx ssh <nama> [perintah...]           buka shell, atau jalankan satu perintah
  sky-sbx forward <nama> <port>...           teruskan port ke komputer ini
  sky-sbx version

Setelah login, ssh, scp, dan editor bisa langsung memakai: ssh sbx_ID@sky-sbx
Contoh port: 3000 (nomor yang sama), 8080:80 (8080 di komputer ini, 80 di sandbox).
`

// defaultServer dipakai bila login tanpa --server.
const defaultServer = "https://runner.skyxserver.com"

var version = "dev" // diisi saat rilis

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	stop()
	var ex *exec.ExitError
	switch {
	case errors.As(err, &ex):
		os.Exit(max(ex.ExitCode(), 1)) // kode keluar perintah di sandbox
	case err != nil:
		fmt.Fprintln(os.Stderr, "sky-sbx:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	cmd := ""
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch {
	case cmd == "login" && len(args) == 0:
		return login(ctx, defaultServer)
	case cmd == "login" && len(args) == 2 && args[0] == "--server":
		return login(ctx, args[1])
	case cmd == "login" && len(args) == 1 && !strings.HasPrefix(args[0], "-"): // bentuk lama
		return login(ctx, args[0])
	case cmd == "version" && len(args) == 0:
		fmt.Println(version)
		return nil
	}
	var do func(*client) error
	switch {
	case cmd == "list" && len(args) == 0:
		do = func(c *client) error { return c.list(ctx) }
	case cmd == "ssh" && len(args) >= 1:
		do = func(c *client) error { return c.ssh(ctx, args[0], args[1:]) }
	case cmd == "forward" && len(args) >= 2:
		do = func(c *client) error { return c.forward(ctx, args[0], args[1:]) }
	case cmd == "proxy" && len(args) == 1: // dipanggil oleh ssh
		do = func(c *client) error { return c.proxy(ctx, args[0]) }
	default:
		fmt.Fprint(os.Stderr, usage)
		return errors.New("perintah tidak dikenal atau kurang lengkap")
	}
	c, err := load()
	if err != nil {
		return err
	}
	return do(c)
}

// --- konfigurasi dan API -------------------------------------------------------------

type client struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	dir   string
}

func configDir() (string, error) {
	d, err := os.UserConfigDir()
	dir := filepath.Join(d, "sky-sbx")
	if _, e := os.Stat(dir); errors.Is(e, os.ErrNotExist) {
		_ = os.Rename(filepath.Join(d, "sky-sandbox-cli"), dir) // nama sebelum v0.7.0
	}
	return dir, err
}

func load() (*client, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	c := &client{dir: dir}
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("belum masuk; jalankan: sky-sbx login")
	}
	if err == nil {
		err = json.Unmarshal(b, c)
	}
	return c, err
}

func (c *client) save() error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	p := filepath.Join(c.dir, "config.json")
	if err := os.WriteFile(p+".baru", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".baru", p)
}

func (c *client) keyPath() string { return filepath.Join(c.dir, "id_ed25519") }

// apiError: jawaban server yang bukan 2xx.
type apiError struct {
	status int
	msg    string
}

func (e *apiError) Error() string { return e.msg }

func (c *client) api(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+"/api/cli/v1"+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &e)
		switch {
		case res.StatusCode == http.StatusUnauthorized:
			e.Error = "izin perangkat ini habis atau dicabut; jalankan perintah login lagi"
		case e.Error == "":
			e.Error = "server menjawab " + res.Status
		}
		return &apiError{res.StatusCode, e.Error}
	}
	if json.Unmarshal(b, out) != nil {
		return errors.New("jawaban server tidak dikenal; periksa alamat konsolnya")
	}
	return nil
}

// --- login ---------------------------------------------------------------------------

// consoleURL menerima alamat halaman mana pun di konsol.
func consoleURL(s string) (string, error) {
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("alamat konsol tidak valid; contoh: https://runner.contoh.com")
	}
	return u.Scheme + "://" + u.Host, nil
}

func login(ctx context.Context, addr string) error {
	base, err := consoleURL(addr)
	if err != nil {
		return err
	}
	fmt.Println("Masuk ke", base)
	if strings.HasPrefix(base, "http://") {
		fmt.Fprintln(os.Stderr, "Peringatan: alamat ini tidak memakai HTTPS, jadi izin masuk bisa disadap di jaringan.")
	}
	dir, err := configDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	c := &client{URL: base, dir: dir}
	if _, err := os.Stat(c.keyPath()); errors.Is(err, os.ErrNotExist) {
		if out, err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", c.keyPath()).CombinedOutput(); err != nil {
			return fmt.Errorf("membuat kunci SSH (butuh OpenSSH): %w %s", err, out)
		}
	}
	pub, err := os.ReadFile(c.keyPath() + ".pub")
	if err != nil {
		return err
	}
	f := strings.Fields(string(pub))
	if len(f) < 2 {
		return errors.New("kunci SSH rusak: " + c.keyPath() + ".pub")
	}
	host, _ := os.Hostname()
	if host == "" {
		host = runtime.GOOS
	}
	var in struct{ Code, Secret, URL string }
	if err := c.api(ctx, "POST", "/login", map[string]string{"device": host, "key": f[0] + " " + f[1]}, &in); err != nil {
		return err
	}
	fmt.Printf("Kode: %s\nSetujui di browser: %s\nMenunggu persetujuan...\n", in.Code, in.URL)
	openBrowser(in.URL)
	for {
		if !sleep(ctx, 2*time.Second) {
			return errors.New("dibatalkan")
		}
		var p struct{ Token string }
		err := c.api(ctx, "POST", "/login/poll", map[string]string{"secret": in.Secret}, &p)
		var ae *apiError
		if errors.As(err, &ae) && ae.status < 500 && ae.status != http.StatusTooManyRequests {
			return err
		}
		if err == nil && p.Token != "" {
			c.Token = p.Token
			if err := c.save(); err != nil {
				return err
			}
			fmt.Println("Berhasil masuk. Coba: sky-sbx list")
			if err := c.setupSSH(); err != nil {
				fmt.Fprintf(os.Stderr, "ssh sbx_ID@%s belum bisa dipakai: %v\nPerintah sky-sbx ssh tetap berfungsi.\n", sshHost, err)
			}
			return nil
		}
	}
}

// openBrowser: gagal pun tidak apa-apa, alamatnya sudah tercetak.
func openBrowser(u string) {
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return
	}
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		_ = exec.Command("open", u).Start()
	default:
		_ = exec.Command("xdg-open", u).Start()
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// --- sandbox -------------------------------------------------------------------------

type sandbox struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Status   string     `json:"status"`
	Hours    *int       `json:"idle_hours"` // null = tidak pernah tidur
	SleepAt  *time.Time `json:"sleep_at"`
	DeleteAt *time.Time `json:"delete_at"`
}

// next menjelaskan apa yang terjadi bila sandbox dibiarkan.
func (b sandbox) next(now time.Time) string {
	left := func(t time.Time) string {
		d := max(t.Sub(now), 0)
		if d >= 48*time.Hour {
			return fmt.Sprintf("%d hari", int(d.Hours())/24)
		}
		return fmt.Sprintf("%d jam %d menit", int(d.Hours()), int(d.Minutes())%60)
	}
	switch {
	case b.Status == "sleeping" && b.DeleteAt != nil:
		return "dihapus dalam " + left(*b.DeleteAt)
	case b.Status == "running" && b.SleepAt != nil:
		return "tidur dalam " + left(*b.SleepAt)
	case b.Status == "running" && b.Hours == nil:
		return "tidak pernah tidur"
	}
	return "-"
}

func (c *client) sandboxes(ctx context.Context) ([]sandbox, error) {
	var r struct{ Items []sandbox }
	err := c.api(ctx, "GET", "/sandboxes", nil, &r)
	return r.Items, err
}

func (c *client) list(ctx context.Context) error {
	l, err := c.sandboxes(ctx)
	if err != nil {
		return err
	}
	if len(l) == 0 {
		fmt.Println("Belum ada sandbox. Buat di", c.URL+"/dashboard#/sandboxes")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAMA\tSSH\tKEADAAN\tBILA DIBIARKAN")
	for _, b := range l {
		state, ok := map[string]string{"running": "menyala", "suspending": "mulai tidur", "sleeping": "tidur", "stopping": "sedang dihapus"}[b.Status]
		if !ok {
			state = "disiapkan"
		}
		fmt.Fprintf(w, "%s\tssh %s@%s\t%s\t%s\n", b.Name, sshName(b.ID), sshHost, state, b.next(time.Now()))
	}
	return w.Flush()
}

var errNoSandbox = errors.New("sandbox tidak ditemukan; lihat: sky-sbx list")

// session memasang kunci perangkat ini di sandbox, lalu menjalankan ssh dengan kunci host yang
// dilaporkan server, sehingga tidak ada pertanyaan "percayai host ini?".
func (c *client) session(ctx context.Context, name string, opts, command []string, interactive bool) error {
	l, err := c.sandboxes(ctx)
	if err != nil {
		return err
	}
	id := ""
	for _, b := range l {
		if b.Name == name && b.Status != "stopping" {
			id = b.ID
		}
	}
	if id == "" {
		return errNoSandbox
	}
	k, err := c.authorize(ctx, id)
	if err != nil {
		return err
	}
	exe, err := exePath()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "sky-sandbox-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	conf, known := filepath.Join(tmp, "config"), filepath.Join(tmp, "known_hosts")
	if err := errors.Join(
		os.WriteFile(known, []byte(id+" "+k.HostKey+"\n"), 0o600),
		os.WriteFile(conf, []byte(sshConfig(exe, c.keyPath(), known, id)), 0o600),
	); err != nil {
		return err
	}
	args := append(append([]string{"-F", conf}, opts...), id)
	args = append(args, command...)
	var cmd *exec.Cmd
	if interactive {
		cmd = exec.Command("ssh", args...) // Ctrl+C milik program di sandbox, jangan mematikan ssh
		cmd.Stdin = os.Stdin
	} else {
		cmd = exec.CommandContext(ctx, "ssh", args...)
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

var sshUser = "runner" // diganti oleh tes

type sshAccess struct {
	HostKey string `json:"host_key"`
	User    string `json:"user"` // kosong: image host belum mengenal nama sbx_ID
}

// authorize memasang kunci perangkat ini di sandbox dan mengambil kunci host-nya. Server membangunkan
// sandbox yang tidur; selama belum menyala ia menjawab 425.
func (c *client) authorize(ctx context.Context, id string) (k sshAccess, err error) {
	for first := true; ; first = false {
		err = c.api(ctx, "POST", "/sandboxes/"+url.PathEscape(id)+"/ssh", nil, &k)
		var ae *apiError
		if !errors.As(err, &ae) || ae.status != http.StatusTooEarly {
			return k, err
		}
		if first {
			fmt.Fprintln(os.Stderr, "Menunggu sandbox menyala. Bila host-nya penuh, ini menunggu sampai ada tempat. Ctrl+C untuk berhenti.")
		}
		if !sleep(ctx, time.Second) {
			return k, ctx.Err()
		}
	}
}

// exePath: alamat di PATH lebih dulu, karena Homebrew menaruh binary di folder yang berganti tiap versi.
func exePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := exec.LookPath("sky-sbx"); err == nil {
		a, e1 := os.Stat(p)
		b, e2 := os.Stat(exe)
		if e1 == nil && e2 == nil && os.SameFile(a, b) {
			return filepath.Abs(p)
		}
	}
	return exe, nil
}

// quoteSSH: ssh membaca % sebagai penanda, dan spasi memisahkan nilai kecuali di dalam tanda kutip.
func quoteSSH(p string) string {
	return `"` + strings.ReplaceAll(filepath.ToSlash(p), "%", "%%") + `"`
}

// sshConfig menggantikan setelan ssh milik pengguna (~/.ssh/config). Berkas, bukan argumen: ssh dari
// Windows dan dari Git Bash membaca tanda kutip di argumen dengan cara berbeda.
func sshConfig(exe, key, known, id string) string {
	q := quoteSSH
	return strings.Join([]string{
		"User " + sshUser,
		"ProxyCommand " + q(exe) + " proxy " + id,
		"IdentityFile " + q(key),
		"UserKnownHostsFile " + q(known),
		"HostKeyAlias " + id,
		"StrictHostKeyChecking yes",
		"UpdateHostKeys no",
		"IdentitiesOnly yes",
		"BatchMode yes",
		"ExitOnForwardFailure yes",
		"ServerAliveInterval 15",
		"LogLevel ERROR",
	}, "\n") + "\n"
}

func (c *client) ssh(ctx context.Context, name string, command []string) error {
	return c.session(ctx, name, nil, command, true)
}

// parseForward: "3000" atau "8080:80" (lokal:sandbox).
func parseForward(s string) (local, remote int, err error) {
	l, r, ok := strings.Cut(s, ":")
	if !ok {
		r = l
	}
	local, e1 := strconv.Atoi(l)
	remote, e2 := strconv.Atoi(r)
	if e1 != nil || e2 != nil || min(local, remote) < 1 || max(local, remote) > 65535 {
		return 0, 0, fmt.Errorf("port %q tidak valid; contoh: 3000 atau 8080:80", s)
	}
	return local, remote, nil
}

func (c *client) forward(ctx context.Context, name string, ports []string) error {
	opts := []string{"-N"}
	for _, p := range ports {
		local, remote, err := parseForward(p)
		if err != nil {
			return err
		}
		// Diperiksa di sini supaya port yang terpakai tidak dikira koneksi putus dan dicoba terus.
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", local))
		if err != nil {
			return fmt.Errorf("port %d di komputer ini tidak bisa dipakai; pilih yang lain, misalnya %d:%d", local, local%60000+1024, remote)
		}
		l.Close()
		opts = append(opts, "-L", fmt.Sprintf("127.0.0.1:%d:localhost:%d", local, remote))
		fmt.Printf("127.0.0.1:%d diteruskan ke port %d di %s\n", local, remote, name)
	}
	fmt.Println("Tekan Ctrl+C untuk berhenti.")
	return keep(ctx, time.Second, func() error { return c.session(ctx, name, opts, nil, false) })
}

// keep menyambung ulang sampai dihentikan, atau sampai mencoba lagi tidak ada gunanya.
func keep(ctx context.Context, first time.Duration, connect func() error) error {
	wait := first
	for {
		start := time.Now()
		err := connect()
		var ae *apiError
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, errNoSandbox), errors.Is(err, exec.ErrNotFound),
			errors.As(err, &ae) && (ae.status == http.StatusUnauthorized || ae.status == http.StatusNotFound):
			return err
		}
		if time.Since(start) > time.Minute {
			wait = first
		}
		fmt.Fprintf(os.Stderr, "Terputus (%v). Menyambung lagi...\n", err)
		if !sleep(ctx, wait) {
			return nil
		}
		wait = min(wait*2, 15*time.Second)
	}
}

// proxy: jalur ssh ke sshd di sandbox lewat WebSocket.
func (c *client) proxy(ctx context.Context, id string) error {
	if strings.HasPrefix(id, "sbx_") { // ssh sbx_ID@sky-sbx
		var err error
		if id, err = c.prepare(ctx, id); err != nil {
			return err
		}
	}
	dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ws, res, err := websocket.Dial(dctx, c.URL+"/api/cli/v1/sandboxes/"+url.PathEscape(id)+"/ssh",
		&websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + c.Token}}})
	if err != nil {
		if res != nil {
			return errors.New("server menolak sambungan: " + res.Status)
		}
		return err
	}
	conn := relay.NetConn(ws)
	defer conn.Close()
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		conn.Close()
	}()
	_, err = io.Copy(os.Stdout, conn)
	var ce websocket.CloseError
	if errors.As(err, &ce) && ce.Reason != "" {
		return errors.New(ce.Reason)
	}
	return nil
}
