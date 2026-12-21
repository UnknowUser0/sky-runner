package web

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/store"
)

type fakeReader struct{}

func (fakeReader) Overview(context.Context) (*store.Overview, error) {
	return &store.Overview{
		HostsByStatus: map[string]int{"active": 1}, VMsByStatus: map[string]int{"running": 2},
		JobsByStatus24h: map[string]int{"completed": 5}, PendingRequests: 3, OldestPendingSec: 42,
		AvgBootSec1h: 1.5, CapacityVCPU: 30, UsedVCPU: 8,
	}, nil
}
func (fakeReader) RecentJobs(context.Context, int, int64) ([]store.JobRow, error) {
	start := time.Now().Add(-time.Minute)
	end := time.Now()
	return []store.JobRow{{ID: 1, Repo: `acme/<script>alert(1)</script>`, Label: "sky-runner-small", Status: "completed", StartedAt: &start, CompletedAt: &end}}, nil
}
func (fakeReader) Hosts(context.Context) ([]store.HostRow, error) {
	return []store.HostRow{{ID: "h-1", Name: "host-1", Status: "active", VCPU: 30}}, nil
}
func (fakeReader) Tenants(context.Context) ([]store.TenantRow, error) {
	return []store.TenantRow{{InstallationID: 77, Login: "acme", Type: "Organization", ActiveVMs: 2, MinutesToday: 12.5}}, nil
}

func TestMetrics(t *testing.T) {
	w := httptest.NewRecorder()
	(&Metrics{R: fakeReader{}, Version: "v1", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body := w.Body.String()
	for _, want := range []string{
		`sky_runner_build_info{version="v1"} 1`,
		`sky_runner_vms{status="running"} 2`,
		`sky_runner_vms{status="failed"} 0`, // status tanpa data tetap muncul
		`sky_runner_queue_pending 3`,
		`sky_runner_tenant_minutes_today{tenant="acme"} 12.5`,
		"# TYPE sky_runner_hosts gauge",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics tidak memuat %q", want)
		}
	}
}

func TestDashboardAuthAndEscaping(t *testing.T) {
	d := &Dashboard{R: fakeReader{}, Password: "rahasia", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	get := func(user, pass string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/dashboard", nil)
		if user != "" {
			r.SetBasicAuth(user, pass)
		}
		w := httptest.NewRecorder()
		d.ServeHTTP(w, r)
		return w
	}
	if c := get("", "").Code; c != 401 {
		t.Fatalf("tanpa auth: %d", c)
	}
	if c := get("admin", "salah").Code; c != 401 {
		t.Fatalf("password salah: %d", c)
	}
	w := get("admin", "rahasia")
	if w.Code != 200 {
		t.Fatalf("auth benar: %d", w.Code)
	}
	html := w.Body.String()
	if strings.Contains(html, "<script>alert") {
		t.Fatal("nama repo tidak di-escape")
	}
	for _, want := range []string{"host-1", "acme", "8 / 30", "sky-runner-small"} {
		if !strings.Contains(html, want) {
			t.Errorf("dashboard tidak memuat %q", want)
		}
	}
	off := &Dashboard{R: fakeReader{}}
	w2 := httptest.NewRecorder()
	off.ServeHTTP(w2, httptest.NewRequest("GET", "/dashboard", nil))
	if w2.Code != 404 {
		t.Fatalf("tanpa password dashboard harus mati: %d", w2.Code)
	}
}
