package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrDisabled: akun dinonaktifkan admin.
var ErrDisabled = errors.New("akun dinonaktifkan")

// ErrProtected: super admin tidak bisa diubah lewat konsol, oleh admin mana pun.
var ErrProtected = errors.New("super admin tidak bisa diubah admin lain")

// UserRow adalah akun beserta status untuk halaman admin.
type UserRow struct {
	User
	Disabled  bool       `json:"disabled"`
	CreatedAt time.Time  `json:"created_at"`
	LastLogin *time.Time `json:"last_login"`
	Tenants   int        `json:"tenants"`
	// SuperAdmin: admin pertama, terlindung dari admin lain.
	SuperAdmin bool `json:"super_admin"`
	// HasPassword: bisa masuk dengan email dan password (syarat menjadi admin).
	HasPassword bool `json:"has_password"`
}

func (s *Store) ListUsers(ctx context.Context) ([]UserRow, error) {
	return s.users(ctx, `ORDER BY role, username`)
}

func (s *Store) users(ctx context.Context, rest string, args ...any) ([]UserRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+userCols+`, disabled, created_at, last_login_at,
		       (SELECT count(*) FROM user_installations ui WHERE ui.user_id = users.id)::int,
		       super_admin, password_hash IS NOT NULL, `+forgeLogins("users")+`
		FROM users `+rest, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserRow{}
	for rows.Next() {
		var u UserRow
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.GitHubLogin, &u.Avatar, &u.Disabled, &u.CreatedAt, &u.LastLogin, &u.Tenants, &u.SuperAdmin, &u.HasPassword, &u.Logins); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CreateUser membuat akun lokal (admin) dengan password.
func (s *Store) CreateUser(ctx context.Context, username, hash, role string) (*User, error) {
	u := User{Username: username, Role: role}
	err := s.Pool.QueryRow(ctx, `INSERT INTO users (username, password_hash, role) VALUES ($1, $2, $3) RETURNING id`,
		username, hash, role).Scan(&u.ID)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return nil, fmt.Errorf("%w: username %q sudah dipakai", ErrConflict, username)
	}
	return &u, err
}

// lastAdminGuard menolak perubahan yang meninggalkan sistem tanpa admin aktif.
func lastAdminGuard(ctx context.Context, tx pgx.Tx, id int64) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM users WHERE role = 'admin' AND NOT disabled AND id <> $1`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: harus tersisa minimal satu admin aktif", ErrConflict)
	}
	return nil
}

// lockUser mengunci baris user yang akan diubah. Super admin selalu ditolak di sini, jadi
// perlindungannya berlaku di server untuk setiap jalur, bukan hanya disembunyikan di UI.
func lockUser(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	var role string
	var super bool
	err := tx.QueryRow(ctx, `SELECT role, super_admin FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&role, &super)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", ErrNotFound
	case err != nil:
		return "", err
	case super:
		return "", ErrProtected
	}
	return role, nil
}

