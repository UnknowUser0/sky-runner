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
	for _, bad := range []string{":9100\"", "- \"9100", "\n  caddy:", "\n    build:\n      context: .\n      args:"} {
		if strings.Contains(s, bad) {
			t.Errorf("docker-compose.yml tidak boleh memuat %q", bad)
		}
	}
}
