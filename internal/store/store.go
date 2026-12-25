package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/sky-runner/internal/labels"
)

var (
	ErrNotFound     = errors.New("tidak ditemukan")
	ErrInvalidToken = errors.New("token tidak valid")
	ErrInvalidValue = errors.New("nilai di luar batas yang diizinkan")
	ErrConflict     = errors.New("state tidak sesuai")
)

// Store membungkus pool Postgres. Semua perubahan state lewat sini.
type Store struct {
	Pool *pgxpool.Pool
	// Backups: penyimpanan S3 sudah diatur, jadi sandbox bisa dilanjutkan di host lain.
	Backups bool
}

func New(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

// ---------------------------------------------------------------------------
// Webhook workflow_job
// ---------------------------------------------------------------------------

// JobEvent adalah bagian payload workflow_job yang dipakai controller.
type JobEvent struct {
	DeliveryGUID   string
	Action         string // queued | in_progress | completed | waiting
	InstallationID int64
	OwnerLogin     string
	OwnerType      string // User | Organization
	RepoFullName   string
	RepoPrivate    bool
	JobID          int64
	RunID          int64
	RunAttempt     int
	WorkflowName   string
	JobName        string
	RunnerName     string
	Conclusion     string

	// Hanya untuk platform selain GitHub (ADR-0007). ExternalID adalah nomor job di sana; JobID diisi store.
	ExternalID int64
	HTMLURL    string
	Fork       bool // sudah pasti dari fork
	Trusted    bool // sudah pasti bukan dari fork, tidak perlu ditahan admission worker
}

// isVM: nama runner adalah id VM kita.
func isVM(name string) bool { return strings.HasPrefix(name, "sr-") }

// Outcome menjelaskan apa yang terjadi pada satu delivery (untuk log dan test).
type Outcome string

const (
	OutDuplicate Outcome = "duplicate"
	OutIgnored   Outcome = "ignored"
	OutQueued    Outcome = "queued"
	OutRejected  Outcome = "rejected"
	OutUpdated   Outcome = "updated"
)

// ApplyWorkflowJob mencatat delivery (idempotency) dan efeknya dalam SATU transaksi,
// sehingga redelivery GitHub tidak pernah menggandakan job atau VM.
func (s *Store) ApplyWorkflowJob(ctx context.Context, ev JobEvent, d labels.Decision) (out Outcome, reason string, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_deliveries (guid, event) VALUES ($1, 'workflow_job') ON CONFLICT DO NOTHING`, ev.DeliveryGUID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			out = OutDuplicate
			return nil
		}
		if ev.ExternalID != 0 { // tenant-nya dibuat admin di konsol, bukan oleh webhook
			if known, err := resolveExternal(ctx, tx, &ev); err != nil || !known {
				out = OutIgnored
				return err
			}
		} else if _, err := tx.Exec(ctx, `
			INSERT INTO tenants (installation_id, account_login, account_type) VALUES ($1, $2, $3)
			ON CONFLICT (installation_id) DO UPDATE
			SET account_login = EXCLUDED.account_login, account_type = EXCLUDED.account_type, updated_at = now()
			WHERE tenants.account_login <> EXCLUDED.account_login OR tenants.account_type <> EXCLUDED.account_type`,
			ev.InstallationID, ev.OwnerLogin, ev.OwnerType); err != nil {
			return err
		}
		switch ev.Action {
		case "queued":
			out, reason, err = queueJob(ctx, tx, ev, d)
		case "in_progress":
			out, reason, err = startJob(ctx, tx, ev, d)
		case "completed":
			out, err = completeJob(ctx, tx, ev)
		default:
			out = OutIgnored
		}
		return err
	})
	return out, reason, err
}

func queueJob(ctx context.Context, tx pgx.Tx, ev JobEvent, d labels.Decision) (Outcome, string, error) {
	var t struct {
		suspended, allowFork, repoOK bool
		override                     []byte
		jobsToday                    int
		minutesToday                 float64
	}
	// Kuota harian dihitung per hari UTC. Lock baris tenant supaya dua webhook
	// bersamaan tidak sama-sama lolos batas terakhir.
	err := tx.QueryRow(ctx, `
		SELECT t.suspended, t.allow_fork_jobs, t.limits,
		  t.repo_mode = 'all' OR EXISTS (SELECT 1 FROM tenant_repos r WHERE r.installation_id = t.installation_id AND r.repo_full_name = $2),
		  (SELECT count(*) FROM jobs j WHERE j.installation_id = t.installation_id
		     AND j.status <> 'rejected' AND j.queued_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'),
		  (SELECT coalesce(sum(extract(epoch FROM coalesce(v.stopped_at, now()) - v.started_at)) / 60, 0) FROM vms v
		     WHERE v.installation_id = t.installation_id AND v.started_at IS NOT NULL
		     AND coalesce(v.stopped_at, now()) >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')
		FROM tenants t WHERE t.installation_id = $1 FOR UPDATE OF t`, ev.InstallationID, ev.RepoFullName).
		Scan(&t.suspended, &t.allowFork, &t.override, &t.repoOK, &t.jobsToday, &t.minutesToday)
	if err != nil {
		return "", "", err
	}
	eff, err := effectiveLimits(ctx, tx, ev.InstallationID, t.override)
	if err != nil {
		return "", "", err
	}
	maxJobs, jobsOn := eff.Get("max_jobs_per_day")
	maxMinutes, minutesOn := eff.Get("max_minutes_per_day")
	maxCPU, cpuOn := eff.Get("max_vcpu")
	maxMem, memOn := eff.Get("max_memory_mib")
	maxDisk, diskOn := eff.Get("max_disk_gib")
	timeout := 4320 // tanpa limit: batas tertinggi yang diizinkan GitHub
	if v, ok := eff.Get("max_job_timeout_minutes"); ok {
		timeout = v
	}

	reason := d.Reject
	if reason == "" && d.Off {
		// Label nonaktif hanya untuk tenant milik admin, sama seperti limit (effectiveLimits).
		admin, err := adminOwned(ctx, tx, ev.InstallationID)
		if err != nil {
			return "", "", err
		}
		if !admin {
			reason = "label sedang dinonaktifkan admin: " + d.Label
		}
	}
	switch {
	case reason != "":
	case t.suspended:
		reason = "tenant ditangguhkan"
	case !t.repoOK:
		reason = "repo ini belum diaktifkan di konsol sky-runner"
	case cpuOn && d.Size.VCPU > maxCPU, memOn && d.Size.MemoryMiB > maxMem, diskOn && d.Size.DiskGiB > maxDisk:
		reason = "ukuran VM melebihi batas spesifikasi tenant"
	case ev.Fork && !ev.RepoPrivate && !t.allowFork:
		reason = "job dari fork ditolak (allow_fork_jobs=false)"
	case jobsOn && t.jobsToday >= maxJobs:
		reason = fmt.Sprintf("kuota harian %d job tercapai", maxJobs)
	case minutesOn && t.minutesToday >= float64(maxMinutes):
		reason = fmt.Sprintf("kuota harian %d menit tercapai", maxMinutes)
	}

	status := "queued"
	var rejectReason *string
	if reason != "" {
		status, rejectReason = "rejected", &reason
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO jobs (id, installation_id, repo_full_name, run_id, run_attempt, workflow_name, job_name, label, status, reject_reason, repo_private, external_id, html_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, nullif($12::bigint, 0), $13) ON CONFLICT (id) DO NOTHING`,
		ev.JobID, ev.InstallationID, ev.RepoFullName, ev.RunID, max(ev.RunAttempt, 1), ev.WorkflowName, ev.JobName,
		d.Label, status, rejectReason, ev.RepoPrivate, ev.ExternalID, ev.HTMLURL)
	if err != nil {
		return "", "", err
	}
	if tag.RowsAffected() == 0 { // job sudah dikenal lewat delivery lain
		return OutIgnored, "", nil
	}
	if reason != "" {
		return OutRejected, reason, notifyTenant(ctx, tx, ev.InstallationID, "job_rejected", "error",
			"Job ditolak: "+ev.JobName, ev.RepoFullName+": "+reason, fmt.Sprintf("#/jobs/%d", ev.JobID), fmt.Sprintf("job_rejected:%d", ev.JobID))
	}
	if err := quotaLow(ctx, tx, ev.InstallationID, jobsOn, maxJobs, t.jobsToday+1, minutesOn, maxMinutes, t.minutesToday); err != nil {
		return "", "", err
	}
	// Repo publik dengan fork dilarang: tahan sampai admission worker mengecek run.
	admitted := ev.RepoPrivate || t.allowFork || ev.Trusted
	_, err = tx.Exec(ctx, `
		INSERT INTO vm_requests (installation_id, job_id, label, vcpu, memory_mib, disk_gib, timeout_minutes, admitted, image)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, coalesce(nullif($9, ''), 'linux-x64'))`,
		ev.InstallationID, ev.JobID, d.Label, d.Size.VCPU, d.Size.MemoryMiB, d.Size.DiskGiB, timeout, admitted, d.Size.Image)
	return OutQueued, "", err
}

// quotaLow memberi tahu pemilik tenant saat kuota harian terpakai 80% (sekali per hari per jenis).
func quotaLow(ctx context.Context, tx pgx.Tx, inst int64, jobsOn bool, maxJobs, jobs int, minutesOn bool, maxMinutes int, minutes float64) error {
	day := time.Now().UTC().Format("20060102")
	if jobsOn && jobs*100 >= maxJobs*80 {
		if err := notifyTenant(ctx, tx, inst, "quota_low", "warn", "Kuota job hari ini hampir habis",
			fmt.Sprintf("%d dari %d job terpakai (hari UTC). Job berikutnya ditolak setelah batas tercapai.", jobs, maxJobs),
			"#/", fmt.Sprintf("quota_jobs:%d:%s", inst, day)); err != nil {
			return err
		}
	}
	if minutesOn && minutes*100 >= float64(maxMinutes)*80 {
		return notifyTenant(ctx, tx, inst, "quota_low", "warn", "Kuota menit VM hari ini hampir habis",
			fmt.Sprintf("%.0f dari %d menit terpakai (hari UTC).", minutes, maxMinutes),
			"#/", fmt.Sprintf("quota_minutes:%d:%s", inst, day))
	}
	return nil
}

func startJob(ctx context.Context, tx pgx.Tx, ev JobEvent, d labels.Decision) (Outcome, string, error) {
	var prev string
	err := tx.QueryRow(ctx, `SELECT status FROM jobs WHERE id = $1 FOR UPDATE`, ev.JobID).Scan(&prev)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", "", err
	}
	note := ""
	if prev == "rejected" && isVM(ev.RunnerName) && ev.ExternalID != 0 {
		// Di luar GitHub tidak ada hook yang bisa dipercaya di guest, jadi VM-nya dihentikan dari sini.
		// Request asalnya kembali ke antrean lewat RequeueOrphanedRequests.
		_, err := tx.Exec(ctx, `
			UPDATE vms SET status = 'stopping', failure_reason = 'mengambil job yang ditolak', stopped_at = coalesce(stopped_at, now()), updated_at = now()
			WHERE id = $1 AND installation_id = $2 AND status IN ('booting', 'ready')`, ev.RunnerName, ev.InstallationID)
		return OutUpdated, "VM dihentikan karena mengambil job yang ditolak", err
	}
	if prev == "rejected" && isVM(ev.RunnerName) {
		// Runner JIT mengambil job mana pun dengan label cocok di scope tenant
		// (architecture §3), termasuk job yang kita tolak. Dicatat supaya terlihat;
		// lapis kedua untuk fork ada di hook job-started di guest.
		note = "job yang ditolak tetap diambil runner sky-runner"
	}
	// Webhook bisa datang tidak berurutan: in_progress sebelum queued diproses.
	if _, err := tx.Exec(ctx, `
		INSERT INTO jobs (id, installation_id, repo_full_name, run_id, run_attempt, workflow_name, job_name, label, status, runner_name, started_at, repo_private, external_id, html_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'running', $9, now(), $10, nullif($11::bigint, 0), $12)
		ON CONFLICT (id) DO UPDATE SET status = 'running', runner_name = EXCLUDED.runner_name, reject_reason = NULL, repo_private = EXCLUDED.repo_private,
		  started_at = coalesce(jobs.started_at, now()), updated_at = now()
		WHERE jobs.status IN ('queued', 'running', 'rejected', 'orphaned')`,
		ev.JobID, ev.InstallationID, ev.RepoFullName, ev.RunID, max(ev.RunAttempt, 1), ev.WorkflowName, ev.JobName,
		d.Label, ev.RunnerName, ev.RepoPrivate, ev.ExternalID, ev.HTMLURL); err != nil {
		return "", "", err
	}
	if !isVM(ev.RunnerName) {
		return OutUpdated, note, nil
	}
	// Tautkan VM ke job yang benar-benar diambil runner (architecture §3).
	_, err = tx.Exec(ctx, `
		UPDATE vms SET status = 'running', job_id = $2, started_at = coalesce(started_at, now()), updated_at = now()
		WHERE id = $1 AND installation_id = $3 AND status IN ('booting', 'ready')`, ev.RunnerName, ev.JobID, ev.InstallationID)
	return OutUpdated, note, err
}

func completeJob(ctx context.Context, tx pgx.Tx, ev JobEvent) (Outcome, error) {
	if _, err := tx.Exec(ctx, `
		UPDATE jobs SET status = 'completed', conclusion = $2, completed_at = now(), updated_at = now()
		WHERE id = $1 AND status IN ('queued', 'running', 'orphaned')`, ev.JobID, ev.Conclusion); err != nil {
		return "", err
	}
	if ev.Conclusion == "failure" || ev.Conclusion == "timed_out" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO notifications (audience, installation_id, kind, severity, title, body, link, dedupe_key)
			SELECT 'tenant', installation_id, 'job_failed', 'error',
			  CASE WHEN $2 = 'timed_out' THEN 'Job melewati batas waktu: ' ELSE 'Job gagal: ' END || job_name,
			  repo_full_name || ' · ' || workflow_name, '#/jobs/' || id, 'job_failed:' || id
			FROM jobs WHERE id = $1 ON CONFLICT (dedupe_key) DO NOTHING`, ev.JobID, ev.Conclusion); err != nil {
			return "", err
		}
	}
	// Job dibatalkan sebelum ada VM: batalkan request yang masih pending saja.
	// Request yang sudah punya VM dibiarkan; VM itu bisa mengambil job lain atau idle timeout.
	if _, err := tx.Exec(ctx, `
		UPDATE vm_requests SET status = 'cancelled', updated_at = now()
		WHERE job_id = $1 AND status = 'pending'`, ev.JobID); err != nil {
		return "", err
	}
	if isVM(ev.RunnerName) {
		if _, err := tx.Exec(ctx, `
			UPDATE vms SET status = 'stopping', stopped_at = coalesce(stopped_at, now()), updated_at = now()
			WHERE id = $1 AND installation_id = $2 AND status IN ('booting', 'ready', 'running')`, ev.RunnerName, ev.InstallationID); err != nil {
			return "", err
		}
	}
	return OutUpdated, nil
}

// SetTenantSuspended dipakai event installation (deleted/suspend/unsuspend).
func (s *Store) SetTenantSuspended(ctx context.Context, deliveryGUID string, installationID int64, suspended bool) (dup bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_deliveries (guid, event) VALUES ($1, 'installation') ON CONFLICT DO NOTHING`, deliveryGUID)
		if err != nil {
			return err
		}
		if dup = tag.RowsAffected() == 0; dup {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE tenants SET suspended = $2, updated_at = now() WHERE installation_id = $1`, installationID, suspended)
		return err
	})
	return dup, err
}

// ---------------------------------------------------------------------------
// Host dan token
// ---------------------------------------------------------------------------

func newToken(prefix string) (token string, hash []byte) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand tidak gagal di Linux modern
	}
	token = prefix + base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token)
}

func hashToken(t string) []byte { s := sha256.Sum256([]byte(t)); return s[:] }

func newID(prefix string) string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return prefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

// CreateJoinToken membuat token sekali pakai untuk mendaftarkan host baru.
// name (boleh kosong) menjadi nama host saat mendaftar, apa pun yang dikirim agent.
func (s *Store) CreateJoinToken(ctx context.Context, ttl time.Duration, name string) (string, error) {
	if name != "" && !validHostName(name) {
		return "", fmt.Errorf("%w: nama host 1-63 karakter: huruf kecil, angka, titik, minus, garis bawah", ErrInvalidValue)
	}
	tok, h := newToken("srj_")
	_, err := s.Pool.Exec(ctx, `INSERT INTO host_join_tokens (token_hash, expires_at, host_name) VALUES ($1, now() + $2::interval, NULLIF($3, ''))`,
		h, fmt.Sprintf("%d seconds", int(ttl.Seconds())), name)
	return tok, err
}

var hostNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)

func validHostName(n string) bool { return hostNameRe.MatchString(n) }

// JoinTokenValid: join token ada, belum dipakai, dan belum kedaluwarsa.
// Dipakai agar installer bisa mengunduh sky-agent sebelum host terdaftar.
func (s *Store) JoinTokenValid(ctx context.Context, joinToken string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT used_at IS NULL AND expires_at > now() FROM host_join_tokens WHERE token_hash = $1`,
		hashToken(joinToken)).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// JoinTokenID: id publik join token (hex sha256), dipakai konsol untuk menanyakan
// statusnya tanpa menyimpan atau mengirim ulang token aslinya.
func JoinTokenID(joinToken string) string { return hex.EncodeToString(hashToken(joinToken)) }

// JoinStatus adalah kemajuan pemasangan host dari satu join token.
type JoinStatus struct {
	State    string `json:"state"` // waiting | expired | registered | online | revoked
	HostID   string `json:"host_id,omitempty"`
	HostName string `json:"host_name,omitempty"`
}

// JoinTokenStatus: "online" berarti agent sudah mengirim heartbeat setelah
// mendaftar dalam 60 detik terakhir.
func (s *Store) JoinTokenStatus(ctx context.Context, id string) (JoinStatus, error) {
	h, err := hex.DecodeString(id)
	if err != nil || len(h) != sha256.Size {
		return JoinStatus{}, ErrNotFound
	}
	var (
		st                  JoinStatus
		used, expired, live bool
		hostID, name, hst   *string
	)
	err = s.Pool.QueryRow(ctx, `
		SELECT t.used_at IS NOT NULL, t.expires_at < now(), h.id, h.name, h.status,
		       coalesce(h.last_heartbeat_at > h.created_at AND h.last_heartbeat_at > now() - interval '60 seconds', false)
		FROM host_join_tokens t LEFT JOIN hosts h ON h.id = t.used_by_host
		WHERE t.token_hash = $1`, h).Scan(&used, &expired, &hostID, &name, &hst, &live)
	if errors.Is(err, pgx.ErrNoRows) {
		return JoinStatus{}, ErrNotFound
	}
	if err != nil {
		return JoinStatus{}, err
	}
	switch {
	case !used && expired:
		st.State = "expired"
	case !used:
		st.State = "waiting"
	case hostID == nil:
		st.State = "revoked" // host sudah dihapus
	default:
		st.HostID, st.HostName = *hostID, *name
		switch {
		case *hst == "revoked":
			st.State = "revoked"
		case live:
			st.State = "online"
		default:
			st.State = "registered"
		}
	}
	return st, nil
}

// HostInfo adalah data registrasi dari agent.
type HostInfo struct {
	Name           string `json:"name"`
	VCPUTotal      int    `json:"vcpu_total"`
	MemoryMiBTotal int    `json:"memory_mib_total"`
	DiskGiBTotal   int    `json:"disk_gib_total"`
	AgentVersion   string `json:"agent_version"`
	// Info: detail mesin (OS, kernel, model CPU, KVM, ...) sebagai JSON bebas dari agent.
	Info json.RawMessage `json:"info,omitempty"`
}

// maxHostInfo membatasi ukuran info supaya agent tidak bisa membengkakkan database.
const maxHostInfo = 4096

func cleanInfo(b json.RawMessage) json.RawMessage {
	var m map[string]any
	if len(b) == 0 || len(b) > maxHostInfo || json.Unmarshal(b, &m) != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

// RegisterHost menukar join token dengan identitas host + token host jangka panjang.
func (s *Store) RegisterHost(ctx context.Context, joinToken string, h HostInfo) (hostID, hostToken string, err error) {
	hostID = newID("h-")
	hostToken, th := newToken("srh_")
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var ok bool
		var fixed *string
		if err := tx.QueryRow(ctx, `SELECT used_at IS NULL AND expires_at > now(), host_name FROM host_join_tokens WHERE token_hash = $1 FOR UPDATE`,
			hashToken(joinToken)).Scan(&ok, &fixed); err != nil || !ok {
			return ErrInvalidToken
		}
		if fixed != nil {
			h.Name = *fixed // nama dari konsol menang atas nama mesin
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO hosts (id, name, token_hash, vcpu_total, memory_mib_total, disk_gib_total, agent_version, info, last_heartbeat_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())`,
			hostID, h.Name, th, h.VCPUTotal, h.MemoryMiBTotal, h.DiskGiBTotal, h.AgentVersion, cleanInfo(h.Info)); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return fmt.Errorf("%w: nama host %q sudah dipakai", ErrConflict, h.Name)
			}
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE host_join_tokens SET used_at = now(), used_by_host = $2 WHERE token_hash = $1`, hashToken(joinToken), hostID)
		return err
	})
	if err != nil {
		return "", "", err
	}
	return hostID, hostToken, nil
}

