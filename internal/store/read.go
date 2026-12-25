package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/hoststats"
	"github.com/UnknowUser0/sky-runner/internal/images"
	"github.com/jackc/pgx/v5"
)

// Query baca untuk CLI, dashboard, dan /metrics. Semua dibatasi (LIMIT / jendela
// waktu) supaya aman dipanggil berkala oleh Prometheus.

// Overview adalah ringkasan kondisi sistem.
type Overview struct {
	HostsByStatus    map[string]int `json:"hosts_by_status"`
	VMsByStatus      map[string]int `json:"vms_by_status"` // VM yang belum destroyed
	JobsByStatus24h  map[string]int `json:"jobs_by_status24h"`
	PendingRequests  int            `json:"pending_requests"`
	OldestPendingSec float64        `json:"oldest_pending_sec"`
	AvgBootSec1h     float64        `json:"avg_boot_sec1h"` // created_at -> booted_at, VM yang boot dalam 1 jam terakhir
	FailedVMs1h      int            `json:"failed_vms1h"`   // VM yang berhenti dengan alasan kegagalan/timeout dalam 1 jam
	CapacityVCPU     int            `json:"capacity_vcpu"`  // total vCPU host aktif
	UsedVCPU         int            `json:"used_vcpu"`      // vCPU VM aktif
}

