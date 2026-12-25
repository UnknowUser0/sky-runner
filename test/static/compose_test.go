// Package static berisi pemeriksaan statis atas file deploy (tanpa Docker).
package static

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readCompose(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// codeLines mengembalikan baris compose tanpa komentar.
func codeLines(s string) []string {
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		if j := strings.Index(l, "#"); j >= 0 {
			ls[i] = l[:j]
		}
	}
	return ls
}

// Aturan keras security-model §4.2: tidak ada mount docker.sock, tidak ada privileged.
func TestComposeHasNoDockerSocketOrPrivileged(t *testing.T) {
	for n, line := range codeLines(readCompose(t)) {
		if strings.Contains(line, "docker.sock") {
			t.Errorf("baris %d me-mount docker.sock: %q", n+1, line)
		}
		if strings.Contains(strings.ReplaceAll(line, " ", ""), "privileged:true") {
			t.Errorf("baris %d memakai privileged: %q", n+1, line)
		}
	}
}

// Tanpa TLS di dalam stack: controller hanya boleh dipublikasikan ke 127.0.0.1
// secara default, dan port metrics (9100) tidak pernah dipublikasikan.
func TestComposeControllerExposure(t *testing.T) {
	s := readCompose(t)
	if !strings.Contains(s, `"${SKY_HTTP_BIND:-127.0.0.1}:${SKY_HTTP_PORT:-8080}:8080"`) {
		t.Error("port controller harus default ke 127.0.0.1")
	}
	for _, bad := range []string{":9100:", "- \"9100", "\n  caddy:", "\n  image-builder:", "\n  secrets-init:", "\n    build:"} {
		if strings.Contains(s, bad) {
			t.Errorf("docker-compose.yml tidak boleh memuat %q", bad)
		}
	}
}

// Redis tanpa password, jadi harus tetap di jaringan internal dan tanpa port di host.
func TestComposeRedisIsInternal(t *testing.T) {
	s := strings.ReplaceAll(readCompose(t), "\r\n", "\n")
	_, s, ok := strings.Cut(s, "\n  redis:\n")
	if !ok {
		t.Fatal("service redis tidak ada")
	}
	s, _, _ = strings.Cut(s, "\n\n")
	if !strings.Contains(s, "networks: [backend]") || strings.Contains(s, "ports:") {
		t.Errorf("redis harus hanya di jaringan backend tanpa ports:\n%s", s)
	}
}

// Dokploy: tidak boleh ada path host. Satu-satunya mount yang boleh adalah volume
// Docker bernama; konfigurasi ditanam lewat configs.content, bukan configs.file.
func TestComposeHasNoHostPaths(t *testing.T) {
	mount := regexp.MustCompile(`^\s+- ([^\s:]+):/`)
	named := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	for n, line := range codeLines(readCompose(t)) {
		if m := mount.FindStringSubmatch(line); m != nil && !named.MatchString(m[1]) {
			t.Errorf("baris %d me-mount path/variabel, bukan volume bernama: %q", n+1, line)
		}
		if strings.Contains(line, "SKY_SECRETS_DIR") || strings.Contains(line, "SKY_LABELS_FILE") ||
			regexp.MustCompile(`^\s+file:`).MatchString(line) {
			t.Errorf("baris %d memakai path host: %q", n+1, line)
		}
	}
}

// Konfigurasi yang ditetapkan di kode tidak boleh bisa diatur lewat compose/.env,
// dan kredensial GitHub App hidup di database.
func TestComposeHasNoCodeOnlySettings(t *testing.T) {
	s := readCompose(t)
	for _, bad := range []string{"GITHUB_APP_ID", "GITHUB_API_URL", "GITHUB_API_VERSION", "SKY_UPDATE_CHECK", "SKY_BASE_IMAGE_URL", "SKY_BASE_IMAGE_VERSION"} {
		if strings.Contains(s, bad) {
			t.Errorf("docker-compose.yml tidak boleh memuat %s", bad)
		}
	}
}

// Yang wajib diisi operator: SKY_PUBLIC_URL dan POSTGRES_PASSWORD, tidak ada lagi.
func TestOnlyRequiredVariables(t *testing.T) {
	for n, line := range codeLines(readCompose(t)) {
		if strings.Contains(line, ":?") && !strings.Contains(line, "SKY_PUBLIC_URL") && !strings.Contains(line, "POSTGRES_PASSWORD") {
			t.Errorf("baris %d mewajibkan variabel lain: %q", n+1, line)
		}
	}
	e, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"SKY_VERSION": true, "SKY_PUBLIC_URL": true, "SKY_HTTP_BIND": true, "SKY_HTTP_PORT": true,
		"POSTGRES_DB": true, "POSTGRES_USER": true, "POSTGRES_PASSWORD": true, "GRAFANA_ADMIN_USER": true, "GRAFANA_ADMIN_PASSWORD": true,
		"SKY_SMTP_HOST": true, "SKY_SMTP_PORT": true, "SKY_SMTP_USER": true, "SKY_SMTP_PASSWORD": true, "SKY_SMTP_FROM": true,
		"SKY_S3_ENDPOINT": true, "SKY_S3_BUCKET": true, "SKY_S3_REGION": true, "SKY_S3_ACCESS_KEY": true, "SKY_S3_SECRET_KEY": true}
	for _, line := range strings.Split(string(e), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			if k := strings.SplitN(line, "=", 2)[0]; !allowed[k] {
				t.Errorf(".env.example memuat variabel tak terdaftar %q", k)
			}
		}
	}
}
