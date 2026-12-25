package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/relay"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/coder/websocket"
)

const testKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ7c1mB0m3yJm0c7r5Yq9mB0m3yJm0c7r5Yq9mB0m3yJ"

// fakeVM meniru isi sandbox: port kendali menjawab JSON, port lain mengembalikan apa yang dikirim.
type fakeVM struct{}

func (*fakeVM) Open(_ context.Context, host, vm string, port int) (net.Conn, error) {
	if host != "h-1" || !strings.HasPrefix(vm, "sb-") {
		return nil, relay.ErrOffline
	}
	a, b := net.Pipe()
	go func() {
		defer b.Close()
		if port != relay.PortControl {
			_, _ = io.Copy(b, b)
			return
		}
		line, _ := bufio.NewReader(b).ReadBytes('\n')
		var req struct {
			Op, Key, User string
			Port          int
		}
		_ = json.Unmarshal(line, &req)
		switch {
		case req.Op == "key" && req.Key == testKey:
			_, _ = fmt.Fprintf(b, `{"host_key":"%s sandbox","user":%q}`+"\n", testKey, req.User)
		case req.Op == "close":
			_, _ = io.WriteString(b, `{"ports":[]}`+"\n")
		case req.Port == 6666: // guest jahat
			_, _ = io.WriteString(b, `{"ports":[{"port":6666,"url":"https://jahat.example/?x=.trycloudflare.com"}]}`+"\n")
		case req.Port == 7777:
			_, _ = io.WriteString(b, `{"error":"Cloudflare tidak menjawab."}`+"\n")
		default:
			_, _ = fmt.Fprintf(b, `{"ports":[{"port":%d,"url":"https://satu-dua.trycloudflare.com"}]}`+"\n", req.Port)
		}
	}()
	return a, nil
}

// people: admin dan dua pengguna biasa; pengguna pertama punya satu sandbox yang berjalan.
func people(t *testing.T) (srv *httptest.Server, st *store.Store, admin, ani, budi *client, aniID int64) {
	srv, _, st = newConsole(t)
	ctx := context.Background()
	login := func(name, role string) (*client, int64) {
		u, err := st.CreateUser(ctx, name, "x", role)
		if err != nil {
			t.Fatal(err)
		}
		tok, err := st.CreateSession(ctx, u.ID, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return &client{t: t, srv: srv, jar: []*http.Cookie{{Name: cookieName, Value: tok}}}, u.ID
	}
	admin, _ = login("admin@x.co", "admin")
	ani, aniID = login("ani@x.co", "user")
	budi, _ = login("budi@x.co", "user")
	if _, err := st.Pool.Exec(ctx, `INSERT INTO hosts (id, name, token_hash, vcpu_total, memory_mib_total, disk_gib_total) VALUES ('h-1', 'h', '\x00', 8, 16384, 200)`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `INSERT INTO sandboxes (id, user_id, host_id, name, image, vcpu, memory_mib, disk_gib, status, idle_minutes, active_at)
		VALUES ('sb-a', $1, 'h-1', 'coba', 'linux-x64', 1, 2048, 10, 'running', 60, now() - interval '30 minutes')`, aniID); err != nil {
		t.Fatal(err)
	}
	return
}

func dial(srv *httptest.Server, path string, hdr http.Header) (*websocket.Conn, int) {
	ws, resp, err := websocket.Dial(context.Background(), srv.URL+path, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		if resp == nil {
			return nil, 0
		}
		return nil, resp.StatusCode
	}
	return ws, 101
}

func echoes(t *testing.T, ws *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ws.Write(ctx, websocket.MessageBinary, []byte("halo")); err != nil {
		t.Fatal(err)
	}
	if _, b, err := ws.Read(ctx); err != nil || string(b) != "halo" {
		t.Fatalf("%q %v", b, err)
	}
}

func closes(t *testing.T, ws *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := ws.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatalf("sesi seharusnya diputus: %v", err)
	}
}

