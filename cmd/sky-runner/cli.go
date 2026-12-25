package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/config"
	"github.com/UnknowUser0/sky-runner/internal/db"
	"github.com/UnknowUser0/sky-runner/internal/ghconf"
	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/secretbox"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/web"
)

// CLI admin dijalankan di dalam container controller, memakai koneksi database
// dan secret yang sama: `docker compose exec controller /sky-runner status`.
// Tidak ada API admin terpisah yang perlu diamankan.

func openStore() (*store.Store, *config.Controller, func(), error) {
	cfg, err := config.LoadController()
	if err != nil {
		return nil, nil, nil, err
	}
	pool, err := db.Connect(context.Background(), cfg.DatabaseURL.Reveal())
	if err != nil {
		return nil, nil, nil, err
	}
	return store.New(pool), cfg, pool.Close, nil
}

func table(w io.Writer, header string, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, header)
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
}

// counts mencetak map status sebagai "active 2, unhealthy 1" yang urut.
func counts(m map[string]int) string {
	if len(m) == 0 {
		return "-"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s %d", k, m[k])
	}
	return strings.Join(parts, ", ")
}

func ago(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return time.Since(*t).Round(time.Second).String()
}

func ts(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.UTC().Format("2006-01-02 15:04:05")
}

func cmdStatus(args []string) error {
	st, _, closeFn, err := openStore()
	if err != nil {
		return err
	}
	defer closeFn()
	o, err := st.Overview(context.Background())
	if err != nil {
		return err
	}
	fmt.Printf("Host:      %s\n", counts(o.HostsByStatus))
	fmt.Printf("VM aktif:  %s\n", counts(o.VMsByStatus))
	fmt.Printf("Antrean:   %d menunggu (tertua %.0f detik)\n", o.PendingRequests, o.OldestPendingSec)
	fmt.Printf("vCPU:      %d / %d terpakai\n", o.UsedVCPU, o.CapacityVCPU)
	fmt.Printf("Job 24 jam: %s\n", counts(o.JobsByStatus24h))
	fmt.Printf("Boot rata-rata 1 jam: %.1f detik, VM gagal/timeout 1 jam: %d\n", o.AvgBootSec1h, o.FailedVMs1h)
	return nil
}

