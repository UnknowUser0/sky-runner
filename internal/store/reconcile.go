package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func interval(d time.Duration) string { return fmt.Sprintf("%d seconds", int(d.Seconds())) }

// ExpireLeases: request claimed yang agent-nya tidak melaporkan booting sebelum
// lease habis dikembalikan ke antrean; VM provisioning-nya ditandai failed.
func (s *Store) ExpireLeases(ctx context.Context) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE vms SET status = 'failed', failure_reason = 'lease habis sebelum boot', stopped_at = now(), updated_at = now()
			WHERE status = 'provisioning' AND request_id IN (
			  SELECT id FROM vm_requests WHERE status = 'claimed' AND lease_expires_at < now())`); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE vm_requests SET claimed_by_host = NULL, lease_expires_at = NULL, updated_at = now(),
			  status = CASE WHEN attempts >= $1 THEN 'expired' ELSE 'pending' END
			WHERE status = 'claimed' AND lease_expires_at < now()`, MaxAttempts)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

// MarkUnhealthyHosts: host tanpa heartbeat > after menjadi unhealthy; VM-nya failed.
// Agent yang kembali akan menerima VM failed itu sebagai daftar destroy.
func (s *Store) MarkUnhealthyHosts(ctx context.Context, after time.Duration) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// Notifikasi dibuat sebelum status berubah, dari host yang sama persis dengan UPDATE di bawah.
		if _, err := tx.Exec(ctx, `
			INSERT INTO notifications (audience, kind, severity, title, body, link, dedupe_key)
			SELECT 'admin', 'host_down', 'error', 'Host mati: ' || name,
			  'Tidak ada heartbeat sejak ' || to_char(last_heartbeat_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI') || ' UTC. VM di host ini ditandai gagal.',
			  '#/hosts/' || id, 'host_down:' || id || ':' || extract(epoch FROM last_heartbeat_at)::bigint
			FROM hosts WHERE status = 'active' AND last_heartbeat_at < now() - $1::interval
			ON CONFLICT (dedupe_key) DO NOTHING`, interval(after)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE hosts SET status = 'unhealthy'
			WHERE status = 'active' AND last_heartbeat_at < now() - $1::interval`, interval(after))
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		n = tag.RowsAffected()
		if _, err := tx.Exec(ctx, `
			UPDATE vms SET status = 'failed', failure_reason = 'host tidak merespons', stopped_at = coalesce(stopped_at, now()), updated_at = now()
			WHERE status IN ('provisioning', 'booting', 'ready', 'running', 'stopping')
			  AND host_id IN (SELECT id FROM hosts WHERE status = 'unhealthy')`); err != nil {
			return err
		}
		if err := sleepHostSandboxes(ctx, tx, `SELECT id FROM hosts WHERE status = 'unhealthy'`); err != nil {
			return err
		}
		if err := failHostSandboxes(ctx, tx, `SELECT id FROM hosts WHERE status = 'unhealthy'`, "host tidak merespons", `s.status <> 'sleeping'`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE vm_requests SET claimed_by_host = NULL, lease_expires_at = NULL, status = 'pending', updated_at = now()
			WHERE status = 'claimed' AND claimed_by_host IN (SELECT id FROM hosts WHERE status = 'unhealthy')`)
		return err
	})
	return n, err
}

// RequeueOrphanedRequests mengembalikan request ke antrean bila VM-nya sudah
// berhenti (gagal boot, idle timeout, host mati/dicabut) tetapi job di GitHub
// belum pernah mulai. Tanpa ini job tetap "queued" di GitHub sampai GitHub
// sendiri membatalkannya. Dibatasi MaxAttempts supaya kegagalan berulang
// (mis. image rusak) tidak membuat VM tanpa henti.
func (s *Store) RequeueOrphanedRequests(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE vm_requests r SET claimed_by_host = NULL, lease_expires_at = NULL, updated_at = now(),
		  status = CASE WHEN r.attempts >= $1 THEN 'expired' ELSE 'pending' END
		FROM jobs j
		WHERE j.id = r.job_id AND r.status = 'fulfilled' AND j.status = 'queued'
		  AND NOT EXISTS (
		    SELECT 1 FROM vms v WHERE v.request_id = r.id
		      AND v.status IN ('provisioning', 'booting', 'ready', 'running'))`, MaxAttempts)
	return tag.RowsAffected(), err
}

// StopStaleVMs meminta penghentian VM yang macet: boot terlalu lama, idle tanpa
// job, atau job melewati timeout tenant. Agent mengeksekusinya lewat heartbeat.
func (s *Store) StopStaleVMs(ctx context.Context, bootTimeout, idleTimeout time.Duration) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE vms v SET status = 'stopping', stopped_at = coalesce(v.stopped_at, now()), updated_at = now(),
		  failure_reason = CASE
		    WHEN v.status = 'booting' THEN 'boot timeout'
		    WHEN v.status = 'ready'   THEN 'idle timeout: tidak ada job diambil'
		    ELSE 'job timeout' END
		FROM vm_requests r
		WHERE r.id = v.request_id AND (
		     (v.status = 'booting' AND v.created_at < now() - $1::interval)
		  OR (v.status = 'ready'   AND v.booted_at  < now() - $2::interval)
		  OR (v.status = 'running' AND v.started_at < now() - make_interval(mins => r.timeout_minutes)))`,
		interval(bootTimeout), interval(idleTimeout))
	return tag.RowsAffected(), err
}

