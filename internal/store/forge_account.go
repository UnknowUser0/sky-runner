package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrAdminLogin: admin yang punya password hanya masuk dengan itu, supaya akun platform yang dibobol tidak membuka control plane.
var ErrAdminLogin = errors.New("admin yang punya password masuk dengan email dan password")

// ForgeAccount adalah akun GitLab atau Gitea yang baru menyetujui aplikasi kita. Rahasianya terenkripsi.
type ForgeAccount struct {
	Kind, BaseURL, Login string
	ExternalID           int64
	Token, Refresh       []byte
	Expires              *time.Time
	Secret               []byte // dipakai hanya bila akun ini belum punya webhook secret
}

// IsForge: nomor tenant milik Gitea atau GitLab (sequence forge_ids), bukan instalasi GitHub.
func IsForge(installation int64) bool { return installation >= 1<<52 }

// forgeLogins: ekspresi JSON {"gitlab": "nama"} untuk baris users dengan alias itu.
func forgeLogins(users string) string {
	return `(SELECT coalesce(jsonb_object_agg(t.provider, f.owner), '{}') FROM user_installations ui
		JOIN forges f ON f.installation_id = ui.installation_id JOIN tenants t ON t.installation_id = ui.installation_id
		WHERE ui.user_id = ` + users + `.id AND f.external_id IS NOT NULL)`
}

// LinkForge menyimpan akun GitLab atau Gitea. userID 0 = masuk: pemilik akun itu, atau akun baru bila create.
// Selain itu akunnya dikaitkan ke user tersebut. Email tidak pernah dipakai untuk mencocokkan akun.
func (s *Store) LinkForge(ctx context.Context, userID int64, a ForgeAccount, create bool) (uid, id int64, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var owner int64
		err := tx.QueryRow(ctx, `SELECT f.installation_id, coalesce((SELECT ui.user_id FROM user_installations ui WHERE ui.installation_id = f.installation_id LIMIT 1), 0)
			FROM forges f WHERE f.base_url = $1 AND f.external_id = $2 FOR UPDATE`, a.BaseURL, a.ExternalID).Scan(&id, &owner)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		uid = userID
		switch {
		case userID != 0 && owner != 0 && owner != userID:
			return fmt.Errorf("%w: akun ini sudah dikaitkan ke pengguna lain", ErrConflict)
		case userID == 0 && owner != 0:
			var disabled, needsPassword bool
			if err := tx.QueryRow(ctx, `SELECT disabled, role = 'admin' AND password_hash IS NOT NULL FROM users WHERE id = $1 FOR UPDATE`, owner).Scan(&disabled, &needsPassword); err != nil {
				return err
			}
			if disabled {
				return ErrDisabled
			}
			if needsPassword {
				return ErrAdminLogin
			}
			uid = owner
			if _, err := tx.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, uid); err != nil {
				return err
			}
		case userID == 0 && !create:
			return ErrNotFound
		case userID == 0:
			// Alamat buatan yang unik per akun; email asli tidak perlu diminta.
			host := "forge"
			if u, err := url.Parse(a.BaseURL); err == nil && u.Hostname() != "" {
				host = u.Hostname()
			}
			email := fmt.Sprintf("%s-%d+%s@users.noreply.%s", a.Kind, a.ExternalID, strings.ToLower(a.Login), host)
			if err := tx.QueryRow(ctx, `INSERT INTO users (username, role, last_login_at) VALUES ($1, 'user', now()) RETURNING id`, email).Scan(&uid); err != nil {
				return err
			}
			name := map[string]string{"gitlab": "GitLab", "gitea": "Gitea"}[a.Kind]
			if err := notifyAdmin(ctx, tx, "user_joined", "info", "Pengguna baru bergabung", a.Login+" mendaftar lewat "+name+".", "#/users", ""); err != nil {
				return err
			}
		}
		// Satu akun per platform. Kaitan ke server lama (alamatnya sudah diganti admin) dilepas.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, uid); err != nil {
			return err
		}
		var other string
		err = tx.QueryRow(ctx, `SELECT f.owner FROM user_installations ui JOIN forges f USING (installation_id) JOIN tenants t USING (installation_id)
			WHERE ui.user_id = $1 AND t.provider = $2 AND f.base_url = $3 AND f.external_id <> $4`, uid, a.Kind, a.BaseURL, a.ExternalID).Scan(&other)
		if err == nil {
			return fmt.Errorf("%w: Anda sudah mengaitkan akun %s. Putuskan dulu di halaman Akun", ErrConflict, other)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := dropUserForges(ctx, tx, uid, a.Kind, a.BaseURL); err != nil {
			return err
		}
		if id == 0 {
			// Repo tidak pernah ikut otomatis: mode "selected" dengan daftar kosong.
			if err := tx.QueryRow(ctx, `INSERT INTO tenants (installation_id, account_login, account_type, provider, repo_mode)
				VALUES (nextval('forge_ids'), $1, 'User', $2, 'selected') RETURNING installation_id`, a.Login, a.Kind).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO forges (installation_id, base_url, owner, external_id) VALUES ($1, $2, $3, $4)`,
				id, a.BaseURL, a.Login, a.ExternalID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE forges SET owner = $2, token = $3, refresh_token = $4, token_expires_at = $5,
			webhook_secret = coalesce(webhook_secret, $6) WHERE installation_id = $1`, id, a.Login, a.Token, a.Refresh, a.Expires, a.Secret); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tenants SET account_login = $2, updated_at = now() WHERE installation_id = $1`, id, a.Login); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_installations (user_id, installation_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, uid, id)
		return err
	})
	return uid, id, err
}

// dropUserForges melepas akun GitLab dan Gitea milik user. kind "" = semua platform; keep = alamat server yang dipertahankan.
func dropUserForges(ctx context.Context, tx pgx.Tx, userID int64, kind string, keep ...string) error {
	rows, err := tx.Query(ctx, `SELECT f.installation_id FROM user_installations ui JOIN forges f USING (installation_id) JOIN tenants t USING (installation_id)
		WHERE ui.user_id = $1 AND f.external_id IS NOT NULL AND ($2 = '' OR t.provider = $2) AND NOT (f.base_url = ANY(coalesce($3::text[], '{}')))`, userID, kind, keep)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := dropForge(ctx, tx, id); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_installations WHERE installation_id = $1`, id); err != nil {
			return err
		}
	}
	return nil
}