func TestTerminalAuth(t *testing.T) {
	srv, st, admin, ani, budi, aniID := people(t)
	hdr := func(c *client, origin string) http.Header {
		h := http.Header{}
		if c != nil {
			h.Set("Cookie", cookieName+"="+c.jar[0].Value)
		}
		if origin != "" {
			h.Set("Origin", origin)
		}
		return h
	}
	const path = "/api/v1/me/sandboxes/sb-a/terminal"
	for name, x := range map[string]struct {
		h    http.Header
		want int
	}{
		"tanpa login":   {hdr(nil, srv.URL), 401},
		"pengguna lain": {hdr(budi, srv.URL), 404},
		"admin":         {hdr(admin, srv.URL), 404},
		"origin asing":  {hdr(ani, "https://jahat.example"), 403},
		"tanpa origin":  {hdr(ani, ""), 403},
		"pemilik":       {hdr(ani, srv.URL), 101},
		"origin 'null'": {hdr(ani, "null"), 403},
		"origin mirip":  {hdr(ani, srv.URL+".jahat.example"), 403},
		"skema lain":    {hdr(ani, strings.Replace(srv.URL, "http", "ftp", 1)), 101}, // host-nya sama
	} {
		ws, code := dial(srv, path, x.h)
		if code != x.want {
			t.Errorf("%s = %d, mau %d", name, code, x.want)
		}
		if ws != nil {
			echoes(t, ws)
			ws.CloseNow()
		}
	}
	// Logout menutup terminal yang sedang terbuka.
	ws, _ := dial(srv, path, hdr(ani, srv.URL))
	time.Sleep(150 * time.Millisecond)
	echoes(t, ws) // beberapa pemeriksaan sudah lewat, sesi yang sah tetap hidup
	if b, err := st.UserSandbox(context.Background(), aniID, "sb-a"); err != nil || time.Until(*b.SleepAt) < 59*time.Minute {
		t.Fatalf("terminal yang terbuka harus menunda tidur: %+v %v", b, err)
	}
	if err := st.DeleteSession(context.Background(), ani.jar[0].Value); err != nil {
		t.Fatal(err)
	}
	closes(t, ws)
}

