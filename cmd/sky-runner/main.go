// Command sky-runner adalah controller (subcommand serve) sekaligus CLI admin.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	skyrunner "github.com/UnknowUser0/sky-runner"
	"github.com/UnknowUser0/sky-runner/internal/agentapi"
	"github.com/UnknowUser0/sky-runner/internal/cache"
	"github.com/UnknowUser0/sky-runner/internal/config"
	"github.com/UnknowUser0/sky-runner/internal/db"
	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/ghconf"
	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/httpx"
	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/mailer"
	"github.com/UnknowUser0/sky-runner/internal/reconcile"
	"github.com/UnknowUser0/sky-runner/internal/relay"
	"github.com/UnknowUser0/sky-runner/internal/s3"
	"github.com/UnknowUser0/sky-runner/internal/secretbox"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/update"
	"github.com/UnknowUser0/sky-runner/internal/web"
	"github.com/UnknowUser0/sky-runner/internal/webhook"
)

var version = "dev" // diisi -ldflags saat build

const usage = `sky-runner: self-hosted ephemeral GitHub Actions runner

Pemakaian:
  sky-runner serve         jalankan controller (migrasi otomatis saat start)
  sky-runner migrate       jalankan migrasi lalu keluar
  sky-runner healthcheck   cek /readyz lokal (dipakai healthcheck Docker)
  sky-runner host join-token [--ttl 1h] [--name nama]
                           buat token sekali pakai untuk mendaftarkan host agent
  sky-runner status        ringkasan antrean, VM, host, kapasitas
  sky-runner jobs [--limit 30] [--tenant ID]
  sky-runner hosts [drain|undrain|revoke <id|nama>]
                           drain = berhenti menerima job baru, VM berjalan dibiarkan selesai
  sky-runner tenants [set <installation-id> --max-parallel N --max-jobs-per-day N
                      --max-minutes-per-day N --max-job-timeout N --allow-fork-jobs BOOL
                      --runner-group-id N --suspended BOOL]
  sky-runner logs <job-id> riwayat VM sebuah job
  sky-runner users [set-password <email>] | [set-email <lama> <baru>] | [set-super <email>]  daftar akun / reset password (stdin) / ganti email / pindah super admin
  sky-runner doctor        cek konfigurasi, database, host, dan GitHub App
  sky-runner version

Perintah admin dijalankan di container controller:
  docker compose exec controller /sky-runner status
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "migrate":
		err = migrateOnly()
	case "healthcheck":
		err = healthcheck()
	case "host":
		err = hostCmd(os.Args[2:])
	case "status":
		err = cmdStatus(os.Args[2:])
	case "jobs":
		err = cmdJobs(os.Args[2:])
	case "hosts":
		err = cmdHosts(os.Args[2:])
	case "tenants":
		err = cmdTenants(os.Args[2:])
	case "users":
		err = cmdUsers(os.Args[2:])
	case "logs":
		err = cmdLogs(os.Args[2:])
	case "doctor":
		err = cmdDoctor(os.Args[2:])
	case "version":
		fmt.Println(version)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

func migrateOnly() error {
	cfg, err := config.LoadController()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Migrate(ctx, pool, newLogger(cfg.LogLevel))
}

func serve() error {
	cfg, err := config.LoadController()
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	if cfg.TrustedProxies != "" {
		if err := httpx.SetTrustedProxies(cfg.TrustedProxies); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Postgres bisa belum siap sesaat setelah `compose up`; coba ulang sebentar.
	var pool *pgxpool.Pool
	for attempt := 1; ; attempt++ {
		p, err := db.Connect(ctx, cfg.DatabaseURL.Reveal())
		if err == nil {
			if err = db.Migrate(ctx, p, log); err != nil {
				p.Close()
				return err
			}
			pool = p
			break
		}
		if attempt == 10 || ctx.Err() != nil {
			return err
		}
		log.Warn("database belum siap, mencoba lagi", "attempt", attempt, "err", err)
		time.Sleep(time.Duration(attempt) * time.Second)
	}
	defer pool.Close()

	st := store.New(pool)
	// Label runs-on ada di database (diatur di konsol). Pemasangan pertama: isi dari file bawaan.
	if rows, err := st.Labels(ctx); err != nil {
		return err
	} else if len(rows) == 0 {
		seed, err := labels.Load(cfg.LabelsFile)
		if err != nil {
			return err
		}
		if err := st.SeedLabels(ctx, seed.Sizes()); err != nil {
			return err
		}
	}
	ls, err := st.LabelSet(ctx)
	if err != nil {
		return err
	}
	lh := labels.NewHolder(ls)
	// Kredensial GitHub App dari database (diisi admin di konsol web). Bila belum ada,
	// controller tetap jalan dan UI mengarahkan admin ke halaman pengaturan GitHub.
	box, err := secretbox.New(cfg.MasterKey.Reveal())
	if err != nil {
		return err
	}
	gh := &github.Holder{}
	ghc := &ghconf.Manager{Store: st, Box: box, Holder: gh, APIURL: cfg.GitHubAPIURL, APIVersion: cfg.GitHubAPIVersion}
	if err := ghc.Load(ctx); err != nil {
		return err
	}

	// Redis hanya cache: bila mati, konsol tetap berjalan langsung dari database.
	ca, err := cache.New(cfg.RedisURL.Reveal(), log)
	if err != nil {
		return err
	}
	defer ca.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(c); err != nil {
			http.Error(w, "database tidak siap", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	// GitHub mengirim dari sedikit IP; batas longgar, tujuannya meredam banjir request palsu.
	hook := &webhook.Handler{SecretFunc: ghc.WebhookSecret, Labels: lh, Store: st, Log: log}
	mux.Handle("POST /webhook", httpx.NewLimiter(1200, time.Minute).Wrap(hook))
	forges := &forge.Manager{Store: st, Box: box, Labels: lh, Log: log}
	mux.Handle("POST /webhook/{id}", httpx.NewLimiter(1200, time.Minute).Wrap(forges))
	arts := &agentapi.Artifacts{AgentBinary: cfg.AgentBinary}
	base := baseImage(cfg.BaseImageVersion, cfg.BaseImageURL, version, skyrunner.ImageVersion)
	log.Info("base image untuk agent", "version", base.Version, "url", base.URL)
	hub := relay.NewHub(log)
	var backups *agentapi.Backups
	if cfg.S3Endpoint != "" {
		bucket, err := s3.New(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3Region, cfg.S3AccessKey, cfg.S3SecretKey.Reveal())
		if err != nil {
			return err
		}
		backups, st.Backups = &agentapi.Backups{Store: st, Bucket: bucket, ImageURL: cfg.BaseImageURL}, true
		go func() { // kunci atau nama bucket yang salah terlihat di sini, bukan baru saat ada sandbox yang tidur
			if _, err := bucket.List(ctx, "cek/"); err != nil {
				log.Error("penyimpanan cadangan sandbox tidak bisa dibaca; periksa SKY_S3_*", "err", err)
				return
			}
			log.Info("cadangan sandbox aktif", "endpoint", cfg.S3Endpoint, "bucket", cfg.S3Bucket)
		}()
	}
	(&agentapi.API{Relay: hub, Store: st, JIT: gh, Forges: forges, Log: log, Artifacts: arts, Base: base, Backups: backups}).Register(mux, httpx.NewLimiter(10, time.Minute).Wrap)
	// Skrip pemasang host agent (publik, tanpa secret) untuk perintah sekali jalan dari konsol.
	mux.Handle("GET /install/{name}", &agentapi.Installer{Files: skyrunner.InstallFiles, Names: skyrunner.InstallNames})
	// Cek pembaruan: hanya membaca rilis terbaru di GitHub, tidak memasang apa pun.
	chk := &update.Checker{Repo: cfg.UpdateRepo, Current: version, HTTP: &http.Client{Timeout: 30 * time.Second},
		Interval: time.Minute, Log: log,
		// Notifikasi tersimpan di database, lalu didorong ke konsol yang sedang terbuka. Sekali per versi.
		OnNew: func(ctx context.Context, r update.Release) error {
			return st.NotifyAdmins(ctx, "update", "info", "Versi baru tersedia: "+r.Version,
				"Anda memakai "+version+". Lihat catatan rilis sebelum memperbarui.", "#/settings/updates", "update:"+r.Version)
		}}
	if githubWebURL(cfg.GitHubAPIURL) == "https://github.com" { // token GitHub Enterprise tidak boleh dikirim ke github.com
		chk.Token = gh.AnyToken
	}
	go chk.Run(ctx)
	updates := chk.Status
	// /metrics di listener terpisah (SKY_METRICS_ADDR) yang tidak dipublikasikan
	// ke host, jadi tidak ikut terekspos lewat reverse proxy.
	metricsMux := http.NewServeMux()
	metricsMux.Handle("GET /metrics", &web.Metrics{R: st, Version: version, Log: log, Update: updates})
	// API JSON + UI web. Akun super admin dibuat lewat halaman setup saat database masih kosong.
	(&web.Console{Relay: hub, A: st, GH: ghc, Forges: forges, Cache: ca, Version: version, AgentVersion: skyrunner.AgentVersion, Log: log, Labels: lh, GitHubWebURL: githubWebURL(cfg.GitHubAPIURL),
		OAuth: &github.OAuth{WebURL: githubWebURL(cfg.GitHubAPIURL), APIURL: cfg.GitHubAPIURL, APIVersion: cfg.GitHubAPIVersion},
		Limit: httpx.NewLimiter(10, time.Minute).Wrap, Updates: updates, PublicURL: cfg.PublicURL,
		Mail: mailer.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword.Reveal(), From: cfg.SMTPFrom}}).Register(mux)

	rec := &reconcile.Reconciler{Store: st, GitHub: gh, Forges: forges, Log: log,
		HeartbeatTimeout: 90 * time.Second, BootTimeout: 5 * time.Minute, IdleTimeout: 10 * time.Minute}
	if backups != nil {
		rec.PurgeBackups = backups.Purge
	}
	go rec.Run(ctx, 30*time.Second)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second, // long-poll agent (tahap 3) dibatasi 25 detik
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	msrv := &http.Server{Addr: cfg.MetricsAddr, Handler: metricsMux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() {
		if err := msrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listener metrics berhenti", "addr", cfg.MetricsAddr, "err", err)
		}
	}()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = msrv.Shutdown(shutdownCtx)
		_ = srv.Shutdown(shutdownCtx)
	}()

	if cfg.PublicURL == "" {
		log.Warn("SKY_PUBLIC_URL kosong: alamat untuk perintah pemasangan agent diambil dari header Host")
	}
	log.Info("controller berjalan", "addr", cfg.ListenAddr, "metrics", cfg.MetricsAddr, "public_url", cfg.PublicURL, "version", version, "github", ghc.Status().Configured, "labels", ls.Names())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("controller berhenti")
	return nil
}

// githubWebURL: alamat web GitHub dari alamat API (api.github.com -> github.com;
// GitHub Enterprise: https://host/api/v3 -> https://host).
func githubWebURL(api string) string {
	if strings.HasPrefix(api, "https://api.github.com") {
		return "https://github.com"
	}
	return strings.TrimSuffix(strings.TrimSuffix(api, "/"), "/api/v3")
}

// healthcheck dipakai Docker karena image scratch tidak punya curl/wget.
func healthcheck() error {
	addr := os.Getenv("SKY_LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + addr + "/readyz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("readyz: %s", resp.Status)
	}
	return nil
}

// hostCmd: `sky-runner host join-token [--ttl 1h] [--name nama]`. Dijalankan di container
// controller (docker compose exec), memakai koneksi database yang sama.
func hostCmd(args []string) error {
	if len(args) == 0 || args[0] != "join-token" {
		return errors.New("pemakaian: sky-runner host join-token [--ttl 1h] [--name nama]")
	}
	fs := flag.NewFlagSet("join-token", flag.ContinueOnError)
	ttl := fs.Duration("ttl", time.Hour, "masa berlaku token")
	hname := fs.String("name", "", "nama host yang akan dipakai (kosong = nama dari agent)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	cfg, err := config.LoadController()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return err
	}
	defer pool.Close()
	tok, err := store.New(pool).CreateJoinToken(ctx, *ttl, *hname)
	if err != nil {
		return err
	}
	fmt.Println(tok) // satu baris saja, supaya bisa dipakai di $(...)
	return nil
}

// baseImage menentukan versi base image yang diminta dari agent: SKY_BASE_IMAGE_VERSION
// bila diisi, selain itu image/VERSION yang ditanam di controller ini. Build dev tanpa
// versi eksplisit tidak mengatur base image (agent memakai image lokal).
func baseImage(explicit, urlTmpl, controllerVersion, imageVersion string) agentapi.BaseImage {
	v := explicit
	if v == "" && controllerVersion != "" && !strings.Contains(controllerVersion, "dev") {
		v = imageVersion
	}
	if v == "" {
		return agentapi.BaseImage{}
	}
	return agentapi.BaseImage{Version: v, URL: strings.ReplaceAll(urlTmpl, "{version}", v)}
}
