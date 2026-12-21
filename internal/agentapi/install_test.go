package agentapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	skyrunner "github.com/UnknowUser0/sky-runner"
)

func TestInstaller(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("GET /install/{name}", &Installer{Files: skyrunner.InstallFiles, Names: skyrunner.InstallNames})
	for name := range skyrunner.InstallNames {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/install/"+name, nil))
		if rec.Code != 200 || rec.Body.Len() == 0 {
			t.Fatalf("%s: %d", name, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/install/agent.sh", nil))
	if !strings.HasPrefix(rec.Body.String(), "#!/usr/bin/env bash") {
		t.Fatal("agent.sh bukan skrip pemasang")
	}
	for _, bad := range []string{"install-agent.sh", "..%2Fgo.mod", "init-secrets.sh"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/install/"+bad, nil))
		if rec.Code != 404 {
			t.Fatalf("%s harus 404, dapat %d", bad, rec.Code)
		}
	}
}
