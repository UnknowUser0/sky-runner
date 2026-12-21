// Package static berisi pemeriksaan statis atas file deploy (tanpa Docker).
package static

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// Aturan keras security-model §4.2: tidak ada mount docker.sock, tidak ada privileged.
func TestComposeHasNoDockerSocketOrPrivileged(t *testing.T) {
	for _, name := range []string{"docker-compose.yml", "docker-compose.build.yml"} {
		f, err := os.Open("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			if i := strings.Index(line, "#"); i >= 0 {
				line = line[:i] // komentar boleh menyebut docker.sock
			}
			if strings.Contains(line, "docker.sock") {
				t.Errorf("%s baris %d me-mount docker.sock: %q", name, n, sc.Text())
			}
			if strings.Contains(strings.ReplaceAll(line, " ", ""), "privileged:true") {
				t.Errorf("%s baris %d memakai privileged: %q", name, n, sc.Text())
			}
		}
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// Tanpa TLS di dalam stack: controller hanya boleh dipublikasikan ke 127.0.0.1
// secara default, dan port metrics (9100) tidak pernah dipublikasikan.
func TestComposeControllerExposure(t *testing.T) {
	b, err := os.ReadFile("../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"${SKY_HTTP_BIND:-127.0.0.1}:${SKY_HTTP_PORT:-8080}:8080"`) {
		t.Error("port controller harus default ke 127.0.0.1")
	}
	// image-builder dan Caddy sudah dihapus: base image dibangun CI rilis dan diunduh agent.
	for _, bad := range []string{":9100\"", "- \"9100", "\n  caddy:", "\n  image-builder:", "profiles: [build]", "SKY_STATE_DIR", "\nsecrets:\n", "/run/secrets/", "\n    build:\n      context: .\n      args:"} {
		if strings.Contains(s, bad) {
			t.Errorf("docker-compose.yml tidak boleh memuat %q", bad)
		}
	}
}

// Janji instalasi: operator hanya mengisi SKY_PUBLIC_URL. Variabel lain wajib punya
// default di compose, dan .env.example tidak boleh mewajibkan yang lain.
func TestOnlyPublicURLIsRequired(t *testing.T) {
	b, err := os.ReadFile("../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	for n, line := range strings.Split(string(b), "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if strings.Contains(line, ":?") && !strings.Contains(line, "SKY_PUBLIC_URL") {
			t.Errorf("docker-compose.yml baris %d mewajibkan variabel selain SKY_PUBLIC_URL: %q", n+1, line)
		}
	}
	e, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	var active []string
	for _, line := range strings.Split(string(e), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			active = append(active, strings.SplitN(line, "=", 2)[0])
		}
	}
	if len(active) != 1 || active[0] != "SKY_PUBLIC_URL" {
		t.Errorf(".env.example hanya boleh berisi SKY_PUBLIC_URL yang aktif, dapat %v", active)
	}
}