func TestSandboxAPI(t *testing.T) {
	_, st, admin, ani, budi, _ := people(t)
	code, out, _ := ani.do("GET", "/api/v1/me/sandboxes", nil)
	if items, _ := out["items"].([]any); code != 200 || len(items) != 1 || out["enabled"] != false {
		t.Fatalf("%d %v", code, out)
	}
	if code, out, _ := ani.do("POST", "/api/v1/me/sandboxes", map[string]any{"name": "dua", "size": "small", "hours": 1}); code != 409 || out["error"] != store.ErrSandboxOff.Error() {
		t.Fatalf("%d %v", code, out)
	}
	set := store.SandboxSettings{VCPU: 4, MemoryMiB: 8192, DiskGiB: 100, PerUser: 2}
	if code, _, _ := ani.do("PUT", "/api/v1/sandboxes/settings", set); code != 403 {
		t.Fatalf("pengguna mengubah jatah = %d", code)
	}
	if code, _, _ := admin.do("PUT", "/api/v1/sandboxes/settings", set); code != 200 {
		t.Fatal(code)
	}
	if code, out, _ := ani.do("POST", "/api/v1/me/sandboxes", map[string]any{"name": "dua", "size": "small", "hours": 1}); code != 409 || out["error"] != store.ErrSandboxHost.Error() {
		t.Fatalf("%d %v", code, out)
	}
	if code, out, _ := admin.do("GET", "/api/v1/sandboxes", nil); code != 200 || out["total"] != float64(1) || strings.Contains(fmt.Sprint(out), "trycloudflare") {
		t.Fatalf("%d %v", code, out)
	}

	port := func(c *client, method, p string) (int, string) {
		code, out, _ := c.do(method, "/api/v1/me/sandboxes/sb-a/ports/"+p, nil)
		return code, fmt.Sprint(out)
	}
	for _, x := range []struct {
		c       *client
		m, p    string
		code    int
		contain string
	}{
		{ani, "POST", "3000", 200, "https://satu-dua.trycloudflare.com"},
		{budi, "POST", "3000", 404, ""},
		{admin, "POST", "3000", 404, ""},
		{ani, "POST", "0", 400, ""},
		{ani, "POST", "65536", 400, ""},
		{ani, "POST", "a", 400, ""},
		{ani, "POST", "6666", 409, "tidak menjawab"},
		{ani, "POST", "7777", 409, "Cloudflare tidak menjawab"},
	} {
		if code, s := port(x.c, x.m, x.p); code != x.code || !strings.Contains(s, x.contain) {
			t.Errorf("%s port %s = %d %s", x.m, x.p, code, s)
		}
	}
	ctx := context.Background()
	b, err := st.UserSandboxes(ctx, 2)
	if err != nil || len(b) != 1 || len(b[0].Ports) != 1 || b[0].Ports[0].Port != 3000 {
		t.Fatalf("%+v %v", b, err)
	}
	if code, s := port(ani, "DELETE", "3000"); code != 200 || !strings.Contains(s, "ports:[]") {
		t.Fatal(code, s)
	}

	waking := func(c *client) bool {
		if code, _, _ := c.do("POST", "/api/v1/me/sandboxes/sb-a/wake", nil); code != 200 {
			t.Fatal(code)
		}
		b, err := st.UserSandbox(ctx, 2, "sb-a")
		if err != nil {
			t.Fatal(err)
		}
		return b.Waking
	}
	_, _ = st.Pool.Exec(ctx, `UPDATE sandboxes SET status = 'sleeping', slept_at = now()`)
	if waking(budi) || !waking(ani) {
		t.Fatal("hanya pemiliknya yang bisa membangunkan")
	}
	if code, _ := port(ani, "POST", "3000"); code != 409 {
		t.Fatal("port dibuka selagi tidur", code)
	}
	// Jeda. Yang tidak pernah tidur tidak boleh bangun sendiri sesudahnya.
	running := func(agent string) {
		_, _ = st.Pool.Exec(ctx, `UPDATE hosts SET agent_version = $1`, agent)
		_, _ = st.Pool.Exec(ctx, `UPDATE sandboxes SET status = 'running', idle_minutes = NULL, failure_reason = NULL, wake_requested_at = NULL`)
	}
	pause := func(c *client, path string) int {
		code, _, _ := c.do("POST", "/api/v1"+path+"/sb-a/pause", nil)
		return code
	}
	running("v0.7.0")
	if code := pause(ani, "/me/sandboxes"); code != 409 {
		t.Fatal("agent lama tidak bisa tidur", code)
	}
	running("v0.10.0")
	if code := pause(budi, "/me/sandboxes"); code != 409 {
		t.Fatal("sandbox orang lain dijeda", code)
	}
	if code := pause(ani, "/sandboxes"); code != 403 {
		t.Fatal("route admin terbuka", code)
	}
	for _, x := range []struct {
		c    *client
		path string
	}{{ani, "/me/sandboxes"}, {admin, "/sandboxes"}} {
		running("v0.10.0")
		if code := pause(x.c, x.path); code != 200 {
			t.Fatal(x.path, code)
		}
		_, _ = st.Pool.Exec(ctx, `UPDATE sandboxes SET status = 'sleeping', slept_at = now() WHERE status = 'suspending'`)
		b, err := st.UserSandbox(ctx, 2, "sb-a")
		if err != nil || b.Status != "sleeping" || !b.Paused || b.Waking || b.WakeFail {
			t.Fatalf("%s: %+v %v", x.path, b, err)
		}
		if !waking(ani) {
			t.Fatal("yang dijeda tidak bisa dibangunkan")
		}
		if b, _ := st.UserSandbox(ctx, 2, "sb-a"); b.Paused {
			t.Fatal("masih dijeda setelah diminta bangun")
		}
	}

	if code, _, _ := budi.do("DELETE", "/api/v1/me/sandboxes/sb-a", nil); code != 404 {
		t.Fatal("sandbox orang lain bisa dihapus")
	}
	if code, _, _ := budi.do("DELETE", "/api/v1/sandboxes/sb-a", nil); code != 403 {
		t.Fatal("route admin terbuka")
	}
	if code, _, _ := ani.do("DELETE", "/api/v1/me/sandboxes/sb-a", nil); code != 200 {
		t.Fatal(code)
	}
	if code, _ := port(ani, "POST", "3000"); code != 409 {
		t.Fatal("sandbox yang sedang dihapus tidak bisa dipakai")
	}
}