func countBy(ctx context.Context, q pgx.Tx, sql string) (map[string]int, error) {
	rows, err := q.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

func (s *Store) Overview(ctx context.Context) (*Overview, error) {
	o := &Overview{}
	// vms.updated_at tidak pernah lebih lama dari waktu lain di barisnya, jadi menyaringnya dulu memakai index.
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		if o.HostsByStatus, err = countBy(ctx, tx, `SELECT `+hostStatusSQL("")+`, count(*) FROM hosts GROUP BY 1`); err != nil {
			return err
		}
		if o.VMsByStatus, err = countBy(ctx, tx, `SELECT status, count(*) FROM vms WHERE status <> 'destroyed' GROUP BY 1`); err != nil {
			return err
		}
		if o.JobsByStatus24h, err = countBy(ctx, tx, `SELECT status, count(*) FROM jobs WHERE queued_at > now() - interval '24 hours' GROUP BY 1`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			SELECT
			  (SELECT count(*) FROM vm_requests WHERE status = 'pending'),
			  (SELECT coalesce(extract(epoch FROM now() - min(created_at)), 0) FROM vm_requests WHERE status = 'pending'),
			  (SELECT coalesce(avg(extract(epoch FROM booted_at - created_at)), 0) FROM vms WHERE updated_at > now() - interval '1 hour' AND booted_at > now() - interval '1 hour'),
			  (SELECT count(*) FROM vms WHERE updated_at > now() - interval '1 hour' AND failure_reason IS NOT NULL AND coalesce(stopped_at, updated_at) > now() - interval '1 hour'),
			  (SELECT coalesce(sum(vcpu_total), 0) FROM hosts WHERE `+hostStatusSQL("")+` = 'active'),
			  (SELECT coalesce(sum(vcpu), 0) FROM machines WHERE status NOT IN ('destroyed', 'failed'))`).
			Scan(&o.PendingRequests, &o.OldestPendingSec, &o.AvgBootSec1h, &o.FailedVMs1h, &o.CapacityVCPU, &o.UsedVCPU)
	})
	return o, err
}

// JobRow adalah satu baris daftar job.
type JobRow struct {
	ID           int64      `json:"id"`
	Repo         string     `json:"repo"`
	Label        string     `json:"label"`
	Status       string     `json:"status"`
	Conclusion   string     `json:"conclusion"`
	RejectReason string     `json:"reject_reason"`
	VMID         string     `json:"vm_id"`
	Host         string     `json:"host"`
	QueuedAt     time.Time  `json:"queued_at"`
	StartedAt    *time.Time `json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at"`

	InstallationID int64  `json:"installation_id"`
	Tenant         string `json:"tenant"`
	RunID          int64  `json:"run_id"`
	Workflow       string `json:"workflow"`
	Name           string `json:"name"`
	// Ukuran VM yang diminta; 0 = tidak pernah ada permintaan VM (mis. job ditolak).
	VCPU           int    `json:"vcpu"`
	MemoryMiB      int    `json:"memory_mib"`
	DiskGiB        int    `json:"disk_gib"`
	TimeoutMinutes int    `json:"timeout_minutes"`
	Private        bool   `json:"private"`    // repo privat saat job terakhir dilaporkan GitHub
	Provider       string `json:"provider"`   // github, gitea, atau gitlab
	HTMLURL        string `json:"-"`          // alamat job di platform selain GitHub
	URL            string `json:"url" db:"-"` // log job di platformnya, diisi lapisan web
}

// RecentJobs: job terbaru, opsional difilter per tenant (installation 0 = semua).
func (s *Store) RecentJobs(ctx context.Context, limit int, installation int64) ([]JobRow, error) {
	return s.jobs(ctx, `$1 = 0 OR j.installation_id = $1`, limit, 0, installation)
}

// jobs: where hanya boleh menyebut j. Baris dipilih dulu, supaya VM dan host dicari untuk halaman itu saja.
func (s *Store) jobs(ctx context.Context, where string, limit, offset int, args ...any) ([]JobRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT j.id, j.repo_full_name, j.label, j.status, coalesce(j.conclusion, ''), coalesce(j.reject_reason, ''),
		       coalesce(v.id, j.runner_name, ''), coalesce(h.name, ''), j.queued_at, j.started_at, j.completed_at,
		       j.installation_id, t.account_login, j.run_id, j.workflow_name, j.job_name,
		       coalesce(r.vcpu, 0), coalesce(r.memory_mib, 0), coalesce(r.disk_gib, 0), coalesce(r.timeout_minutes, 0), j.repo_private, t.provider, j.html_url
		FROM (SELECT * FROM jobs j WHERE `+where+` ORDER BY j.queued_at DESC, j.id DESC LIMIT `+strconv.Itoa(limit)+` OFFSET `+strconv.Itoa(offset)+`) j
		JOIN tenants t ON t.installation_id = j.installation_id
		LEFT JOIN vm_requests r ON r.job_id = j.id
		-- VM terbaru yang menjalankan job ini, atau yang dibuat untuk request-nya
		-- (sebelum in_progress, vms.job_id masih kosong).
		LEFT JOIN LATERAL (
			SELECT v.id, v.host_id FROM vms v
			WHERE v.job_id = j.id OR v.request_id = r.id
			ORDER BY (v.job_id = j.id) DESC NULLS LAST, v.created_at DESC LIMIT 1
		) v ON true
		LEFT JOIN hosts h ON h.id = v.host_id
		ORDER BY j.queued_at DESC, j.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[JobRow])
	if out == nil {
		out = []JobRow{}
	}
	return out, err
}

// LoadPoint adalah vCPU tertinggi yang terpakai bersamaan dalam satu potongan waktu.
type LoadPoint struct {
	T    time.Time `json:"t"`
	VCPU int       `json:"vcpu"`
}

// Load menghitung pemakaian vCPU 24 jam terakhir, puncak per 30 menit.
func (s *Store) Load(ctx context.Context) ([]LoadPoint, error) {
	rows, err := s.Pool.Query(ctx, `
		WITH w AS (SELECT now() - interval '24 hours' AS lo),
		v AS (
			SELECT vcpu, greatest(created_at, w.lo) AS a,
			  CASE WHEN status IN ('destroyed', 'failed', 'sleeping') THEN coalesce(destroyed_at, stopped_at, updated_at) END AS b
			FROM machines, w WHERE status NOT IN ('destroyed', 'failed', 'sleeping') OR updated_at > now() - interval '24 hours'
		),
		ev AS (
			SELECT a AS t, vcpu AS d FROM v, w WHERE coalesce(b, now()) > w.lo
			UNION ALL SELECT b, -vcpu FROM v, w WHERE b > w.lo
			-- titik awal tiap potongan membawa beban dari potongan sebelumnya
			UNION ALL SELECT generate_series(w.lo, now(), interval '30 minutes'), 0 FROM w
		),
		run AS (SELECT t, sum(d) OVER (ORDER BY t, d ROWS UNBOUNDED PRECEDING) AS n FROM ev)
		SELECT date_bin(interval '30 minutes', run.t, w.lo), max(run.n)::int FROM run, w GROUP BY 1 ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LoadPoint])
}

// HostRow adalah satu host agent beserta pemakaiannya.
type HostRow struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	Status        string           `json:"status"`
	VCPU          int              `json:"vcpu"`
	MemoryMiB     int              `json:"memory_mib"`
	DiskGiB       int              `json:"disk_gib"`
	AgentVersion  string           `json:"agent_version"`
	LastHeartbeat *time.Time       `json:"last_heartbeat"`
	ActiveVMs     int              `json:"active_vms"`
	UsedVCPU      int              `json:"used_vcpu"`
	UsedMemoryMiB int              `json:"used_memory_mib"`
	UsedDiskGiB   int              `json:"used_disk_gib"`
	Info          json.RawMessage  `json:"info"`
	Upgrading     bool             `json:"upgrading"`     // upgrade agent diminta, belum selesai
	UpgradeError  string           `json:"upgrade_error"` // kegagalan upgrade terakhir
	CanUpgrade    bool             `json:"can_upgrade"`   // agent bisa meng-upgrade dirinya
	WantedImages  []string         `json:"-"`
	ImageState    []images.Status  `json:"-"`
	WantedDisks   []string         `json:"-"`
	DiskState     []hoststats.Disk `json:"-"`
	DiskUsed      map[string]int   `json:"-"`
	Images        []HostImage      `json:"images" db:"-"` // seluruh katalog, menurut host ini
	Disks         []HostDisk       `json:"disks" db:"-"`  // kosong: agent belum mendukung banyak disk
}

// canUpgradeSQL: agent sebelum v0.5.0 mengabaikan permintaan upgrade.
const canUpgradeSQL = `(agent_version <> '' AND agent_version !~ '^v?0\.[0-4]\.')`

// HostLiveWindow: host tanpa heartbeat selama ini ditampilkan sebagai unhealthy
// walau reconciler belum menandainya (agent mengirim heartbeat tiap 10 detik).
const HostLiveWindow = "25 seconds"

// hostStatusSQL adalah status host yang ditampilkan: status tersimpan, kecuali
// host aktif/draining yang heartbeat-nya sudah basi.
func hostStatusSQL(p string) string {
	return "(CASE WHEN " + p + "status IN ('active', 'draining') AND coalesce(" + p + "last_heartbeat_at, '-infinity') < now() - interval '" + HostLiveWindow + "' THEN 'unhealthy' ELSE " + p + "status END)"
}

func (s *Store) Hosts(ctx context.Context) ([]HostRow, error) {
	return s.hosts(ctx, `true`, `h.name`)
}

func (s *Store) hosts(ctx context.Context, where, order string, args ...any) ([]HostRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT h.id, h.name, `+hostStatusSQL("h.")+`, h.vcpu_total, h.memory_mib_total, h.disk_gib_total, h.agent_version, h.last_heartbeat_at,
		       (count(v.id) FILTER (WHERE v.status <> 'sleeping'))::int, coalesce(sum(v.vcpu), 0)::int, coalesce(sum(v.memory_mib), 0)::int, coalesce(sum(v.disk_gib), 0)::int, h.info,
		       h.upgrade_requested_at IS NOT NULL, h.upgrade_error, `+canUpgradeSQL+`, h.images, h.image_state,
		       h.disks, h.disk_state, (SELECT coalesce(jsonb_object_agg(x.disk, x.gib), '{}') FROM (
		         SELECT m.disk, sum(m.disk_gib) AS gib FROM machines m WHERE m.host_id = h.id AND m.status NOT IN ('destroyed', 'failed') GROUP BY m.disk) x)
		FROM hosts h
		LEFT JOIN machines v ON v.host_id = h.id AND v.status NOT IN ('destroyed', 'failed')
		WHERE `+where+` GROUP BY h.id ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[HostRow])
	for i := range out {
		out[i].Images = hostImages(out[i].Info, out[i].AgentVersion, out[i].WantedImages, out[i].ImageState)
		out[i].Disks = hostDisks(out[i].WantedDisks, out[i].DiskState, out[i].DiskUsed)
	}
	return out, err
}

// TenantRow adalah tenant beserta pemakaian dan limit hari ini (UTC). Field Max*
// adalah nilai efektif; 0 berarti limit itu dimatikan (tanpa batas).
type TenantRow struct {
	InstallationID int64    `json:"installation_id"`
	Login          string   `json:"login"`
	Type           string   `json:"type"`
	Suspended      bool     `json:"suspended"`
	AllowForkJobs  bool     `json:"allow_fork_jobs"`
	ActiveVMs      int      `json:"active_vms"`
	JobsToday      int      `json:"jobs_today"`
	MinutesToday   float64  `json:"minutes_today"`
	RunnerGroupID  int64    `json:"runner_group_id"`
	RepoMode       string   `json:"repo_mode"`
	RepoCount      int      `json:"repo_count"`
	Overrides      LimitSet `json:"overrides"` // yang diatur khusus tenant ini
	Limits         LimitSet `json:"limits"`    // efektif (global + override)
	MaxParallel    int      `json:"max_parallel"`
	MaxJobs        int      `json:"max_jobs"`
	MaxMinutes     int      `json:"max_minutes"`
	MaxTimeout     int      `json:"max_timeout"`
	Unlimited      bool     `json:"unlimited"` // dimiliki akun admin: tanpa limit
	Provider       string   `json:"provider"`  // github, gitea, atau gitlab
}

const tenantSelect = `
	SELECT t.installation_id, t.account_login, t.account_type, t.suspended, t.allow_fork_jobs,
	  (SELECT count(*) FROM vms v WHERE v.installation_id = t.installation_id AND v.status NOT IN ('destroyed', 'failed'))::int,
	  (SELECT count(*) FROM jobs j WHERE j.installation_id = t.installation_id AND j.status <> 'rejected'
	     AND j.queued_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')::int,
	  (SELECT coalesce(sum(extract(epoch FROM coalesce(v.stopped_at, now()) - v.started_at)) / 60, 0)::float8 FROM vms v
	     WHERE v.installation_id = t.installation_id AND v.started_at IS NOT NULL
	     AND coalesce(v.stopped_at, 'infinity') >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'),
	  t.runner_group_id, t.repo_mode, (SELECT count(*) FROM tenant_repos r WHERE r.installation_id = t.installation_id)::int, t.limits,
	  EXISTS (SELECT 1 FROM user_installations ui JOIN users u ON u.id = ui.user_id WHERE ui.installation_id = t.installation_id AND u.role = 'admin'), t.provider
	FROM `

func (s *Store) scanTenants(ctx context.Context, from string, args ...any) ([]TenantRow, error) {
	global, err := s.GlobalLimits(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, tenantSelect+from+` ORDER BY t.account_login, t.installation_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TenantRow{}
	for rows.Next() {
		var t TenantRow
		var raw []byte
		if err := rows.Scan(&t.InstallationID, &t.Login, &t.Type, &t.Suspended, &t.AllowForkJobs, &t.ActiveVMs, &t.JobsToday,
			&t.MinutesToday, &t.RunnerGroupID, &t.RepoMode, &t.RepoCount, &raw, &t.Unlimited, &t.Provider); err != nil {
			return nil, err
		}
		t.Overrides = parseOverride(raw)
		t.Limits = Effective(global, t.Overrides)
		if t.Unlimited {
			t.Limits = unlimited()
		}
		// 0 = limit dimatikan (tanpa batas).
		on := func(k string) int {
			if v, ok := t.Limits.Get(k); ok {
				return v
			}
			return 0
		}
		t.MaxParallel, t.MaxJobs = on("max_parallel"), on("max_jobs_per_day")
		t.MaxMinutes, t.MaxTimeout = on("max_minutes_per_day"), on("max_job_timeout_minutes")
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Tenants(ctx context.Context) ([]TenantRow, error) {
	return s.scanTenants(ctx, `tenants t`)
}

// VMEvent adalah riwayat satu VM yang pernah dibuat untuk (atau mengambil) sebuah job.
type VMEvent struct {
	ID            string     `json:"id"`
	Host          string     `json:"host"`
	Status        string     `json:"status"`
	FailureReason string     `json:"failure_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	BootedAt      *time.Time `json:"booted_at"`
	StartedAt     *time.Time `json:"started_at"`
	StoppedAt     *time.Time `json:"stopped_at"`
	DestroyedAt   *time.Time `json:"destroyed_at"`
	RunnerID      *int64     `json:"runner_id"`
}

// JobDetail mengembalikan job dan semua VM yang terkait (untuk `sky-runner logs`).
func (s *Store) JobDetail(ctx context.Context, jobID int64) (*JobRow, []VMEvent, error) {
	jobs, err := s.jobs(ctx, `j.id = $1`, 1, 0, jobID)
	if err != nil {
		return nil, nil, err
	}
	if len(jobs) == 0 {
		return nil, nil, ErrNotFound
	}
	// VM yang dibuat untuk request job ini, ditambah VM yang akhirnya menjalankannya.
	rows, err := s.Pool.Query(ctx, `
		SELECT v.id, h.name, v.status, coalesce(v.failure_reason, ''), v.created_at, v.booted_at, v.started_at,
		       v.stopped_at, v.destroyed_at, v.github_runner_id
		FROM vms v JOIN hosts h ON h.id = v.host_id
		WHERE v.job_id = $1 OR v.request_id IN (SELECT id FROM vm_requests WHERE job_id = $1)
		ORDER BY v.created_at`, jobID)
	if err != nil {
		return nil, nil, err
	}
	vms, err := pgx.CollectRows(rows, pgx.RowToStructByPos[VMEvent])
	if vms == nil {
		vms = []VMEvent{}
	}
	return &jobs[0], vms, err
}

// SetHostDraining menghentikan (drain=true) atau melanjutkan penerimaan pekerjaan
// baru di host. VM yang sedang berjalan tidak disentuh, jadi host bisa dikosongkan
// pelan-pelan sebelum diperbarui atau dicabut.
func (s *Store) SetHostDraining(ctx context.Context, host string, drain bool) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE hosts SET status = CASE WHEN $2 THEN 'draining' ELSE 'active' END
		WHERE (id = $1 OR name = $1) AND status IN ('active', 'draining', 'unhealthy')`, host, drain)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SetHostUpgrade meminta (on) atau membatalkan upgrade agent. Host berhenti menerima job
// baru, dan agent memasang versi dari controller setelah VM-nya selesai.
func (s *Store) SetHostUpgrade(ctx context.Context, id string, on bool) error {
	if !on {
		_, err := s.Pool.Exec(ctx, `UPDATE hosts SET upgrade_requested_at = NULL WHERE id = $1`, id)
		return err
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE hosts SET upgrade_requested_at = now(), upgrade_error = ''
		WHERE id = $1 AND `+hostStatusSQL("")+` IN ('active', 'draining') AND `+canUpgradeSQL, id)
	if err == nil && tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: host harus terhubung dan memakai agent v0.5.0 atau lebih baru", ErrConflict)
	}
	return err
}

// HostUpgradeResult mencatat akhir upgrade dari agent; failure kosong berarti agent sudah terbaru.
func (s *Store) HostUpgradeResult(ctx context.Context, hostID, failure string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE hosts SET upgrade_requested_at = NULL, upgrade_error = left($2, 500) WHERE id = $1`, hostID, failure)
	return err
}

// DeleteHost menghapus host yang sudah dicabut beserta riwayat VM-nya.
func (s *Store) DeleteHost(ctx context.Context, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM hosts h WHERE h.id = $1 AND h.status = 'revoked'
		AND NOT ($2 AND EXISTS (SELECT 1 FROM sandboxes s WHERE s.host_id = h.id AND s.backup_used))`, id, s.Backups)
	if err == nil && tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: hanya host yang sudah dicabut dan tidak punya cadangan sandbox yang bisa dihapus. Pulihkan atau hapus sandbox-nya, lalu tunggu sekitar satu jam", ErrConflict)
	}
	return err
}

// RevokeHost mencabut token host; VM aktifnya ditandai gagal (agent tidak bisa lagi lapor).
func (s *Store) RevokeHost(ctx context.Context, hostID string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE hosts SET status = 'revoked' WHERE id = $1 OR (name = $1 AND status <> 'revoked')`, hostID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO notifications (audience, kind, severity, title, body, link, dedupe_key)
			SELECT 'admin', 'host_revoked', 'warn', 'Host dicabut: ' || name, 'Token host ini tidak berlaku lagi dan VM-nya ditandai gagal.', '#/hosts',
			  'host_revoked:' || id || ':' || extract(epoch FROM now())::bigint
			FROM hosts WHERE id = $1 OR name = $1 ON CONFLICT (dedupe_key) DO NOTHING`, hostID); err != nil {
			return err
		}
		and := "true"
		if s.Backups { // yang punya cadangan masih bisa dilanjutkan di host lain
			and = `s.backup_at IS NULL`
			if _, err := tx.Exec(ctx, `UPDATE sandboxes s SET status = 'sleeping', slept_at = CASE WHEN s.status = 'sleeping' THEN s.slept_at ELSE now() END, updated_at = now(), ports = '[]'
				WHERE s.backup_at IS NOT NULL AND s.status IN ('provisioning', 'booting', 'running', 'suspending', 'sleeping')
				  AND s.host_id IN (SELECT id FROM hosts WHERE id = $1 OR name = $1)`, hostID); err != nil {
				return err
			}
		}
		if err := failHostSandboxes(ctx, tx, `SELECT id FROM hosts WHERE id = $1 OR name = $1`, "host dicabut", and, hostID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE vms SET status = 'failed', failure_reason = 'host dicabut', stopped_at = coalesce(stopped_at, now()), updated_at = now()
			WHERE status NOT IN ('destroyed', 'failed') AND host_id IN (SELECT id FROM hosts WHERE id = $1 OR name = $1)`, hostID)
		if err != nil {
			return err
		}
		// Request yang baru di-claim host ini dikembalikan ke antrean; yang sudah
		// punya VM ditangani RequeueOrphanedRequests oleh reconciler.
		_, err = tx.Exec(ctx, `
			UPDATE vm_requests SET claimed_by_host = NULL, lease_expires_at = NULL, status = 'pending', updated_at = now()
			WHERE status = 'claimed' AND claimed_by_host IN (SELECT id FROM hosts WHERE id = $1 OR name = $1)`, hostID)
		return err
	})
}

// TenantUpdate berisi kolom tenant yang boleh diubah admin (nil = tidak diubah).
// MaxParallel/MaxJobs/MaxMinutes/MaxTimeout adalah pintasan untuk Limits "custom".
type TenantUpdate struct {
	MaxParallel   *int
	MaxJobs       *int
	MaxMinutes    *int
	MaxTimeout    *int
	Limits        map[string]LimitOverride
	RunnerGroupID *int64
	AllowForkJobs *bool
	Suspended     *bool
}

func (s *Store) UpdateTenant(ctx context.Context, installation int64, u TenantUpdate) error {
	ch := map[string]LimitOverride{}
	for k, v := range u.Limits {
		ch[k] = v
	}
	for k, v := range map[string]*int{"max_parallel": u.MaxParallel, "max_jobs_per_day": u.MaxJobs,
		"max_minutes_per_day": u.MaxMinutes, "max_job_timeout_minutes": u.MaxTimeout} {
		if v != nil {
			ch[k] = LimitOverride{Mode: "custom", Value: *v}
		}
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT limits FROM tenants WHERE installation_id = $1 FOR UPDATE`, installation).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		cur, err := applyOverrides(parseOverride(raw), ch)
		if err != nil {
			return err
		}
		lim, _ := json.Marshal(cur)
		_, err = tx.Exec(ctx, `
			UPDATE tenants SET limits = $2, runner_group_id = coalesce($3, runner_group_id),
			  allow_fork_jobs = coalesce($4, allow_fork_jobs), suspended = coalesce($5, suspended), updated_at = now()
			WHERE installation_id = $1`, installation, string(lim), u.RunnerGroupID, u.AllowForkJobs, u.Suspended)
		return err
	})
}
