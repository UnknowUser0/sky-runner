package github

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJobLogAndAccess(t *testing.T) {
	_, p := testKey(t)
	blob := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("token instalasi terkirim ke penyimpanan log")
		}
		_, _ = w.Write([]byte("baris 1\nbaris 2\n"))
	}))
	defer blob.Close()
	mux := http.NewServeMux()
	reply := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	mux.HandleFunc("POST /app/installations/7/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"token":"ghs_test","expires_at":"` + time.Now().Add(time.Hour).Format(time.RFC3339) + `"}`))
	})
	reply("GET /repos/me/app/actions/jobs/1", `{"status":"completed","steps":[{"number":1,"name":"Build","status":"completed","conclusion":"success"}]}`)
	mux.HandleFunc("GET /repos/me/app/actions/jobs/1/logs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(blob.URL, "127.0.0.1", "localhost", 1)+"/x", http.StatusFound)
	})
	reply("GET /repos/me/app/actions/jobs/2", `{"status":"in_progress","steps":[{"number":1,"name":"Build","status":"in_progress","conclusion":null}]}`)
	reply("GET /repos/me/app", `{"private":false,"visibility":"public"}`)
	reply("GET /repos/me/internal", `{"private":false,"visibility":"internal"}`)
	reply("GET /repos/me/app/collaborators/ani/permission", `{"permission":"read","user":{"id":5}}`)
	reply("GET /repos/me/app/collaborators/budi/permission", `{"permission":"none","user":{"id":6}}`)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := New(42, p, srv.URL, "2026-03-10")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if l, err := c.JobLog(ctx, 7, "me/app", 1); err != nil || !l.Ready || l.Log != "baris 1\nbaris 2\n" || l.Truncated || len(l.Steps) != 1 {
		t.Fatalf("log = %+v %v", l, err)
	}
	if l, err := c.JobLog(ctx, 7, "me/app", 2); err != nil || l.Ready || l.Steps[0].Status != "in_progress" {
		t.Fatalf("job berjalan = %+v %v", l, err)
	}
	if v, err := c.RepoPrivate(ctx, 7, "me/app"); err != nil || v {
		t.Fatalf("publik = %v %v", v, err)
	}
	if v, err := c.RepoPrivate(ctx, 7, "me/internal"); err != nil || !v {
		t.Fatalf("internal = %v %v", v, err)
	}
	for _, x := range []struct {
		login string
		id    int64
		want  bool
	}{{"ani", 5, true}, {"ani", 9, false}, {"budi", 6, false}, {"tidak-ada", 7, false}} {
		if v, err := c.CanReadRepo(ctx, 7, "me/app", x.login, x.id); err != nil || v != x.want {
			t.Fatalf("akses %s/%d = %v %v", x.login, x.id, v, err)
		}
	}
	tl := &tail{max: 10}
	for i := range 100 {
		_, _ = tl.Write([]byte{byte('0' + i%10), '\n'})
	}
	if s := string(tl.last()); s != "5\n6\n7\n8\n9\n" || !tl.cut {
		t.Fatalf("ujung = %q", s)
	}
}