func TestCLILogin(t *testing.T) {
	srv, st, _, ani, budi, _ := people(t)
	anon := &client{t: t, srv: srv}
	// Skrip pemasang menyebut alamat konsol ini, bukan server bawaan.
	for name, set := range map[string]string{"sky-sbx.sh": "\nSERVER=" + srv.URL + " ", "sky-sbx.ps1": "$server = '" + srv.URL + "'"} {
		res, err := http.Get(srv.URL + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(b), set) || strings.Contains(string(b), "\r") {
			t.Fatalf("%s = %d %.300s", name, res.StatusCode, b)
		}
	}
	for _, bad := range []map[string]any{{"device": "", "key": testKey}, {"device": "laptop", "key": "ssh-rsa AAAA"}, {"device": "laptop", "key": testKey + "\ncommand=x"}} {
		if code, _, _ := anon.do("POST", "/api/cli/v1/login", bad); code != 400 {
			t.Fatalf("%v = %d", bad, code)
		}
	}
	_, out, _ := anon.do("POST", "/api/cli/v1/login", map[string]any{"device": "laptop", "key": testKey})
	code, secret := out["code"].(string), out["secret"].(string)
	if !strings.HasSuffix(out["url"].(string), "/dashboard#/cli/"+code) || strings.Contains(out["url"].(string), secret) {
		t.Fatalf("%v", out)
	}
	poll := func() (int, map[string]any) {
		c, o, _ := anon.do("POST", "/api/cli/v1/login/poll", map[string]any{"secret": secret})
		return c, o
	}
	if c, o := poll(); c != 200 || o["pending"] != true {
		t.Fatal(c, o)
	}
	if c, _, _ := anon.do("POST", "/api/v1/me/cli/login/"+code, nil); c != 401 {
		t.Fatal("persetujuan tanpa login")
	}
	if c, o, _ := ani.do("GET", "/api/v1/me/cli/login/"+code, nil); c != 200 || o["device"] != "laptop" {
		t.Fatal(c, o)
	}
	if c, o := poll(); o["pending"] != true {
		t.Fatal("melihat saja tidak boleh menyetujui", c, o)
	}
	if c, _, _ := ani.do("POST", "/api/v1/me/cli/login/"+code, nil, "Origin", "https://jahat.example"); c != 403 {
		t.Fatal("persetujuan lintas situs")
	}
	if c, _, _ := ani.do("POST", "/api/v1/me/cli/login/"+strings.ToLower(code), nil); c != 200 {
		t.Fatal(c)
	}
	if c, _, _ := budi.do("POST", "/api/v1/me/cli/login/"+code, nil); c != 404 {
		t.Fatal("kode dipakai dua kali")
	}
	_, o := poll()
	tok, _ := o["token"].(string)
	if tok == "" {
		t.Fatal(o)
	}
	if c, _ := poll(); c != 410 {
		t.Fatal("rahasia dipakai dua kali", c)
	}

	auth := []string{"Authorization", "Bearer " + tok}
	if c, o, _ := anon.do("GET", "/api/cli/v1/sandboxes", nil, auth...); c != 200 || len(o["items"].([]any)) != 1 {
		t.Fatal(c, o)
	}
	if c, _, _ := ani.do("GET", "/api/cli/v1/sandboxes", nil); c != 401 {
		t.Fatal("cookie diterima di API CLI")
	}
	if c, _, _ := anon.do("GET", "/api/v1/me/sandboxes", nil, auth...); c != 401 {
		t.Fatal("token CLI diterima di API konsol")
	}
	if c, _, _ := (&client{t: t, srv: srv, jar: []*http.Cookie{{Name: cookieName, Value: tok}}}).do("GET", "/api/v1/me", nil); c != 401 {
		t.Fatal("token CLI diterima sebagai cookie")
	}
	if c, o, _ := anon.do("POST", "/api/cli/v1/sandboxes/sb-a/ssh", nil, auth...); c != 200 || o["host_key"] != testKey || o["user"] != "sbx_a" {
		t.Fatal(c, o)
	}
	if c, _, _ := anon.do("POST", "/api/cli/v1/sandboxes/sb-lain/ssh", nil, auth...); c != 404 {
		t.Fatal(c)
	}
	// SSH ke sandbox yang tidur membangunkannya dan menunggu; bila lama, sky-sbx diminta mengulang.
	defer func(d time.Duration) { wakeWait = d }(wakeWait)
	wakeWait = 600 * time.Millisecond
	set := func(sql string) {
		if _, err := st.Pool.Exec(context.Background(), `UPDATE sandboxes SET `+sql); err != nil {
			t.Error(err)
		}
	}
	set(`status = 'sleeping', slept_at = now()`)
	if c, o, _ := anon.do("POST", "/api/cli/v1/sandboxes/sb-a/ssh", nil, auth...); c != 425 || o["error"] != store.ErrSandboxWait.Error() {
		t.Fatal(c, o)
	}
	wakeWait = 5 * time.Second
	time.AfterFunc(200*time.Millisecond, func() { set(`failure_reason = 'boot: macet', wake_requested_at = NULL`) })
	if c, o, _ := anon.do("POST", "/api/cli/v1/sandboxes/sb-a/ssh", nil, auth...); c != 409 || o["error"] != store.ErrSandboxWake.Error() {
		t.Fatal(c, o)
	}
	time.AfterFunc(200*time.Millisecond, func() { set(`status = 'running'`) })
	if c, o, _ := anon.do("POST", "/api/cli/v1/sandboxes/sb-a/ssh", nil, auth...); c != 200 || o["host_key"] != testKey {
		t.Fatal(c, o)
	}
	h := http.Header{"Authorization": {"Bearer " + tok}}
	ws, c := dial(srv, "/api/cli/v1/sandboxes/sb-a/ssh", h)
	if c != 101 {
		t.Fatal(c)
	}
	echoes(t, ws)
	_, o, _ = ani.do("GET", "/api/v1/me/cli", nil)
	id := fmt.Sprint(o["items"].([]any)[0].(map[string]any)["id"])
	if c, _, _ := budi.do("DELETE", "/api/v1/me/cli/"+id, nil); c != 404 {
		t.Fatal("perangkat orang lain bisa dicabut")
	}
	if c, _, _ := ani.do("DELETE", "/api/v1/me/cli/"+id, nil); c != 200 {
		t.Fatal(c)
	}
	closes(t, ws)
	if _, c := dial(srv, "/api/cli/v1/sandboxes/sb-a/ssh", h); c != 401 {
		t.Fatal("token yang dicabut masih berlaku", c)
	}

	// Token kedaluwarsa, dan login yang dibiarkan 10 menit.
	tok, _ = st.CreateCLIToken(context.Background(), 2, "x", testKey)
	_, _ = st.Pool.Exec(context.Background(), `UPDATE cli_tokens SET expires_at = now() - interval '1 second'`)
	if _, _, err := st.CLITokenUser(context.Background(), tok); err != store.ErrNotFound {
		t.Fatal(err)
	}
	var l cliLogins
	kode, rahasia, _ := l.add("laptop", testKey)
	l.m[rahasia].expires = time.Now().Add(-time.Second)
	if _, ok := l.approve(kode, 1); ok {
		t.Fatal("kode kedaluwarsa diterima")
	}
	if _, ok := l.take(rahasia); ok {
		t.Fatal("rahasia kedaluwarsa diterima")
	}
}