// effectiveLimits menggabungkan limit global (settings) dengan override tenant.
// Tenant milik akun admin tidak dibatasi apa pun.
func effectiveLimits(ctx context.Context, tx pgx.Tx, installation int64, override []byte) (LimitSet, error) {
	admin, err := adminOwned(ctx, tx, installation)
	if err != nil {
		return nil, err
	}
	if admin {
		return unlimited(), nil
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, settingLimits).Scan(&raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return Effective(parseGlobal(raw), parseOverride(override)), nil
}

// adminOwned: true bila tenant dimiliki akun admin (bebas limit dan boleh memakai label nonaktif).
func adminOwned(ctx context.Context, tx pgx.Tx, installation int64) (bool, error) {
	var admin bool
	err := tx.QueryRow(ctx, `SELECT `+adminOwnedSQL, installation).Scan(&admin)
	return admin, err
}

func nullableJSON(b json.RawMessage) any {
	if b == nil {
		return nil
	}
	return string(b)
}

// HostGoodbye dipanggil agent yang berhenti dengan sengaja: heartbeat dibuat basi
// supaya host langsung tampil mati dan reconciler segera menandai VM-nya.
func (s *Store) HostGoodbye(ctx context.Context, hostID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE hosts SET last_heartbeat_at = now() - interval '2 minutes' WHERE id = $1`, hostID)
	return err
}

// HostByToken mengautentikasi agent.
func (s *Store) HostByToken(ctx context.Context, token string) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT id FROM hosts WHERE token_hash = $1 AND status <> 'revoked'`, hashToken(token)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidToken
	}
	return id, err
}

