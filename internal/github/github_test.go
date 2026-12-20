package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testKey(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
}

func TestAppJWTVerifies(t *testing.T) {
	k, p := testKey(t)
	c, err := New(42, p, "http://x", "2026-03-10")
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return time.Unix(1_800_000_000, 0) }
	jwt, err := c.appJWT()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt = %q", jwt)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	if err := rsa.VerifyPKCS1v15(&k.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
		t.Fatalf("signature: %v", err)
	}
	var claims struct {
		Iat, Exp int64
		Iss      string
	}
	b, _ := base64.RawURLEncoding.DecodeString(parts[1])
	_ = json.Unmarshal(b, &claims)
	if claims.Iss != "42" || claims.Exp-claims.Iat > 600 || claims.Iat != 1_800_000_000-60 {
		t.Fatalf("claims = %+v", claims)
	}
}

// Server tiruan GitHub: token instalasi + generate-jitconfig + delete runner.
func TestJITFlowAgainstMock(t *testing.T) {
	_, p := testKey(t)
	var tokenCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /app/installations/7/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ey") {
			http.Error(w, "jwt", 401)
			return
		}
		tokenCalls.Add(1)
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"token":"ghs_test","expires_at":"` + time.Now().Add(time.Hour).Format(time.RFC3339) + `"}`))
	})
	mux.HandleFunc("POST /orgs/acme/actions/runners/generate-jitconfig", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghs_test" || r.Header.Get("X-GitHub-Api-Version") != "2026-03-10" {
			http.Error(w, "auth", 401)
			return
		}
		var req JITRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Name != "sr-h1-abc" || req.RunnerGroupID != 1 || len(req.Labels) != 1 || req.Labels[0] != "sky-runner-small" {
			http.Error(w, "bad body", 422)
			return
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"runner":{"id":99,"name":"sr-h1-abc"},"encoded_jit_config":"ZW5j"}`))
	})
	mux.HandleFunc("DELETE /repos/me/app/actions/runners/99", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("DELETE /repos/me/app/actions/runners/100", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) })
	mux.HandleFunc("DELETE /repos/me/app/actions/runners/101", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c, err := New(1, p, srv.URL, "2026-03-10")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	org := Scope{InstallationID: 7, Org: "acme"}
	jit, err := c.GenerateJITConfig(ctx, org, JITRequest{Name: "sr-h1-abc", RunnerGroupID: 1, Labels: []string{"sky-runner-small"}})
	if err != nil || jit.Runner.ID != 99 || jit.EncodedJITConfig != "ZW5j" {
		t.Fatalf("jit = %+v, %v", jit, err)
	}
	if _, err := c.GenerateJITConfig(ctx, org, JITRequest{Name: "sr-h1-abc", RunnerGroupID: 1, Labels: []string{"x"}}); !IsStatus(err, 422) {
		t.Fatalf("want 422, got %v", err)
	}
	if n := tokenCalls.Load(); n != 1 {
		t.Fatalf("token harus di-cache, dipanggil %d kali", n)
	}

	repo := Scope{InstallationID: 7, Repo: "me/app"}
	if err := c.DeleteRunner(ctx, repo, 99); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteRunner(ctx, repo, 100); err != nil {
		t.Fatalf("404 harus dianggap sukses: %v", err)
	}
	if err := c.DeleteRunner(ctx, repo, 101); err == nil {
		t.Fatal("500 harus error")
	}
}

func TestIsFromFork(t *testing.T) {
	var same, fork, none WorkflowRun
	_ = json.Unmarshal([]byte(`{"event":"pull_request","head_repository":{"full_name":"acme/app"},"repository":{"full_name":"acme/app"}}`), &same)
	_ = json.Unmarshal([]byte(`{"event":"pull_request","head_repository":{"full_name":"evil/app","fork":true},"repository":{"full_name":"acme/app"}}`), &fork)
	_ = json.Unmarshal([]byte(`{"event":"push","repository":{"full_name":"acme/app"}}`), &none)
	if same.IsFromFork() || !fork.IsFromFork() || none.IsFromFork() {
		t.Fatal("deteksi fork salah")
	}
}
