package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ProviderGitHub: tenant dari instalasi GitHub App. Selain ini, tenant punya baris di tabel forges.
const ProviderGitHub = "github"

// Forge adalah koneksi ke satu pemilik di server Gitea atau GitLab. Token dan Secret terenkripsi.
type Forge struct {
	ID      int64 // tenants.installation_id
	Kind    string
	BaseURL string
	Owner   string
	Token   []byte
	Secret  []byte

	// Hanya akun yang masuk lewat OAuth (ADR-0008); ExternalID 0 = koneksi access token milik admin.
	ExternalID int64
	Refresh    []byte
	Expires    *time.Time
}

const forgeSelect = `SELECT f.installation_id, t.provider, f.base_url, f.owner, f.token, f.webhook_secret,
	coalesce(f.external_id, 0), f.refresh_token, f.token_expires_at
	FROM forges f JOIN tenants t ON t.installation_id = f.installation_id WHERE f.token IS NOT NULL`

// Forges: semua koneksi access token yang aktif.
func (s *Store) Forges(ctx context.Context) ([]Forge, error) {
	rows, err := s.Pool.Query(ctx, forgeSelect+` AND f.external_id IS NULL ORDER BY f.owner, f.installation_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Forge])
}

// Forge: ErrNotFound bila koneksi tidak ada atau sudah diputus.
func (s *Store) Forge(ctx context.Context, id int64) (*Forge, error) {
	rows, err := s.Pool.Query(ctx, forgeSelect+` AND f.installation_id = $1`, id)
	if err != nil {
		return nil, err
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[Forge])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return f, err
}

// SaveForge membuat koneksi beserta tenant-nya. Server dan pemilik yang sama memakai tenant lama:
// tokennya diganti, webhook secret yang masih aktif dipertahankan supaya webhook terpasang tetap jalan.
func (s *Store) SaveForge(ctx context.Context, f Forge, accountType string) (id int64, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE forges SET token = $3, webhook_secret = coalesce(webhook_secret, $4)
			WHERE base_url = $1 AND owner = $2 AND external_id IS NULL RETURNING installation_id`, f.BaseURL, f.Owner, f.Token, f.Secret).Scan(&id)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE tenants SET provider = $2, account_type = $3, updated_at = now() WHERE installation_id = $1`, id, f.Kind, accountType)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO tenants (installation_id, account_login, account_type, provider) VALUES (nextval('forge_ids'), $1, $2, $3)
			RETURNING installation_id`, f.Owner, accountType, f.Kind).Scan(&id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO forges (installation_id, base_url, owner, token, webhook_secret) VALUES ($1, $2, $3, $4, $5)`,
			id, f.BaseURL, f.Owner, f.Token, f.Secret)
		return err
	})
	return id, err
}

// DisconnectForge menghapus kredensial dan membatalkan job yang belum mendapat VM.
// Tenant, limit, dan riwayat job tetap ada.
func (s *Store) DisconnectForge(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return dropForge(ctx, tx, id)
	})
}

func dropForge(ctx context.Context, tx pgx.Tx, id int64) error {
	tag, err := tx.Exec(ctx, `UPDATE forges SET token = NULL, webhook_secret = NULL, refresh_token = NULL WHERE installation_id = $1 AND token IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tenant_repos WHERE installation_id = $1`, id); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE vm_requests SET status = 'cancelled', updated_at = now() WHERE installation_id = $1 AND status = 'pending'`, id)
	return err
}

// resolveExternal mencari nomor internal job dari platform selain GitHub dan mengisi ev.JobID.
// Lock baris tenant membuat webhook bersamaan untuk job yang sama tidak membuat dua baris.
func resolveExternal(ctx context.Context, tx pgx.Tx, ev *JobEvent) (known bool, err error) {
	if err := tx.QueryRow(ctx, `SELECT installation_id FROM tenants WHERE installation_id = $1 FOR UPDATE`, ev.InstallationID).Scan(&ev.InstallationID); err != nil {
		return false, err
	}
	var status string
	err = tx.QueryRow(ctx, `SELECT id, status FROM jobs WHERE installation_id = $1 AND external_id = $2 ORDER BY id DESC LIMIT 1`,
		ev.InstallationID, ev.ExternalID).Scan(&ev.JobID, &status)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	switch {
	// Gitea lama memakai nomor yang sama saat job dijalankan ulang: job yang sudah berakhir lalu antre lagi = baris baru.
	case ev.Action == "queued" && (!found || status == "completed" || status == "rejected" || status == "orphaned"):
	case found:
		return true, nil
	// in_progress sampai sebelum queued, dan yang mengambilnya memang VM kita.
	case ev.Action == "in_progress" && isVM(ev.RunnerName):
	default:
		return false, nil
	}
	return true, tx.QueryRow(ctx, `SELECT nextval('forge_ids')`).Scan(&ev.JobID)
}
