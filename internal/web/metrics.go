// Package web berisi /metrics (format teks Prometheus) dan konsol web control plane.
// Keduanya dibaca dari Postgres saat diminta: tidak ada state metrik di memori,
// jadi restart controller tidak menghapus apa pun.
package web

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/update"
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
	Update  func() update.Status // nil = cek pembaruan mati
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
	if m.Update != nil {
		v := 0
		if m.Update().Available {
			v = 1
		}
		fmt.Fprintf(w, "# HELP sky_runner_update_available 1 bila ada rilis sky-runner yang lebih baru.\n# TYPE sky_runner_update_available gauge\nsky_runner_update_available %d\n", v)
	}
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