// SetUserRole menaikkan pengguna menjadi admin ("admin") atau menurunkan admin menjadi pengguna
// ("user"). by: email admin yang mengubah, untuk notifikasi admin.
//
// Yang bisa dinaikkan hanya akun aktif yang sudah pernah masuk dan punya password: admin wajib
// masuk dengan email dan password (login GitHub ditolak untuk admin), jadi akun yang hanya
// masuk lewat GitHub akan terkunci bila dijadikan admin.
func (s *Store) SetUserRole(ctx context.Context, id int64, role, by string) error {
	if role != "admin" && role != "user" {
		return fmt.Errorf("%w: role harus admin atau user", ErrInvalidValue)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		cur, err := lockUser(ctx, tx, id)
		if err != nil || cur == role {
			return err
		}
		var name string
		var disabled, hasPassword, seen bool
		if err := tx.QueryRow(ctx, `SELECT coalesce(github_login, username), disabled, password_hash IS NOT NULL, last_login_at IS NOT NULL
			FROM users WHERE id = $1`, id).Scan(&name, &disabled, &hasPassword, &seen); err != nil {
			return err
		}
		if role == "admin" {
			switch {
			case disabled:
				return fmt.Errorf("%w: aktifkan akun ini dulu sebelum dijadikan admin", ErrConflict)
			case !seen:
				return fmt.Errorf("%w: akun ini belum pernah masuk", ErrConflict)
			case !hasPassword:
				return fmt.Errorf("%w: akun ini belum punya password, sedangkan admin wajib masuk dengan email dan password", ErrConflict)
			}
		} else if err := lastAdminGuard(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET role = $2 WHERE id = $1`, id, role); err != nil {
			return err
		}
		body := name + " dijadikan admin oleh " + by + "."
		if role == "user" {
			// Sesi admin yang sedang terbuka tidak dipakai lagi; masuk ulang ke workspace pengguna.
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
				return err
			}
			body = name + " dijadikan pengguna oleh " + by + "."
		}
		return notifyAdmin(ctx, tx, "role_changed", "info", "Peran pengguna diubah", body, "#/users", "")
	})
}

// SetSuperAdmin memindahkan status super admin ke admin aktif lain yang punya password.
// Hanya dari server (CLI), karena konsol tidak boleh mengubah super admin.
func (s *Store) SetSuperAdmin(ctx context.Context, username string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id int64
		var role string
		var disabled, hasPassword bool
		err := tx.QueryRow(ctx, `SELECT id, role, disabled, password_hash IS NOT NULL FROM users WHERE lower(username) = lower($1) FOR UPDATE`, username).
			Scan(&id, &role, &disabled, &hasPassword)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if role != "admin" || disabled || !hasPassword {
			return fmt.Errorf("%w: super admin harus admin aktif yang masuk dengan password", ErrConflict)
		}
		// Dua langkah: indeks unik dicek per baris, jadi yang lama dilepas dulu.
		if _, err := tx.Exec(ctx, `UPDATE users SET super_admin = false WHERE super_admin AND id <> $1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE users SET super_admin = true WHERE id = $1`, id)
		return err
	})
}

func (s *Store) SetUserDisabled(ctx context.Context, id int64, disabled bool) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		role, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if disabled && role == "admin" {
			if err := lastAdminGuard(ctx, tx, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET disabled = $2 WHERE id = $1`, id, disabled); err != nil {
			return err
		}
		if disabled {
			if _, err := tx.Exec(ctx, `DELETE FROM cli_tokens WHERE user_id = $1`, id); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id)
			return err
		}
		return nil
	})
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		role, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if role == "admin" {
			if err := lastAdminGuard(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := dropUserForges(ctx, tx, id, ""); err != nil { // token miliknya tidak boleh tertinggal
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
		return err
	})
}

// Install adalah satu instalasi GitHub App yang bisa diakses user.
type Install struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Type  string `json:"type"`
}

// SyncUserInstallations mengganti daftar instalasi milik user dengan hasil dari GitHub
// dan memastikan tenant-nya ada (sebelum job pertama pun). GitHub juga menyebut instalasi akun
// pribadi milik orang lain bila user berkolaborasi di salah satu reponya; itu tidak ikut disimpan.
func (s *Store) SyncUserInstallations(ctx context.Context, userID int64, in []Install) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var me string
		if err := tx.QueryRow(ctx, `SELECT coalesce(github_login, '') FROM users WHERE id = $1`, userID).Scan(&me); err != nil {
			return err
		}
		ids := make([]int64, 0, len(in))
		for _, i := range in {
			if i.Type != "Organization" && (i.Type != "User" || !strings.EqualFold(i.Login, me)) {
				continue
			}
			ids = append(ids, i.ID)
			if _, err := tx.Exec(ctx, `
				INSERT INTO tenants (installation_id, account_login, account_type) VALUES ($1, $2, $3)
				ON CONFLICT (installation_id) DO UPDATE SET account_login = EXCLUDED.account_login, updated_at = now()`,
				i.ID, i.Login, i.Type); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO user_installations (user_id, installation_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, i.ID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `DELETE FROM user_installations ui USING tenants t WHERE ui.user_id = $1 AND NOT (ui.installation_id = ANY($2::bigint[]))
			AND t.installation_id = ui.installation_id AND t.provider = 'github'`, userID, ids)
		return err
	})
}

func (s *Store) UserTenants(ctx context.Context, userID int64) ([]TenantRow, error) {
	return s.scanTenants(ctx, `tenants t WHERE t.installation_id IN (SELECT installation_id FROM user_installations WHERE user_id = $1)`, userID)
}