// ---------------------------------------------------------------------------
// Antrean: claim
// ---------------------------------------------------------------------------

// Capacity adalah sumber daya bebas yang dilaporkan agent.
type Capacity struct {
	VCPU      int `json:"vcpu"`
	MemoryMiB int `json:"memory_mib"`
	DiskGiB   int `json:"disk_gib"`
}

// ClaimedVM adalah pekerjaan untuk agent.
type ClaimedVM struct {
	ID string `json:"id"`
	// Kind "sandbox": VM milik pengguna konsol, tanpa runner GitHub.
	Kind           string `json:"kind,omitempty"`
	Label          string `json:"label"`
	VCPU           int    `json:"vcpu"`
	MemoryMiB      int    `json:"memory_mib"`
	DiskGiB        int    `json:"disk_gib"`
	TimeoutMinutes int    `json:"timeout_minutes"`
	// AllowForkJobs diteruskan ke guest: hook job-started menolak job dari fork
	// bila false (lapis kedua kebijakan fork, security-model §7).
	AllowForkJobs bool `json:"allow_fork_jobs"`
	// Resume: sandbox yang bangun dari tidur; disknya sudah ada di host.
	Resume bool `json:"resume,omitempty"`
	// Restore: disknya belum ada di host ini; pulihkan dulu dari cadangan.
	Restore bool `json:"restore,omitempty"`
	// Image yang dijalankan VM ini (internal/images); agent lama mengabaikannya.
	Image string `json:"image"`
	// Disk tempat VM ini dibuat (hoststats.Disk.Path). Hanya terisi untuk agent yang melaporkan disknya.
	Disk string `json:"disk,omitempty"`
}

