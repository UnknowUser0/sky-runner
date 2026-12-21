// Package config membaca konfigurasi controller dari environment dan secret file.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Secret menyimpan nilai rahasia. LogValue/String sengaja tidak pernah
// mengembalikan isinya, supaya secret tidak bocor lewat log atau %v.
type Secret struct{ v string }

func (s Secret) Reveal() string { return s.v }
func (Secret) String() string   { return "[REDACTED]" }
func (Secret) GoString() string { return "[REDACTED]" }

// Controller adalah konfigurasi proses `sky-runner serve`.
type Controller struct {
	ListenAddr string
	// MetricsAddr: listener terpisah untuk /metrics, hanya untuk jaringan internal
	// (tidak dipublikasikan ke host dan tidak lewat reverse proxy).
	MetricsAddr string
	// PublicURL: alamat https control plane seperti dilihat GitHub dan host agent,
	// mis. https://runner.contoh.com. Dipakai untuk perintah pemasangan agent dan
	// cek Origin. Kosong = diturunkan dari header request (Host, X-Forwarded-Proto).
	PublicURL string
	// TrustedProxies: CIDR reverse proxy yang X-Forwarded-For-nya dipercaya.
	// Kosong = loopback + jaringan privat (httpx.DefaultTrustedProxies); "none" = tidak ada.
	TrustedProxies string
	// sky-agent yang diunduh installer host agent (lihat agentapi.Artifacts).
	AgentBinary string
	// Base image VM yang diunduh setiap host agent sendiri. Versi kosong = ikut
	// versi rilis controller; URL boleh memuat {version}.
	BaseImageVersion string
	BaseImageURL     string
	// Cek rilis terbaru di GitHub untuk pemberitahuan di konsol (SKY_UPDATE_CHECK=off mematikan).
	UpdateCheck bool
	UpdateRepo  string
	DatabaseURL Secret // berisi password, jadi diperlakukan sebagai secret
	LabelsFile  string
	LogLevel    string

	GitHubAppID      int64
	GitHubAPIURL     string
	GitHubAPIVersion string
	// WebhookSecret dan AppPrivateKey opsional: bila file ada, kredensial GitHub App
	// dipakai dari sini (instalasi lama); bila tidak, admin mengisinya di konsol web.
	WebhookSecret Secret
	AppPrivateKey Secret // PEM
	// MasterKey mengenkripsi kredensial yang disimpan di database.
	MasterKey Secret
}

// LoadController membaca env. Secret dibaca dari file (*_FILE), bukan env,
// supaya tidak terlihat di `docker inspect` atau /proc/<pid>/environ.
func LoadController() (*Controller, error) {
	var errs []error
	c := &Controller{
		ListenAddr:       env("SKY_LISTEN_ADDR", ":8080"),
		MetricsAddr:      env("SKY_METRICS_ADDR", ":9100"),
		TrustedProxies:   os.Getenv("SKY_TRUSTED_PROXIES"),
		LabelsFile:       env("SKY_LABELS_FILE", "/etc/sky-runner/labels.yaml"),
		AgentBinary:      env("SKY_AGENT_BINARY", "/sky-agent"),
		BaseImageVersion: os.Getenv("SKY_BASE_IMAGE_VERSION"),
		UpdateCheck:      !strings.EqualFold(os.Getenv("SKY_UPDATE_CHECK"), "off"),
		UpdateRepo:       env("SKY_UPDATE_REPO", "UnknowUser0/sky-runner"),
		BaseImageURL:     env("SKY_BASE_IMAGE_URL", "https://github.com/UnknowUser0/sky-runner/releases/download/{version}"),
		LogLevel:         env("SKY_LOG_LEVEL", "info"),
		GitHubAPIURL:     strings.TrimRight(env("GITHUB_API_URL", "https://api.github.com"), "/"),
		GitHubAPIVersion: env("GITHUB_API_VERSION", "2026-03-10"), // perlu dicek ulang tiap rilis
	}

	if pu := strings.TrimRight(os.Getenv("SKY_PUBLIC_URL"), "/"); pu != "" {
		u, err := url.Parse(pu)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			errs = append(errs, fmt.Errorf("SKY_PUBLIC_URL %q harus berbentuk https://domain tanpa path", pu))
		} else {
			c.PublicURL = pu
		}
	}

	// GITHUB_APP_ID opsional (kosong = diisi lewat konsol web).
	if v := os.Getenv("GITHUB_APP_ID"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			errs = append(errs, errors.New("GITHUB_APP_ID harus berupa angka positif"))
		}
		c.GitHubAppID = id
	}

	dbPass, err := ReadSecretFile(env("SKY_DB_PASSWORD_FILE", "/secrets/controller_db_password"))
	if err != nil {
		errs = append(errs, err)
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(env("POSTGRES_USER", "skyrunner"), dbPass.Reveal()),
		Host:     env("SKY_DB_HOST", "postgres:5432"),
		Path:     "/" + env("POSTGRES_DB", "skyrunner"),
		RawQuery: "sslmode=" + env("SKY_DB_SSLMODE", "disable"), // jaringan internal Compose
	}
	c.DatabaseURL = Secret{u.String()}

	if c.MasterKey, err = ReadSecretFile(env("SKY_MASTER_KEY_FILE", "/secrets/master_key")); err != nil {
		errs = append(errs, err)
	}
	// Kredensial GitHub App dari file hanya dipakai bila GITHUB_APP_ID dan keduanya ada.
	if c.GitHubAppID > 0 {
		if c.WebhookSecret, err = ReadSecretFile(env("SKY_WEBHOOK_SECRET_FILE", "/secrets/webhook_secret")); err != nil {
			errs = append(errs, err)
		}
		if c.AppPrivateKey, err = ReadSecretFile(env("SKY_APP_PRIVATE_KEY_FILE", "/secrets/github_app_private_key")); err != nil {
			errs = append(errs, err)
		}
	}
	return c, errors.Join(errs...)
}

func fileNonEmpty(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Size() > 0 }

// ReadSecretFile membaca secret dan menolak file yang bisa dibaca "other"
// (mode xx4/xx6/xx7). Secret yang world-readable dianggap salah konfigurasi.
func ReadSecretFile(path string) (Secret, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return Secret{}, fmt.Errorf("secret %s: %w", path, err)
	}
	if fi.Mode().Perm()&0o007 != 0 {
		return Secret{}, fmt.Errorf("secret %s: mode %04o terlalu terbuka, gunakan 0400 atau 0440", path, fi.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Secret{}, fmt.Errorf("secret %s: %w", path, err)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return Secret{}, fmt.Errorf("secret %s kosong", path)
	}
	return Secret{v}, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