// UnlinkForge memutus akun GitLab atau Gitea dari user. Ditolak bila itu satu-satunya cara ia masuk.
func (s *Store) UnlinkForge(ctx context.Context, userID, id int64) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var other bool
		if err := tx.QueryRow(ctx, `SELECT password_hash IS NOT NULL OR github_id IS NOT NULL FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&other); err != nil {
			return err
		}
		var mine bool
		var more int
		if err := tx.QueryRow(ctx, `SELECT coalesce(bool_or(f.installation_id = $2), false), count(*) FILTER (WHERE f.installation_id <> $2)
			FROM user_installations ui JOIN forges f USING (installation_id) WHERE ui.user_id = $1 AND f.external_id IS NOT NULL`, userID, id).Scan(&mine, &more); err != nil {
			return err
		}
		if !mine {
			return ErrNotFound
		}
		if !other && more == 0 {
			return fmt.Errorf("%w: ini satu-satunya cara Anda masuk. Kaitkan akun lain dulu", ErrConflict)
		}
		if err := dropForge(ctx, tx, id); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_installations WHERE installation_id = $1`, id); err != nil {
			return err
		}
		return touchTenant(ctx, tx, id)
	})
}

// HasForgeOnlyUser: ada akun aktif tanpa password yang masuk lewat platform ini.
func (s *Store) HasForgeOnlyUser(ctx context.Context, kind string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN user_installations ui ON ui.user_id = u.id
		JOIN forges f USING (installation_id) JOIN tenants t USING (installation_id)
		WHERE NOT u.disabled AND u.password_hash IS NULL AND f.external_id IS NOT NULL AND t.provider = $1)`, kind).Scan(&ok)
	return ok, err
}

// RefreshForge memperbarui token yang kedaluwarsa sebelum `before`. Barisnya dikunci selama fn berjalan
// karena refresh token GitLab hanya berlaku sekali; yang menunggu memakai hasil yang pertama.
func (s *Store) RefreshForge(ctx context.Context, id int64, before time.Time, fn func(*Forge) error) (*Forge, error) {
	var f *Forge
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, forgeSelect+` AND f.installation_id = $1 FOR UPDATE OF f`, id)
		if err != nil {
			return err
		}
		f, err = pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[Forge])
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil || f.Expires == nil || f.Expires.After(before) {
			return err
		}
		if err := fn(f); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE forges SET token = $2, refresh_token = $3, token_expires_at = $4 WHERE installation_id = $1`, id, f.Token, f.Refresh, f.Expires)
		return err
	})
	return f, err
}

