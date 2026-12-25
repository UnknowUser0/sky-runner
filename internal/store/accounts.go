package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrSetupDone: akun pertama sudah dibuat, setup tidak bisa diulang.
var ErrSetupDone = errors.New("setup sudah selesai")

// User adalah akun admin konsol.
type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"email"` // kolom users.username berisi email (huruf kecil)
	Role        string `json:"role"`  // "admin" atau "user"
	GitHubLogin string `json:"github_login,omitempty"`
	Avatar      string `json:"avatar,omitempty"`
	// Logins: nama akun GitLab dan Gitea yang dikaitkan. Hanya diisi SessionUser dan daftar pengguna.
	Logins map[string]string `json:"logins,omitempty"`
}

const userCols = `id, username, role, coalesce(github_login, ''), coalesce(github_avatar, '')`

// UserCount dipakai untuk menentukan apakah konsol masih perlu setup.
func (s *Store) UserCount(ctx context.Context) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*)::int FROM users`).Scan(&n)
	return n, err
}

// CreateFirstUser membuat super admin hanya bila belum ada user. Kunci advisory
// membuat dua setup bersamaan tidak sama-sama lolos.
func (s *Store) CreateFirstUser(ctx context.Context, username, hash string) (*User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7340001)`); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM users`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrSetupDone
		}
		u.Username, u.Role = username, "admin"
		return tx.QueryRow(ctx, `INSERT INTO users (username, password_hash, super_admin) VALUES ($1, $2, true) RETURNING id`, username, hash).Scan(&u.ID)
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UserByName mengembalikan user dan hash passwordnya (ErrNotFound bila tidak ada).
func (s *Store) UserByName(ctx context.Context, username string) (*User, string, error) {
	var u User
	var hash string
	err := s.Pool.QueryRow(ctx, `SELECT `+userCols+`, password_hash FROM users
		WHERE lower(username) = lower($1) AND password_hash IS NOT NULL AND NOT disabled`, username).
		Scan(&u.ID, &u.Username, &u.Role, &u.GitHubLogin, &u.Avatar, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return &u, hash, err
}

func hashSession(tok string) []byte { h := sha256.Sum256([]byte(tok)); return h[:] }

// CreateSession membuat token acak; hanya hash-nya yang disimpan. Waktu masuk terakhir ikut
// dicatat, karena hanya akun yang pernah masuk yang bisa dinaikkan menjadi admin.
func (s *Store) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	_, err := s.Pool.Exec(ctx, `
		WITH gc AS (DELETE FROM sessions WHERE expires_at < now()),
		     seen AS (UPDATE users SET last_login_at = now() WHERE id = $2)
		INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + $3::interval)`,
		hashSession(tok), userID, ttl.String())
	return tok, err
}

func (s *Store) SessionUser(ctx context.Context, tok string) (*User, error) {
	var u User
	err := s.Pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.role, coalesce(u.github_login, ''), coalesce(u.github_avatar, ''), `+forgeLogins("u")+`
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND NOT u.disabled`, hashSession(tok)).
		Scan(&u.ID, &u.Username, &u.Role, &u.GitHubLogin, &u.Avatar, &u.Logins)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *Store) DeleteSession(ctx context.Context, tok string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashSession(tok))
	return err
}

// Setting membaca satu pengaturan (nil, nil bila belum ada).
func (s *Store) Setting(ctx context.Context, key string) ([]byte, error) {
	var v []byte
	err := s.Pool.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

// PutSettings menulis beberapa pengaturan dalam satu transaksi.
func (s *Store) PutSettings(ctx context.Context, kv map[string][]byte) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		for k, v := range kv {
			if _, err := tx.Exec(ctx, `
				INSERT INTO settings (key, value) VALUES ($1, $2)
				ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, k, v); err != nil {
				return err
			}
		}
		return nil
	})
}

// Users mengembalikan daftar akun admin (untuk CLI).
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+userCols+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[User])
}

// SetUserPassword mengganti hash password dan mencabut semua sesi user itu.
func (s *Store) SetUserPassword(ctx context.Context, username, hash string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `UPDATE users SET password_hash = $2 WHERE lower(username) = lower($1) RETURNING id`, username, hash).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM cli_tokens WHERE user_id = $1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id)
		return err
	})
}