func cmdJobs(args []string) error {
	fs := flag.NewFlagSet("jobs", flag.ContinueOnError)
	limit := fs.Int("limit", 30, "jumlah job")
	tenant := fs.Int64("tenant", 0, "filter installation id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, _, closeFn, err := openStore()
	if err != nil {
		return err
	}
	defer closeFn()
	jobs, err := st.RecentJobs(context.Background(), *limit, *tenant)
	if err != nil {
		return err
	}
	var rows [][]string
	for _, j := range jobs {
		note := j.Conclusion
		if j.RejectReason != "" {
			note = j.RejectReason
		}
		rows = append(rows, []string{strconv.FormatInt(j.ID, 10), j.Repo, j.Label, j.Status, note, j.VMID, j.Host, j.QueuedAt.UTC().Format("01-02 15:04")})
	}
	table(os.Stdout, "JOB\tREPO\tLABEL\tSTATUS\tKETERANGAN\tVM\tHOST\tMASUK (UTC)", rows)
	return nil
}

func cmdHosts(args []string) error {
	st, _, closeFn, err := openStore()
	if err != nil {
		return err
	}
	defer closeFn()
	ctx := context.Background()
	if len(args) == 2 && args[0] == "revoke" {
		if err := st.RevokeHost(ctx, args[1]); err != nil {
			return err
		}
		fmt.Printf("host %s dicabut; agent-nya tidak bisa lagi mengambil job. Hentikan service di host itu.\n", args[1])
		return nil
	}
	if len(args) == 2 && (args[0] == "drain" || args[0] == "undrain") {
		drain := args[0] == "drain"
		if err := st.SetHostDraining(ctx, args[1], drain); err != nil {
			return err
		}
		if drain {
			fmt.Printf("host %s tidak menerima job baru; VM yang berjalan dibiarkan selesai.\n", args[1])
		} else {
			fmt.Printf("host %s menerima job lagi.\n", args[1])
		}
		return nil
	}
	if len(args) > 0 {
		return errors.New("pemakaian: sky-runner hosts [drain|undrain|revoke <id|nama>]")
	}
	hosts, err := st.Hosts(ctx)
	if err != nil {
		return err
	}
	var rows [][]string
	for _, h := range hosts {
		rows = append(rows, []string{h.ID, h.Name, h.Status, strconv.Itoa(h.ActiveVMs),
			fmt.Sprintf("%d/%d", h.UsedVCPU, h.VCPU), strconv.Itoa(h.MemoryMiB), ago(h.LastHeartbeat), h.AgentVersion})
	}
	table(os.Stdout, "ID\tNAMA\tSTATUS\tVM\tVCPU\tRAM MiB\tHEARTBEAT\tAGENT", rows)
	return nil
}

// cmdUsers: daftar akun, reset password (baru dibaca dari stdin supaya tidak muncul di
// riwayat shell atau daftar proses), atau pindahkan super admin (hanya bisa dari server).
func cmdUsers(args []string) error {
	st, _, closeFn, err := openStore()
	if err != nil {
		return err
	}
	defer closeFn()
	ctx := context.Background()
	if len(args) == 2 && args[0] == "set-password" {
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		pw := strings.TrimRight(line, "\r\n")
		if p := web.PasswordProblem(pw); p != "" {
			return errors.New("password baru (baris pertama stdin): " + p)
		}
		hash, err := web.HashPassword(pw)
		if err != nil {
			return err
		}
		if err := st.SetUserPassword(ctx, args[1], hash); err != nil {
			return err
		}
		fmt.Println("password diganti; semua sesi user itu dicabut")
		return nil
	}
	if len(args) == 3 && args[0] == "set-email" {
		email := strings.ToLower(strings.TrimSpace(args[2]))
		if !strings.Contains(email, "@") {
			return errors.New("email tidak valid")
		}
		if err := st.SetUserEmail(ctx, args[1], email); err != nil {
			return err
		}
		fmt.Println("email diganti; masuk dengan email baru")
		return nil
	}
	if len(args) == 2 && args[0] == "set-super" {
		if err := st.SetSuperAdmin(ctx, args[1]); err != nil {
			return err
		}
		fmt.Println("super admin dipindahkan ke " + args[1])
		return nil
	}
	if len(args) > 0 {
		return errors.New("pemakaian: sky-runner users [set-password <email>] [set-email <lama> <email-baru>] [set-super <email>]")
	}
	us, err := st.ListUsers(ctx)
	if err != nil {
		return err
	}
	var rows [][]string
	for _, u := range us {
		role := u.Role
		if u.SuperAdmin {
			role = "super admin"
		}
		rows = append(rows, []string{strconv.FormatInt(u.ID, 10), u.Username, role})
	}
	table(os.Stdout, "ID\tEMAIL\tPERAN", rows)
	return nil
}

func cmdTenants(args []string) error {
	st, _, closeFn, err := openStore()
	if err != nil {
		return err
	}
	defer closeFn()
	ctx := context.Background()
	if len(args) >= 2 && args[0] == "set" {
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return errors.New("installation id harus angka")
		}
		fs := flag.NewFlagSet("tenants set", flag.ContinueOnError)
		var u store.TenantUpdate
		intFlag := func(dst **int, name, help string) {
			fs.Func(name, help, func(v string) error { n, err := strconv.Atoi(v); *dst = &n; return err })
		}
		intFlag(&u.MaxParallel, "max-parallel", "maksimum VM paralel")
		intFlag(&u.MaxJobs, "max-jobs-per-day", "maksimum job per hari (UTC)")
		intFlag(&u.MaxMinutes, "max-minutes-per-day", "maksimum menit VM per hari (UTC)")
		intFlag(&u.MaxTimeout, "max-job-timeout", "timeout job maksimum (menit)")
		fs.Func("runner-group-id", "runner group (instalasi organisasi)", func(v string) error {
			n, err := strconv.ParseInt(v, 10, 64)
			u.RunnerGroupID = &n
			return err
		})
		fs.Func("allow-fork-jobs", "true/false: izinkan job dari fork (risiko, lihat security-model)", func(v string) error {
			b, err := strconv.ParseBool(v)
			u.AllowForkJobs = &b
			return err
		})
		fs.Func("suspended", "true/false", func(v string) error { b, err := strconv.ParseBool(v); u.Suspended = &b; return err })
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if err := st.UpdateTenant(ctx, id, u); err != nil {
			return err
		}
		fmt.Println("tenant diperbarui")
		return nil
	}
	if len(args) > 0 {
		return errors.New("pemakaian: sky-runner tenants [set <installation-id> --max-parallel N ...]")
	}
	ts, err := st.Tenants(ctx)
	if err != nil {
		return err
	}
	var rows [][]string
	for _, t := range ts {
		state := "aktif"
		if t.Suspended {
			state = "ditangguhkan"
		}
		rows = append(rows, []string{strconv.FormatInt(t.InstallationID, 10), t.Login, t.Type, state,
			fmt.Sprintf("%d/%s", t.ActiveVMs, lim(t.MaxParallel)), fmt.Sprintf("%d/%s", t.JobsToday, lim(t.MaxJobs)),
			fmt.Sprintf("%.0f/%s", t.MinutesToday, lim(t.MaxMinutes)), strconv.FormatBool(t.AllowForkJobs)})
	}
	table(os.Stdout, "INSTALLATION\tAKUN\tTIPE\tSTATUS\tVM\tJOB HARI INI\tMENIT HARI INI\tFORK", rows)
	return nil
}

