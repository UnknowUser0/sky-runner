// Package web berisi /metrics (format teks Prometheus) dan dashboard HTML minimal.
// Keduanya dibaca dari Postgres saat diminta: tidak ada state metrik di memori,
// jadi restart controller tidak menghapus apa pun.
package web

import (
	"context"
	"crypto/subtle"
	"embed"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/store"
)

// Reader adalah query baca yang dibutuhkan (diganti fake di test).
type Reader interface {
	Overview(ctx context.Context) (*store.Overview, error)
	RecentJobs(ctx context.Context, limit int, installation int64) ([]store.JobRow, error)
	Hosts(ctx context.Context) ([]store.HostRow, error)
	Tenants(ctx context.Context) ([]store.TenantRow, error)
}

// Metrics menulis metrik dalam format eksposisi teks Prometheus. Ditulis tangan
// karena hanya beberapa gauge; tidak perlu dependency client_golang.
type Metrics struct {
	R       Reader
	Version string
	Log     *slog.Logger
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	o, err := m.R.Overview(ctx)
	if err != nil {
		m.Log.Error("metrics", "err", err)
		http.Error(w, "database error", http.StatusServiceUnavailable)
		return
	}
	tenants, err := m.R.Tenants(ctx)
	if err != nil {
		m.Log.Error("metrics", "err", err)
		http.Error(w, "database error", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	writeMetrics(w, m.Version, o, tenants)
}

func writeMetrics(w io.Writer, version string, o *store.Overview, tenants []store.TenantRow) {
	gauge := func(name, help string) { fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name) }
	byLabel := func(name, label string, m map[string]int, known []string) {
		for _, k := range known { // nilai 0 tetap ditulis supaya grafik tidak putus
			if _, ok := m[k]; !ok {
				m[k] = 0
			}
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(w, "%s{%s=%q} %d\n", name, label, k, m[k])
		}
	}
	gauge("sky_runner_build_info", "Versi controller.")
	fmt.Fprintf(w, "sky_runner_build_info{version=%q} 1\n", version)

	gauge("sky_runner_hosts", "Jumlah host agent per status.")
	byLabel("sky_runner_hosts", "status", o.HostsByStatus, []string{"active", "unhealthy", "draining", "revoked"})
	gauge("sky_runner_vms", "Jumlah microVM yang belum dihancurkan, per status.")
	byLabel("sky_runner_vms", "status", o.VMsByStatus, []string{"provisioning", "booting", "ready", "running", "stopping", "failed"})
	gauge("sky_runner_jobs_24h", "Job yang masuk dalam 24 jam terakhir, per status.")
	byLabel("sky_runner_jobs_24h", "status", o.JobsByStatus24h, []string{"queued", "rejected", "running", "completed", "orphaned"})

	gauge("sky_runner_queue_pending", "Permintaan VM yang menunggu host.")
	fmt.Fprintf(w, "sky_runner_queue_pending %d\n", o.PendingRequests)
	gauge("sky_runner_queue_oldest_seconds", "Umur permintaan VM tertua yang masih menunggu.")
	fmt.Fprintf(w, "sky_runner_queue_oldest_seconds %.0f\n", o.OldestPendingSec)
	gauge("sky_runner_vm_boot_seconds_avg_1h", "Rata-rata waktu dari VM dibuat sampai runner siap, 1 jam terakhir.")
	fmt.Fprintf(w, "sky_runner_vm_boot_seconds_avg_1h %.2f\n", o.AvgBootSec1h)
	gauge("sky_runner_vm_errors_1h", "VM yang berhenti karena gagal atau timeout dalam 1 jam terakhir.")
	fmt.Fprintf(w, "sky_runner_vm_errors_1h %d\n", o.FailedVMs1h)
	gauge("sky_runner_capacity_vcpu", "Total vCPU host aktif untuk VM.")
	fmt.Fprintf(w, "sky_runner_capacity_vcpu %d\n", o.CapacityVCPU)
	gauge("sky_runner_used_vcpu", "vCPU yang dipakai VM aktif.")
	fmt.Fprintf(w, "sky_runner_used_vcpu %d\n", o.UsedVCPU)

	gauge("sky_runner_tenant_active_vms", "VM aktif per tenant.")
	for _, t := range tenants {
		fmt.Fprintf(w, "sky_runner_tenant_active_vms{tenant=%q} %d\n", t.Login, t.ActiveVMs)
	}
	gauge("sky_runner_tenant_minutes_today", "Menit VM terpakai hari ini (UTC) per tenant.")
	for _, t := range tenants {
		fmt.Fprintf(w, "sky_runner_tenant_minutes_today{tenant=%q} %.1f\n", t.Login, t.MinutesToday)
	}
}

//go:embed dashboard.html
var tmplFS embed.FS

var funcs = template.FuncMap{
	"ago": func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return time.Since(*t).Round(time.Second).String() + " lalu"
	},
	"dur": func(a time.Time, b *time.Time) string {
		if b == nil {
			return "-"
		}
		return b.Sub(a).Round(time.Second).String()
	},
	"pct": func(a, b int) int {
		if b == 0 {
			return 0
		}
		return a * 100 / b
	},
	"fmt1":  func(f float64) string { return fmt.Sprintf("%.0f", f) },
	"deref": func(t *time.Time) time.Time { return *t },
	"lower": strings.ToLower,
}

var dashTmpl = template.Must(template.New("dashboard.html").Funcs(funcs).ParseFS(tmplFS, "dashboard.html"))

// Dashboard adalah halaman status server-rendered, dilindungi HTTP Basic Auth.
// Tanpa JavaScript; refresh otomatis lewat meta refresh.
type Dashboard struct {
	R        Reader
	Password string // kosong = dashboard dimatikan
	Log      *slog.Logger
}

func (d *Dashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if d.Password == "" {
		http.NotFound(w, r)
		return
	}
	user, pass, ok := r.BasicAuth()
	// Bandingkan dalam waktu konstan; user dan password dicek bersama.
	good := subtle.ConstantTimeCompare([]byte(user), []byte("admin")) &
		subtle.ConstantTimeCompare([]byte(pass), []byte(d.Password))
	if !ok || good != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="sky-runner", charset="UTF-8"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	data := struct {
		Now     time.Time
		O       *store.Overview
		Hosts   []store.HostRow
		Tenants []store.TenantRow
		Jobs    []store.JobRow
	}{Now: time.Now().UTC()}
	var err error
	if data.O, err = d.R.Overview(ctx); err == nil {
		if data.Hosts, err = d.R.Hosts(ctx); err == nil {
			if data.Tenants, err = d.R.Tenants(ctx); err == nil {
				data.Jobs, err = d.R.RecentJobs(ctx, 50, 0)
			}
		}
	}
	if err != nil {
		d.Log.Error("dashboard", "err", err)
		http.Error(w, "database error", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("X-Frame-Options", "DENY")
	if err := dashTmpl.Execute(w, data); err != nil {
		d.Log.Error("dashboard template", "err", err)
	}
}