// LeaseDuration: agent wajib melaporkan "booting" sebelum lease habis.
const LeaseDuration = 90 * time.Second

const (
	// placementGrace: selama request semuda ini, host yang kurang lengang
	// mengalah kepada host lain yang hidup, muat, dan lebih lengang. Lewat itu siapa
	// pun yang muat boleh mengambil, jadi host lengang yang lambat polling tidak
	// menahan antrean.
	placementGrace = 3 * time.Second
	// liveWindow: host dianggap hidup (layak jadi pembanding) bila heartbeat-nya
	// lebih baru dari ini. Agent mengirim heartbeat tiap 10 detik.
	liveWindow = 30 * time.Second
)

// hostFreeSQL menghitung sisa kapasitas host menurut controller: total terdaftar
// dikurangi semua VM yang belum destroyed (termasuk failed/stopping, karena agent
// baru melepas sumber dayanya saat melaporkan destroyed). disk_free adalah sisa di disk yang
// paling lega, bukan jumlahnya: satu VM harus muat utuh di satu disk.
const hostFreeSQL = `
	SELECT CASE WHEN h.upgrade_requested_at IS NULL THEN h.status ELSE 'draining' END, h.vcpu_total,
	       h.vcpu_total - coalesce(u.vcpu, 0) AS vcpu_free,
	       h.memory_mib_total - coalesce(u.mem, 0) AS mem_free,
	       CASE WHEN h.disk_state IS NULL THEN h.disk_gib_total - coalesce(u.disk, 0)
	         ELSE coalesce((SELECT max(x.free) FROM (` + hostDisksSQL + `) x), 0) END AS disk_free
	FROM hosts h
	LEFT JOIN LATERAL (
	  SELECT sum(v.vcpu) AS vcpu, sum(v.memory_mib) AS mem, sum(v.disk_gib) AS disk
	  FROM machines v WHERE v.host_id = h.id AND v.status <> 'destroyed') u ON true`

