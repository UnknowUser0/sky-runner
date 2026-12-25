package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestForgeConnections(t *testing.T) {
	srv, _, _ := newConsole(t)
	c := &client{t: t, srv: srv}
	gitea := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "token benar":
			w.WriteHeader(401)
		case r.URL.Path == "/api/v1/orgs/tim":
			_, _ = io.WriteString(w, `{"name":"tim"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(gitea.Close)
	in := map[string]string{"kind": "gitea", "base_url": gitea.URL, "owner": "tim", "token": "benar"}
	if code, _, _ := c.do("POST", "/api/v1/forges", in); code != 401 {
		t.Fatalf("tanpa login = %d", code)
	}
	_, _, c.jar = c.do("POST", "/api/v1/setup", creds{"admin@contoh.com", "Password-Panjang1!"})
	if code, out, _ := c.do("POST", "/api/v1/forges", in); code != 200 {
		t.Fatalf("hubungkan = %d %v", code, out)
	}
	for k, v := range map[string]string{"kind": "lain", "base_url": "ftp://x", "owner": "", "token": "salah"} {
		bad := map[string]string{"kind": "gitea", "base_url": gitea.URL, "owner": "tim", "token": "benar"}
		bad[k] = v
		if code, out, _ := c.do("POST", "/api/v1/forges", bad); code != 400 {
			t.Errorf("%s=%q = %d %v, mau 400", k, v, code, out)
		}
	}
	_, out, _ := c.do("GET", "/api/v1/forges", nil)
	l := out["forges"].([]any)
	f := l[0].(map[string]any)
	if len(l) != 1 || !strings.HasSuffix(f["webhook_url"].(string), "/webhook/4503599627370496") || f["webhook_secret"] == "" || f["token"] != nil {
		t.Fatalf("daftar = %v", l)
	}
	if code, _, _ := c.do("DELETE", "/api/v1/forges/4503599627370496", nil); code != 200 {
		t.Fatalf("putuskan = %d", code)
	}
	if _, out, _ = c.do("GET", "/api/v1/forges", nil); len(out["forges"].([]any)) != 0 {
		t.Fatalf("masih terhubung: %v", out)
	}
}
