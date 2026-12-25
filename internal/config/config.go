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
	// Cek rilis terbaru di GitHub untuk pemberitahuan di konsol (tiap jam).
	UpdateRepo  string
	DatabaseURL Secret // berisi password, jadi diperlakukan sebagai secret
	// RedisURL: cache jawaban konsol, mis. redis://redis:6379/0. Kosong = cache di memori proses.
	RedisURL   Secret // bisa memuat password
	LabelsFile string
	LogLevel   string

	GitHubAPIURL     string
	GitHubAPIVersion string
	// MasterKey mengenkripsi kredensial GitHub App di database. Default = password
	// database (tidak ikut dump database); SKY_MASTER_KEY menimpanya.
	MasterKey Secret

	// SMTP untuk email undangan. Host atau From kosong = undangan tidak dikirim lewat
	// email (tautannya ditampilkan ke admin untuk disalin).
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword Secret
	SMTPFrom     string

	// Penyimpanan S3 (Cloudflare R2, AWS S3, MinIO) untuk cadangan sandbox. Endpoint kosong = tanpa cadangan.
	S3Endpoint  string
	S3Bucket    string
	S3Region    string
	S3AccessKey string
	S3SecretKey Secret
}

// LoadController membaca env. Kredensial GitHub App tidak di sini: diisi admin di
// konsol web dan disimpan terenkripsi di database. Alamat API GitHub, versi API,
// repo cek rilis, dan sumber base image ditetapkan di kode (konstanta di bawah).
func LoadController() (*Controller, error) {
	var errs []error
	c := &Controller{
		ListenAddr:       env("SKY_LISTEN_ADDR", ":8080"),
		MetricsAddr:      env("SKY_METRICS_ADDR", ":9100"),
		TrustedProxies:   os.Getenv("SKY_TRUSTED_PROXIES"),
		LabelsFile:       env("SKY_LABELS_FILE", "/etc/sky-runner/labels.yaml"),
		AgentBinary:      env("SKY_AGENT_BINARY", "/sky-agent"),
		BaseImageVersion: os.Getenv("SKY_BASE_IMAGE_VERSION"),
		UpdateRepo:       "UnknowUser0/sky-runner",
		BaseImageURL:     "https://github.com/UnknowUser0/sky-runner/releases/download/{version}",
		LogLevel:         env("SKY_LOG_LEVEL", "info"),
		RedisURL:         Secret{os.Getenv("SKY_REDIS_URL")},
		GitHubAPIURL:     "https://api.github.com",
		GitHubAPIVersion: "2026-03-10", // perlu dicek ulang tiap rilis
		SMTPHost:         os.Getenv("SKY_SMTP_HOST"),
		SMTPUser:         os.Getenv("SKY_SMTP_USER"),
		SMTPPassword:     Secret{os.Getenv("SKY_SMTP_PASSWORD")},
		SMTPFrom:         os.Getenv("SKY_SMTP_FROM"),
		SMTPPort:         587,
		S3Endpoint:       os.Getenv("SKY_S3_ENDPOINT"),
		S3Bucket:         os.Getenv("SKY_S3_BUCKET"),
		S3Region:         env("SKY_S3_REGION", "auto"),
		S3AccessKey:      os.Getenv("SKY_S3_ACCESS_KEY"),
		S3SecretKey:      Secret{os.Getenv("SKY_S3_SECRET_KEY")},
	}
	if set := c.S3Endpoint != ""; set != (c.S3Bucket != "") || set != (c.S3AccessKey != "") || set != (c.S3SecretKey.Reveal() != "") {
		errs = append(errs, errors.New("cadangan sandbox: isi SKY_S3_ENDPOINT, SKY_S3_BUCKET, SKY_S3_ACCESS_KEY, dan SKY_S3_SECRET_KEY, atau kosongkan keempatnya"))
	}
	if v := os.Getenv("SKY_SMTP_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("SKY_SMTP_PORT %q harus angka 1-65535", v))
		}
		c.SMTPPort = p
	}

	if pu := strings.TrimRight(os.Getenv("SKY_PUBLIC_URL"), "/"); pu != "" {
		u, err := url.Parse(pu)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			errs = append(errs, fmt.Errorf("SKY_PUBLIC_URL %q harus berbentuk https://domain tanpa path", pu))
		} else {
			c.PublicURL = pu
		}
	}

	dbPass := os.Getenv("POSTGRES_PASSWORD")
	if dbPass == "" {
		errs = append(errs, errors.New("POSTGRES_PASSWORD kosong: isi di .env"))
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(env("POSTGRES_USER", "skyrunner"), dbPass),
		Host:     env("SKY_DB_HOST", "postgres:5432"),
		Path:     "/" + env("POSTGRES_DB", "skyrunner"),
		RawQuery: "sslmode=" + env("SKY_DB_SSLMODE", "disable"), // jaringan internal Compose
	}
	c.DatabaseURL = Secret{u.String()}

	c.MasterKey = Secret{env("SKY_MASTER_KEY", dbPass)}
	return c, errors.Join(errs...)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