// Claim mengambil satu request untuk host ini, lalu membuat baris VM berstatus
// provisioning. Controller yang memutuskan penempatan:
//
//   - kapasitas = yang lebih kecil antara laporan agent dan hitungan controller
//     (total host - VM aktif), jadi host tidak pernah kelebihan beban walau agent
//     salah hitung;
//   - host "draining" atau yang menunggu upgrade tidak mendapat pekerjaan baru;
//   - request muda ditahan untuk host lain yang lebih lengang (placementGrace);
//   - max_parallel dan status tenant dihormati.
//
// Beberapa VM sekaligus di satu host wajar: selama masih muat, claim berikutnya
// dari host yang sama tetap berhasil. Mengembalikan nil, nil bila tidak ada pekerjaan.
func (s *Store) Claim(ctx context.Context, hostID string, free Capacity) (*ClaimedVM, error) {
	var out *ClaimedVM
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// Kunci baris host: dua claim dari host yang sama tidak bisa sama-sama
		// melihat kapasitas lama.
		status, total, db, err := lockHost(ctx, tx, hostID)
		if err != nil {
			return err
		}
		// Tempat sandbox sudah dipesan di host ini, jadi diserahkan walau host baru saja ditutup.
		free = Capacity{VCPU: min(free.VCPU, db.VCPU), MemoryMiB: min(free.MemoryMiB, db.MemoryMiB), DiskGiB: min(free.DiskGiB, db.DiskGiB)}
		if out, err = s.claimSandbox(ctx, tx, hostID, free); err != nil || out != nil {
			return err
		}
		if status == "draining" {
			return nil
		}
		ratio := float64(db.VCPU) / float64(total)

		// ponytail: FIFO global + kandidat maksimal 10 per claim -> bila tenant besar
		// memonopoli antrean, ganti ORDER BY dengan round-robin per tenant.
		rows, err := tx.Query(ctx, `
			SELECT r.id, r.installation_id, r.label, r.vcpu, r.memory_mib, r.disk_gib, r.timeout_minutes, r.image,
			       r.created_at > now() - $4::interval
			FROM vm_requests r JOIN hosts h ON h.id = $5
			WHERE r.status = 'pending' AND r.admitted AND `+canRunSQL("r.image")+`
			  AND r.vcpu <= $1 AND r.memory_mib <= $2 AND r.disk_gib <= $3
			ORDER BY r.created_at
			LIMIT 10
			FOR UPDATE OF r SKIP LOCKED`, free.VCPU, free.MemoryMiB, free.DiskGiB, interval(placementGrace), hostID)
		if err != nil {
			return err
		}
		type cand struct {
			id, inst int64
			fresh    bool
			vm       ClaimedVM
		}
		var cands []cand
		for rows.Next() {
			var c cand
			if err := rows.Scan(&c.id, &c.inst, &c.vm.Label, &c.vm.VCPU, &c.vm.MemoryMiB, &c.vm.DiskGiB, &c.vm.TimeoutMinutes, &c.vm.Image, &c.fresh); err != nil {
				return err
			}
			cands = append(cands, c)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, c := range cands {
			if c.fresh {
				var better bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM (`+hostFreeSQL+`
					WHERE h.id <> $1 AND h.status = 'active' AND h.upgrade_requested_at IS NULL AND h.last_heartbeat_at > now() - $2::interval AND `+canRunSQL("$7::text")+`) o
					WHERE o.vcpu_free >= $3 AND o.mem_free >= $4 AND o.disk_free >= $5 AND o.vcpu_free::float8 / o.vcpu_total > $6)`,
					hostID, interval(liveWindow), c.vm.VCPU, c.vm.MemoryMiB, c.vm.DiskGiB, ratio, c.vm.Image).Scan(&better); err != nil {
					return err
				}
				if better {
					continue // host lain yang lebih lengang akan mengambilnya
				}
			}
			// Lock baris tenant: dua host yang claim bersamaan untuk tenant sama
			// tidak bisa sama-sama melewati max_parallel.
			var suspended bool
			var override []byte
			var active int
			if err := tx.QueryRow(ctx, `
				SELECT t.suspended, t.limits, t.allow_fork_jobs,
				  (SELECT count(*) FROM vms v WHERE v.installation_id = t.installation_id AND v.status NOT IN ('destroyed', 'failed'))
				FROM tenants t WHERE t.installation_id = $1 FOR UPDATE`, c.inst).Scan(&suspended, &override, &c.vm.AllowForkJobs, &active); err != nil {
				return err
			}
			eff, err := effectiveLimits(ctx, tx, c.inst, override)
			if err != nil {
				return err
			}
			// Melewati max_parallel bukan penolakan: request tetap pending dan
			// menunggu salah satu VM tenant selesai.
			if maxPar, on := eff.Get("max_parallel"); suspended || (on && active >= maxPar) {
				continue
			}
			c.vm.ID = newID("sr-")
			if c.vm.Disk, err = pickDisk(ctx, tx, hostID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE vm_requests SET status = 'claimed', claimed_by_host = $2, attempts = attempts + 1,
				  lease_expires_at = now() + $3::interval, updated_at = now() WHERE id = $1`,
				c.id, hostID, interval(LeaseDuration)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO vms (id, request_id, host_id, installation_id, label, vcpu, memory_mib, disk_gib, disk)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				c.vm.ID, c.id, hostID, c.inst, c.vm.Label, c.vm.VCPU, c.vm.MemoryMiB, c.vm.DiskGiB, c.vm.Disk); err != nil {
				return err
			}
			vm := c.vm
			out = &vm
			return nil
		}
		return nil
	})
	return out, err
}