// Housekeeping: request pending terlalu lama, job tanpa kabar, delivery lama.
func (s *Store) Housekeeping(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `
		DELETE FROM notifications WHERE created_at < now() - interval '30 days';
		UPDATE vm_requests SET status = 'expired', updated_at = now()
		WHERE status = 'pending' AND created_at < now() - interval '24 hours';
		UPDATE jobs SET status = 'orphaned', updated_at = now()
		WHERE status IN ('queued', 'running') AND queued_at < now() - interval '3 days';
		DELETE FROM webhook_deliveries WHERE received_at < now() - interval '7 days';
		DELETE FROM host_usage WHERE t < now() - interval '8 days';`)
	return err
}

// Admission adalah request repo publik yang menunggu cek fork.
type Admission struct {
	RequestID      int64
	JobID          int64
	InstallationID int64
	Repo           string
	RunID          int64
	Provider       string
}

func (s *Store) PendingAdmissions(ctx context.Context, limit int) ([]Admission, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT r.id, r.job_id, r.installation_id, j.repo_full_name, j.run_id, t.provider
		FROM vm_requests r JOIN jobs j ON j.id = r.job_id JOIN tenants t ON t.installation_id = r.installation_id
		WHERE r.status = 'pending' AND NOT r.admitted ORDER BY r.created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Admission])
}

// Admit melepas request ke antrean claim.
func (s *Store) Admit(ctx context.Context, requestID int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE vm_requests SET admitted = true, updated_at = now() WHERE id = $1 AND status = 'pending'`, requestID)
	return err
}

// RejectAdmission menolak job (misalnya dari fork) dan membatalkan request-nya.
func (s *Store) RejectAdmission(ctx context.Context, a Admission, reason string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE vm_requests SET status = 'cancelled', updated_at = now() WHERE id = $1 AND status = 'pending'`, a.RequestID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE jobs SET status = 'rejected', reject_reason = $2, updated_at = now() WHERE id = $1 AND status = 'queued'`, a.JobID, reason)
		return err
	})
}

// RunnerCleanup adalah registrasi runner GitHub milik VM yang sudah berhenti.
type RunnerCleanup struct {
	VMID           string
	RunnerID       int64
	InstallationID int64
	AccountLogin   string
	AccountType    string
	Repo           string
	Provider       string
}

// RunnersToClean: VM berhenti yang runner-nya mungkin masih terdaftar di GitHub.
// Selalu dihapus (404 = sudah hilang) karena VM yang mati di tengah job bisa
// meninggalkan registrasi offline.
func (s *Store) RunnersToClean(ctx context.Context, limit int) ([]RunnerCleanup, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT v.id, v.github_runner_id, t.installation_id, t.account_login, t.account_type, j.repo_full_name, t.provider
		FROM vms v
		JOIN tenants t ON t.installation_id = v.installation_id
		JOIN vm_requests r ON r.id = v.request_id
		JOIN jobs j ON j.id = r.job_id
		WHERE v.github_runner_id IS NOT NULL AND NOT v.runner_cleaned AND v.status IN ('destroyed', 'failed')
		ORDER BY v.destroyed_at NULLS LAST LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[RunnerCleanup])
}

func (s *Store) MarkRunnerCleaned(ctx context.Context, vmID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE vms SET runner_cleaned = true, updated_at = now() WHERE id = $1`, vmID)
	return err
}
