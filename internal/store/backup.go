package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Cadangan disk sandbox. Host hanya mencadangkan yang sedang tidur, jadi isinya selalu utuh. Saat host-nya
// hilang, host lain mengambilnya lewat claim (claimSandbox) dan memulihkan disknya.

// ErrSandboxRestore: pemulihan diminta, tetapi tidak ada yang bisa atau perlu dipulihkan.
var ErrSandboxRestore = errors.New("Cadangan tidak bisa dipulihkan: host-nya sudah kembali, atau cadangannya tidak ada.")

// ErrSandboxLost: host-nya hilang dan cadangannya lebih lama dari isi terakhir, atau tidak ada.
var ErrSandboxLost = errors.New("Host sandbox ini mati. Tunggu host kembali, atau buka halaman sandbox di konsol untuk melihat cadangannya.")

const (
	// hostGoneSQL: 5 menit, supaya restart atau upgrade agent tidak memindahkan sandbox.
	hostGoneSQL = `(h.status = 'revoked' OR coalesce(h.last_heartbeat_at, h.created_at) < now() - interval '5 minutes')`
	// hostRestoresSQL: agent sebelum v0.11 belum bisa memulihkan cadangan.
	hostRestoresSQL = `(h.agent_version <> '' AND h.agent_version !~ '^v?0\.([0-9]|10)\.')`
	// backupFresh: tidak ada yang berubah sejak cadangan dibuat. claimed_at diperbarui setiap kali VM akan menyala.
	backupFresh = `(s.backup_at IS NOT NULL AND s.backup_at >= coalesce(s.claimed_at, s.created_at))`
	// backupBusy menahan pembuangan objek sampai alamat unggah yang terakhir diberikan pasti kedaluwarsa.
	backupBusy = BackupURLTTL + 10*time.Minute
)

// BackupURLTTL: umur alamat unggah dan unduh satu potongan.
const BackupURLTTL = time.Hour

// SandboxesToBackup: sandbox yang tidur di host ini dan isinya mungkin berubah sejak cadangan terakhir.
func (s *Store) SandboxesToBackup(ctx context.Context, hostID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT s.id FROM sandboxes s WHERE s.host_id = $1 AND `+backupable+` AND NOT `+backupFresh+`
		ORDER BY s.slept_at LIMIT 100`, hostID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

const backupable = `s.status = 'sleeping' AND s.home_host_id IS NULL AND s.booted_at IS NOT NULL AND s.user_id IS NOT NULL`

// BackupNeeds: potongan ini belum ada di cadangan yang sekarang. ErrConflict bila host ini tidak boleh mencadangkannya.
func (s *Store) BackupNeeds(ctx context.Context, hostID, id, chunk string) (needed bool, err error) {
	err = s.Pool.QueryRow(ctx, `UPDATE sandboxes s SET backup_used = true WHERE s.id = $1 AND s.host_id = $2 AND `+backupable+`
		RETURNING NOT coalesce($3 = ANY(s.backup_chunks), false)`, id, hostID, chunk).Scan(&needed)
	return needed, backupConflict(err)
}

func backupConflict(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: sandbox tidak sedang tidur di host ini", ErrConflict)
	}
	return err
}

// Backup adalah isi satu cadangan.
type Backup struct {
	ImageVersion string   `json:"image_version"`
	Size         int64    `json:"size"`
	Chunks       []string `json:"chunks"`
}

// SaveBackup menjadikan b cadangan sandbox ini. Potongannya sudah harus ada semua di bucket.
func (s *Store) SaveBackup(ctx context.Context, hostID, id string, b Backup) error {
	var ok bool
	return backupConflict(s.Pool.QueryRow(ctx, `UPDATE sandboxes s SET backup_at = now(), backup_image = $3, backup_size = $4, backup_chunks = $5,
		  backup_error = NULL, updated_at = now()
		WHERE s.id = $1 AND s.host_id = $2 AND `+backupable+` RETURNING true`, id, hostID, b.ImageVersion, b.Size, b.Chunks).Scan(&ok))
}

// BackupBroken: chunk milik cadangan yang tercatat ternyata tidak ada di bucket. Cadangan itu tidak bisa
// dipulihkan, jadi dilupakan supaya agent mengunggah semuanya lagi.
func (s *Store) BackupBroken(ctx context.Context, id, chunk string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sandboxes SET backup_at = NULL, backup_chunks = NULL, updated_at = now()
		WHERE id = $1 AND $2 = ANY(backup_chunks)`, id, chunk)
	return err
}

func (s *Store) BackupFailed(ctx context.Context, hostID, id, reason string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sandboxes s SET backup_error = $3, updated_at = now()
		WHERE s.id = $1 AND s.host_id = $2 AND s.status = 'sleeping' AND s.backup_error IS DISTINCT FROM $3`, id, hostID, truncate(reason, 300))
	return err
}

// RestoringBackup: cadangan yang sedang dipulihkan host ini.
func (s *Store) RestoringBackup(ctx context.Context, hostID, id string) (b Backup, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT backup_image, backup_size, backup_chunks FROM sandboxes
		WHERE id = $1 AND host_id = $2 AND status = 'provisioning' AND home_host_id IS NOT NULL AND backup_at IS NOT NULL`, id, hostID).
		Scan(&b.ImageVersion, &b.Size, &b.Chunks)
	if errors.Is(err, pgx.ErrNoRows) {
		err = fmt.Errorf("%w: sandbox tidak sedang dipulihkan di host ini", ErrConflict)
	}
	return b, err
}

// RestoreSandbox: pemiliknya setuju melanjutkan dari cadangan walau isinya lebih lama. Host yang punya tempat
// mengambilnya; bila host asalnya kembali lebih dulu, disk aslinya yang dipakai.
func (s *Store) RestoreSandbox(ctx context.Context, userID int64, id string) error {
	if !s.Backups {
		return ErrSandboxRestore
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE sandboxes s SET home_host_id = s.host_id, home_disk = s.disk, wake_requested_at = now(), failure_reason = NULL, updated_at = now()
		FROM hosts h WHERE h.id = s.host_id AND `+hostGoneSQL+` AND s.id = $1 AND s.user_id = $2 AND s.status = 'sleeping'
		  AND s.home_host_id IS NULL AND s.backup_at IS NOT NULL`, id, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSandboxRestore
	}
	return err
}

// BackupsToPurge: sandbox yang dihapus tetapi cadangannya masih di bucket. Termasuk 'stopping', karena host yang
// mati tidak pernah melapor bahwa disknya sudah dihapus. Cadangan yang tercatat langsung dibuang; sapuan kedua
// setelah backupBusy mengambil potongan dari unggahan yang masih berjalan saat sandbox dihapus.
func (s *Store) BackupsToPurge(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM sandboxes WHERE backup_used AND status IN ('stopping', 'destroyed', 'failed')
		AND (backup_at IS NOT NULL OR updated_at < now() - $1::interval) ORDER BY updated_at LIMIT 20`, interval(backupBusy))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Store) BackupPurged(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sandboxes SET backup_used = updated_at >= now() - $2::interval, backup_at = NULL, backup_chunks = NULL WHERE id = $1`, id, interval(backupBusy))
	return err
}