// lim menampilkan nilai limit; 0 berarti limit dimatikan.
func lim(n int) string {
	if n == 0 {
		return "tanpa batas"
	}
	return strconv.Itoa(n)
}

// cmdLogs menampilkan riwayat satu job. Log konsol guest ada di host agent.
func cmdLogs(args []string) error {
	if len(args) != 1 {
		return errors.New("pemakaian: sky-runner logs <job-id>")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return errors.New("job id harus angka (lihat `sky-runner jobs`)")
	}
	st, _, closeFn, err := openStore()
	if err != nil {
		return err
	}
	defer closeFn()
	j, vms, err := st.JobDetail(context.Background(), id)
	if err != nil {
		return err
	}
	fmt.Printf("Job %d  %s  label=%s  status=%s %s%s\n", j.ID, j.Repo, j.Label, j.Status, j.Conclusion, j.RejectReason)
	fmt.Printf("  masuk %s, mulai %s, selesai %s, runner %s\n", j.QueuedAt.UTC().Format("2006-01-02 15:04:05"), ts(j.StartedAt), ts(j.CompletedAt), j.VMID)
	if len(vms) == 0 {
		fmt.Println("  belum ada VM untuk job ini")
		return nil
	}
	var rows [][]string
	for _, v := range vms {
		rows = append(rows, []string{v.ID, v.Host, v.Status, v.CreatedAt.UTC().Format("15:04:05"), ts(v.BootedAt), ts(v.StartedAt), ts(v.DestroyedAt), v.FailureReason})
	}
	table(os.Stdout, "VM\tHOST\tSTATUS\tDIBUAT\tSIAP\tJOB MULAI\tDIHAPUS\tALASAN", rows)
	fmt.Println("\nLog konsol guest ada di host agent: /var/lib/sky-runner/logs/<vm>.log; log job ada di GitHub.")
	return nil
}

// cmdDoctor memeriksa konfigurasi dan kesehatan sistem dari sisi controller.
func cmdDoctor(args []string) error {
	fails := 0
	check := func(name string, err error, detail string) {
		if err != nil {
			fails++
			fmt.Printf("FAIL  %s: %v\n", name, err)
			return
		}
		fmt.Printf("PASS  %s %s\n", name, detail)
	}
	cfg, err := config.LoadController()
	check("konfigurasi dan secret", err, "")
	if err != nil {
		return errors.New("perbaiki konfigurasi dulu")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, cfg.DatabaseURL.Reveal())
	check("koneksi Postgres", err, "")
	if err != nil {
		pool = nil
	}
	if err == nil {
		defer pool.Close()
		var v string
		err = pool.QueryRow(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&v)
		check("migrasi", err, v)
		st := store.New(pool)
		ls, err := st.LabelSet(ctx)
		names := ""
		if ls != nil {
			names = strings.Join(ls.Names(), ", ")
		}
		check("label runs-on", err, names)
		if hosts, err := st.Hosts(ctx); err == nil {
			active := 0
			for _, h := range hosts {
				if h.Status == "active" {
					active++
				}
			}
			if active == 0 {
				check("host agent", errors.New("tidak ada host aktif: job akan menunggu (scripts/install-agent.sh)"), "")
			} else {
				check("host agent", nil, fmt.Sprintf("%d aktif dari %d", active, len(hosts)))
			}
		}
		if o, err := st.Overview(ctx); err == nil && o.OldestPendingSec > 300 {
			check("antrean", fmt.Errorf("request tertua menunggu %.0f detik: kapasitas kurang atau host mati", o.OldestPendingSec), "")
		} else if err == nil {
			check("antrean", nil, fmt.Sprintf("%d menunggu", o.PendingRequests))
		}
	}
	// Kredensial GitHub App dari database (diisi di konsol web).
	if pool != nil {
		box, berr := secretbox.New(cfg.MasterKey.Reveal())
		check("master key", berr, "")
		if berr == nil {
			h := &github.Holder{}
			m := &ghconf.Manager{Store: store.New(pool), Box: box, Holder: h, APIURL: cfg.GitHubAPIURL, APIVersion: cfg.GitHubAPIVersion}
			cerr := m.Load(ctx)
			switch {
			case cerr != nil:
				check("kredensial GitHub App", cerr, "")
			case !m.Status().Configured:
				check("GitHub App", errors.New("belum diisi: buka konsol web, menu GitHub"), "")
			default:
				slug, n, aerr := m.AppInfo(ctx)
				check("GitHub App (App ID + private key)", aerr, fmt.Sprintf("%s, %d instalasi", slug, n))
			}
		}
	}
	if fails > 0 {
		return fmt.Errorf("%d pemeriksaan gagal", fails)
	}
	return nil
}