// ---------------------------------------------------------------------------
// Laporan VM dari agent
// ---------------------------------------------------------------------------

// MaxAttempts: request yang VM-nya gagal sebelum boot diantrekan ulang sampai batas ini.
const MaxAttempts = 3

// ReportVM menerapkan laporan status dari agent pemilik VM.
func (s *Store) ReportVM(ctx context.Context, hostID, vmID, status, reason string) error {
	if !AgentMayReport(status) {
		return fmt.Errorf("%w: agent tidak boleh melaporkan %q", ErrConflict, status)
	}
	if strings.HasPrefix(vmID, "sb-") {
		return s.reportSandbox(ctx, hostID, vmID, status, reason)
	}
	if status == VMSleeping {
		return fmt.Errorf("%w: hanya sandbox yang bisa tidur", ErrConflict)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var cur string
		var reqID int64
		err := tx.QueryRow(ctx, `SELECT status, request_id FROM vms WHERE id = $1 AND host_id = $2 FOR UPDATE`, vmID, hostID).Scan(&cur, &reqID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur == status {
			return nil // laporan ulang (retry agent) aman
		}
		if !CanTransition(cur, status) {
			return fmt.Errorf("%w: %s -> %s", ErrConflict, cur, status)
		}
		var reasonArg *string
		if reason != "" {
			r := truncate(reason, 500)
			reasonArg = &r
		}
		if _, err := tx.Exec(ctx, `
			UPDATE vms SET status = $2, updated_at = now(),
			  failure_reason = coalesce($3, failure_reason),
			  booted_at    = CASE WHEN $2 = 'ready' THEN now() ELSE booted_at END,
			  stopped_at   = CASE WHEN $2 IN ('failed', 'destroyed') THEN coalesce(stopped_at, now()) ELSE stopped_at END,
			  destroyed_at = CASE WHEN $2 = 'destroyed' THEN now() ELSE destroyed_at END
			WHERE id = $1`, vmID, status, reasonArg); err != nil {
			return err
		}
		if status == VMFailed && cur != VMProvisioning {
			// Gagal sebelum boot diulang otomatis (requeue); yang gagal sesudahnya dilaporkan ke pemilik.
			if err := notifyTenantVM(ctx, tx, vmID, reason); err != nil {
				return err
			}
		}
		switch {
		case status == VMBooting:
			_, err = tx.Exec(ctx, `UPDATE vm_requests SET status = 'fulfilled', lease_expires_at = NULL, updated_at = now() WHERE id = $1 AND status = 'claimed'`, reqID)
		case cur == VMProvisioning && (status == VMFailed || status == VMDestroyed):
			// Gagal sebelum boot: belum ada runner, job masih butuh VM.
			err = requeue(ctx, tx, reqID)
		}
		return err
	})
}