func (s *Store) UserOwns(ctx context.Context, userID, installation int64) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_installations WHERE user_id = $1 AND installation_id = $2)`, userID, installation).Scan(&ok)
	return ok, err
}

// JobFilter menyaring riwayat job milik user. Status: "" (semua), running (termasuk
// antre), success, failed, atau rejected. Page mulai dari 1.
type JobFilter struct {
	Status string
	Repo   string
	Page   int
}

// JobPage adalah satu halaman riwayat. All dan Running mengabaikan filter.
type JobPage struct {
	Jobs    []JobRow `json:"jobs"`
	Total   int      `json:"total"`
	All     int      `json:"all"`
	Running int      `json:"running"`
	Page    int      `json:"page"`
	PerPage int      `json:"per_page"`
	Repos   []string `json:"repos"`
}

func (s *Store) UserJobs(ctx context.Context, userID int64, f JobFilter) (*JobPage, error) {
	const mine = `j.installation_id IN (SELECT installation_id FROM user_installations WHERE user_id = $1)`
	const match = `($2 = '' OR j.repo_full_name = $2) AND CASE $3
		WHEN '' THEN true
		WHEN 'running' THEN j.status IN ('queued', 'running')
		WHEN 'success' THEN j.status = 'completed' AND j.conclusion IN ('success', 'skipped', 'neutral')
		WHEN 'failed' THEN j.status = 'completed' AND j.conclusion IN ('failure', 'timed_out', 'startup_failure')
		WHEN 'rejected' THEN j.status = 'rejected'
		ELSE false END`
	p := &JobPage{PerPage: perPage}
	err := s.Pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE `+match+`), count(*), count(*) FILTER (WHERE j.status IN ('queued', 'running')),
		  coalesce(array_agg(DISTINCT j.repo_full_name ORDER BY j.repo_full_name), '{}')
		FROM jobs j WHERE `+mine, userID, f.Repo, f.Status).
		Scan(&p.Total, &p.All, &p.Running, &p.Repos)
	if err != nil {
		return nil, err
	}
	pg := newPage[JobRow](f.Page, p.Total, p.All)
	p.Page = pg.No
	p.Jobs, err = s.jobs(ctx, mine+` AND `+match, perPage, pg.offset(), userID, f.Repo, f.Status)
	return p, err
}

// TenantRepos mengembalikan mode repo dan daftar repo yang dipilih.
func (s *Store) TenantRepos(ctx context.Context, installation int64) (string, []string, error) {
	var mode string
	if err := s.Pool.QueryRow(ctx, `SELECT repo_mode FROM tenants WHERE installation_id = $1`, installation).Scan(&mode); errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	} else if err != nil {
		return "", nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT repo_full_name FROM tenant_repos WHERE installation_id = $1 ORDER BY 1`, installation)
	if err != nil {
		return "", nil, err
	}
	repos, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if repos == nil {
		repos = []string{}
	}
	return mode, repos, err
}

// SetTenantRepos menyimpan pilihan repo. mode "all" mengabaikan daftar.
func (s *Store) SetTenantRepos(ctx context.Context, installation int64, mode string, repos []string) error {
	if mode != "all" && mode != "selected" {
		return fmt.Errorf("%w: mode repo", ErrInvalidValue)
	}
	seen := map[string]bool{}
	list := []string{}
	for _, r := range repos {
		r = strings.TrimSpace(r)
		if n := strings.Count(r, "/"); n != 1 || len(r) > 140 || strings.ContainsAny(r, " \t\n") {
			return fmt.Errorf("%w: nama repo %q", ErrInvalidValue, r)
		}
		if !seen[r] {
			seen[r] = true
			list = append(list, r)
		}
	}
	sort.Strings(list)
	if len(list) > 5000 {
		return fmt.Errorf("%w: terlalu banyak repo", ErrInvalidValue)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tenants SET repo_mode = $2, updated_at = now() WHERE installation_id = $1`, installation, mode)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM tenant_repos WHERE installation_id = $1`, installation); err != nil {
			return err
		}
		if mode == "selected" {
			_, err = tx.Exec(ctx, `INSERT INTO tenant_repos (installation_id, repo_full_name) SELECT $1, unnest($2::text[])`, installation, list)
		}
		return err
	})
}