// ForgesToRefresh: akun dengan repo aktif yang tokennya hampir habis. Yang sudah lewat sejam berarti
// pembaruannya terus gagal; ia dicoba lagi saat dipakai saja.
func (s *Store) ForgesToRefresh(ctx context.Context, before time.Time) ([]int64, error) {
	rows, err := s.Pool.Query(ctx, `SELECT installation_id FROM forges f WHERE external_id IS NOT NULL AND token IS NOT NULL
		AND token_expires_at < $1 AND token_expires_at > now() - interval '1 hour'
		AND EXISTS (SELECT 1 FROM tenant_repos r WHERE r.installation_id = f.installation_id) ORDER BY token_expires_at LIMIT 100`, before)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// ForgeExpired memberi tahu pemilik akun bahwa ia harus masuk lagi. Sekali per token.
func (s *Store) ForgeExpired(ctx context.Context, f *Forge) error {
	name := map[string]string{"gitlab": "GitLab", "gitea": "Gitea"}[f.Kind]
	var at int64
	if f.Expires != nil {
		at = f.Expires.Unix()
	}
	return notifyTenant(ctx, s.Pool, f.ID, "forge_expired", "error", "Sambungan "+name+" terputus",
		"Job dari "+f.Owner+" tidak bisa dijalankan sampai Anda mengaitkan "+name+" lagi.", "#/account", fmt.Sprintf("forge_expired:%d:%d", f.ID, at))
}

// ForgeRepo adalah repo yang diaktifkan pengguna. HookID 0 = webhook-nya belum terpasang.
type ForgeRepo struct {
	ID     int64
	Name   string
	HookID int64
}

const forgeRepoSelect = `SELECT external_id, repo_full_name, coalesce(hook_id, 0) FROM tenant_repos WHERE installation_id = $1 AND external_id IS NOT NULL`

func (s *Store) ForgeRepos(ctx context.Context, id int64) ([]ForgeRepo, error) {
	rows, err := s.Pool.Query(ctx, forgeRepoSelect, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ForgeRepo])
}

func (s *Store) ForgeRepo(ctx context.Context, id, repo int64) (ForgeRepo, error) {
	rows, err := s.Pool.Query(ctx, forgeRepoSelect+` AND external_id = $2`, id, repo)
	if err != nil {
		return ForgeRepo{}, err
	}
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ForgeRepo])
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// AddForgeRepo memesan repo untuk akun ini sebelum webhook-nya dipasang. hook > 0 = sudah terpasang.
func (s *Store) AddForgeRepo(ctx context.Context, id, repo int64, base, name string) (hook int64, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forges WHERE base_url = $1 AND external_id IS NULL AND token IS NOT NULL
			AND starts_with(lower($2), lower(owner) || '/'))`, base, name).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fmt.Errorf("%w: repo ini sudah disambungkan admin", ErrConflict)
		}
		err := tx.QueryRow(ctx, `INSERT INTO tenant_repos (installation_id, repo_full_name, base_url, external_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (base_url, external_id) WHERE external_id IS NOT NULL DO UPDATE SET repo_full_name = EXCLUDED.repo_full_name
			WHERE tenant_repos.installation_id = EXCLUDED.installation_id RETURNING coalesce(hook_id, 0)`, id, name, base, repo).Scan(&hook)
		var pe *pgconn.PgError
		if errors.Is(err, pgx.ErrNoRows) || errors.As(err, &pe) && pe.Code == "23505" {
			return fmt.Errorf("%w: repo ini sudah diaktifkan akun lain", ErrConflict)
		}
		if err != nil {
			return err
		}
		return touchTenant(ctx, tx, id)
	})
	return hook, err
}

func touchTenant(ctx context.Context, db execer, id int64) error {
	_, err := db.Exec(ctx, `UPDATE tenants SET updated_at = now() WHERE installation_id = $1`, id)
	return err
}

func (s *Store) SetForgeHook(ctx context.Context, id, repo, hook int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE tenant_repos SET hook_id = $3 WHERE installation_id = $1 AND external_id = $2`, id, repo, hook)
	return err
}

func (s *Store) RenameForgeRepo(ctx context.Context, id, repo int64, name string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE tenant_repos SET repo_full_name = $3 WHERE installation_id = $1 AND external_id = $2`, id, repo, name)
	return err
}

func (s *Store) RemoveForgeRepo(ctx context.Context, id, repo int64) error {
	if _, err := s.Pool.Exec(ctx, `DELETE FROM tenant_repos WHERE installation_id = $1 AND external_id = $2`, id, repo); err != nil {
		return err
	}
	return touchTenant(ctx, s.Pool, id)
}