func notifyTenantVM(ctx context.Context, tx pgx.Tx, vmID, reason string) error {
	if reason == "" {
		reason = "tanpa keterangan"
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO notifications (audience, installation_id, kind, severity, title, body, link, dedupe_key)
		SELECT 'tenant', installation_id, 'vm_failed', 'error', 'Runner gagal berjalan', $2, '#/', 'vm_failed:' || id
		FROM vms WHERE id = $1 ON CONFLICT (dedupe_key) DO NOTHING`, vmID, "VM "+vmID+": "+truncate(reason, 200))
	return err
}

func requeue(ctx context.Context, tx pgx.Tx, reqID int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE vm_requests SET claimed_by_host = NULL, lease_expires_at = NULL, updated_at = now(),
		  status = CASE WHEN attempts >= $2 THEN 'expired' ELSE 'pending' END
		WHERE id = $1 AND status = 'claimed'`, reqID, MaxAttempts)
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// JITTarget berisi semua yang dibutuhkan untuk generate-jitconfig satu VM.
type JITTarget struct {
	InstallationID int64
	AccountLogin   string
	AccountType    string
	RunnerGroupID  int64
	RepoFullName   string
	Label          string
	Provider       string
	TimeoutMinutes int
}

// ReserveJIT memastikan VM milik host ini, sedang booting, dan belum pernah
// menerima JIT config. Satu VM = satu registrasi runner.
func (s *Store) ReserveJIT(ctx context.Context, hostID, vmID string) (*JITTarget, error) {
	var t JITTarget
	var status string
	var runnerID *int64
	err := s.Pool.QueryRow(ctx, `
		SELECT v.status, v.github_runner_id, t.installation_id, t.account_login, t.account_type, t.runner_group_id, j.repo_full_name, v.label, t.provider, r.timeout_minutes
		FROM vms v
		JOIN tenants t ON t.installation_id = v.installation_id
		JOIN vm_requests r ON r.id = v.request_id
		JOIN jobs j ON j.id = r.job_id
		WHERE v.id = $1 AND v.host_id = $2`, vmID, hostID).
		Scan(&status, &runnerID, &t.InstallationID, &t.AccountLogin, &t.AccountType, &t.RunnerGroupID, &t.RepoFullName, &t.Label, &t.Provider, &t.TimeoutMinutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != VMBooting || runnerID != nil {
		return nil, fmt.Errorf("%w: VM %s status %s, runner sudah ada: %v", ErrConflict, vmID, status, runnerID != nil)
	}
	return &t, nil
}

// SetRunnerID mencatat runner GitHub untuk VM. Gagal bila sudah ada (balapan).
func (s *Store) SetRunnerID(ctx context.Context, vmID string, runnerID int64) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE vms SET github_runner_id = $2, updated_at = now() WHERE id = $1 AND github_runner_id IS NULL`, vmID, runnerID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return err
}

// ---------------------------------------------------------------------------
// Heartbeat
// ---------------------------------------------------------------------------

// Heartbeat memperbarui host dan mengembalikan VM yang harus dihancurkan agent:
// VM yang controller minta berhenti, dan VM yang tidak (lagi) dikenal controller.
// running = id VM yang masih hidup di host menurut agent, asleep = sandbox yang hanya disknya tersimpan.
// sleep = sandbox yang harus ditidurkan agent. upgrade = konsol meminta agent
// meng-upgrade dirinya; permintaan selesai begitu agent melaporkan versi lain.
func (s *Store) Heartbeat(ctx context.Context, hostID, agentVersion string, running, asleep []string, rep *HostInfo) (destroy, sleep []string, upgrade bool, err error) {
	known := append(append([]string{}, running...), asleep...)
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// Spesifikasi dari agent selalu mengikuti kenyataan di mesin (CPU/RAM bisa berubah);
		// laporan tanpa angka valid hanya memperbarui heartbeat.
		var vcpu, mem, disk int
		var info, disks json.RawMessage
		if rep != nil && rep.VCPUTotal > 0 && rep.MemoryMiBTotal > 0 && rep.DiskGiBTotal > 0 {
			vcpu, mem, disk, info = rep.VCPUTotal, rep.MemoryMiBTotal, rep.DiskGiBTotal, cleanInfo(rep.Info)
			if l := reportedDisks(info); l != nil {
				var err error
				if disks, err = json.Marshal(l); err != nil {
					return err
				}
			}
			if err := addUsage(ctx, tx, hostID, info); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `
			UPDATE hosts SET last_heartbeat_at = now(), agent_version = $2,
			  upgrade_requested_at = CASE WHEN agent_version = $2 THEN upgrade_requested_at END,
			  upgrade_error = CASE WHEN agent_version = $2 THEN upgrade_error ELSE '' END,
			  -- Agent berganti versi: tunggu laporan image darinya; agent lama tidak pernah melapor.
			  image_state = CASE WHEN agent_version = $2 THEN image_state END,
			  vcpu_total = coalesce(nullif($3, 0), vcpu_total),
			  memory_mib_total = coalesce(nullif($4, 0), memory_mib_total),
			  disk_gib_total = coalesce(nullif($5, 0), disk_gib_total),
			  info = coalesce($6::jsonb, info),
			  disk_state = CASE WHEN $6::jsonb IS NULL THEN disk_state ELSE $7::jsonb END,
			  status = CASE WHEN status = 'unhealthy' THEN 'active' ELSE status END
			WHERE id = $1 RETURNING upgrade_requested_at IS NOT NULL`, hostID, agentVersion, vcpu, mem, disk, nullableJSON(info), nullableJSON(disks)).Scan(&upgrade); err != nil {
			return err
		}
		if disks != nil {
			if _, err := tx.Exec(ctx, `UPDATE hosts SET disk_gib_total = `+diskTotalSQL+` WHERE id = $1`, hostID); err != nil {
				return err
			}
		}
		// Host asal kembali sebelum cadangannya selesai dipulihkan di tempat lain: disk aslinya yang dipakai.
		if _, err := tx.Exec(ctx, `UPDATE sandboxes SET host_id = home_host_id, disk = coalesce(home_disk, ''), home_host_id = NULL, home_disk = NULL, updated_at = now()
			WHERE home_host_id = $1 AND id = ANY($2::text[]) AND status = 'sleeping'`, hostID, known); err != nil {
			return err
		}
		// Memulihkan cadangan bisa lama; selama agent masih mengerjakannya, claim-nya tidak dianggap macet.
		if _, err := tx.Exec(ctx, `UPDATE sandboxes SET claimed_at = now()
			WHERE host_id = $1 AND id = ANY($2::text[]) AND status = 'provisioning' AND home_host_id IS NOT NULL`, hostID, running); err != nil {
			return err
		}
		// 1) VM yang hidup di host tetapi controller ingin berhenti atau tidak kenal. Disk asal yang sedang
		//    dipulihkan di host lain ditahan sampai VM di sana menyala.
		rows, err := tx.Query(ctx, `
			SELECT r.id FROM unnest($2::text[]) AS r(id)
			LEFT JOIN machines v ON v.id = r.id AND v.host_id = $1
			WHERE (v.id IS NULL OR v.status IN ('stopping', 'failed', 'destroyed')) AND NOT EXISTS (
			  SELECT 1 FROM sandboxes s WHERE s.id = r.id AND s.home_host_id = $1 AND s.host_id <> $1 AND s.status IN ('provisioning', 'booting', 'sleeping'))`, hostID, known)
		if err != nil {
			return err
		}
		destroy, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		// Yang tidur menurut controller tetapi masih hidup: host sempat tidak terdengar.
		if rows, err = tx.Query(ctx, `SELECT id FROM sandboxes WHERE host_id = $1 AND id = ANY($2::text[]) AND status IN ('suspending', 'sleeping')`, hostID, running); err != nil {
			return err
		}
		if sleep, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		// Hanya disknya yang tersisa: agent dimulai ulang, atau laporannya tidak sampai. 30 detik:
		// heartbeat ini bisa disusun sebelum sandbox dibangunkan.
		if _, err := tx.Exec(ctx, `UPDATE sandboxes SET status = 'sleeping', slept_at = now(), updated_at = now(), ports = '[]'
			WHERE host_id = $1 AND id = ANY($2::text[]) AND (status = 'suspending'
			  OR (status IN ('booting', 'running') AND claimed_at < now() - interval '30 seconds'))`, hostID, asleep); err != nil {
			return err
		}
		// 2) VM yang controller kira masih hidup tetapi tidak dilaporkan agent.
		//    stopping/failed: agent sudah membersihkannya -> destroyed.
		//    lainnya (lebih tua dari lease): hilang dari host -> failed lalu destroyed.
		if err := notifySandbox(ctx, tx, `s.host_id = $1 AND NOT (s.id = ANY($2::text[])) AND (s.status = 'suspending' OR (s.status IN ('booting', 'running') AND s.claimed_at < now() - $3::interval))`,
			"sandbox_failed", "warn", "Sandbox berhenti: ", "Agent di host-nya dimulai ulang. Isinya hilang; buat sandbox baru untuk melanjutkan.", hostID, known, interval(LeaseDuration)); err != nil {
			return err
		}
		// Sandbox yang tidur tidak pernah dianggap hilang: disknya bisa saja sedang terlepas.
		for table, since := range map[string]string{"vms": "created_at", "sandboxes": "claimed_at"} {
			if _, err := tx.Exec(ctx, `
				UPDATE `+table+` SET updated_at = now(), stopped_at = coalesce(stopped_at, now()), destroyed_at = now(),
				  failure_reason = CASE WHEN status IN ('stopping', 'failed') THEN failure_reason ELSE 'hilang dari host' END,
				  status = 'destroyed'
				WHERE host_id = $1 AND NOT (id = ANY($2::text[]))
				  AND (status IN ('stopping', 'failed')
				       OR (status IN ('booting', 'ready', 'running', 'suspending') AND `+since+` < now() - $3::interval))`,
				hostID, known, interval(LeaseDuration)); err != nil {
				return err
			}
		}
		return nil
	})
	return destroy, sleep, upgrade, err
}
