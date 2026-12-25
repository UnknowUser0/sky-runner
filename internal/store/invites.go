package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// InviteTTL: masa berlaku tautan undangan.
const InviteTTL = 7 * 24 * time.Hour

// Invite adalah undangan yang belum dipakai.
type Invite struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

func hashInvite(tok string) []byte { h := sha256.Sum256([]byte("invite:" + tok)); return h[:] }

// CreateInvite membuat (atau memperbarui) undangan untuk email itu dan mengembalikan token
// asli, hanya sekali. Email yang sudah punya akun ditolak.
func (s *Store) CreateInvite(ctx context.Context, email, role string, invitedBy int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = $1)`, email).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: %s sudah punya akun", ErrConflict, email)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO invites (token_hash, email, role, invited_by, expires_at) VALUES ($1, $2, $3, $4, now() + $5::interval)
			ON CONFLICT (email) DO UPDATE SET token_hash = EXCLUDED.token_hash, role = EXCLUDED.role,
			  invited_by = EXCLUDED.invited_by, expires_at = EXCLUDED.expires_at, created_at = now()`,
			hashInvite(tok), email, role, invitedBy, InviteTTL.String())
		return err
	})
	return tok, err
}

func (s *Store) RevokeInvite(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM invites WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// InviteEmail mengembalikan email undangan yang masih berlaku (ErrNotFound bila salah/kedaluwarsa).
func (s *Store) InviteEmail(ctx context.Context, tok string) (string, error) {
	var email string
	err := s.Pool.QueryRow(ctx, `SELECT email FROM invites WHERE token_hash = $1 AND expires_at > now()`, hashInvite(tok)).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return email, err
}

// AcceptInvite membuat akun dari undangan dan menghapus undangannya (sekali pakai).
func (s *Store) AcceptInvite(ctx context.Context, tok, hash string) (*User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var email, role string
		err := tx.QueryRow(ctx, `DELETE FROM invites WHERE token_hash = $1 AND expires_at > now() RETURNING email, role`, hashInvite(tok)).Scan(&email, &role)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		u = User{Username: email, Role: role}
		if err := tx.QueryRow(ctx, `INSERT INTO users (username, password_hash, role, last_login_at) VALUES ($1, $2, $3, now()) RETURNING id`,
			email, hash, role).Scan(&u.ID); err != nil {
			return err
		}
		return notifyAdmin(ctx, tx, "user_joined", "info", "Pengguna baru bergabung", email+" menerima undangan dan membuat akun.", "#/users", "")
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// SetUserEmail mengganti email (username) akun, mis. akun lama yang belum berformat email.
func (s *Store) SetUserEmail(ctx context.Context, old, email string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE users SET username = $2 WHERE lower(username) = lower($1)`, old, email)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrConflict, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GitHubUser mencari akun yang terkait ke akun GitHub ini, atau membuatnya bila create.
// ErrNotFound: belum terdaftar dan create=false. ErrDisabled: dinonaktifkan admin. ErrAdminLogin: harus memakai password.
func (s *Store) GitHubUser(ctx context.Context, ghID int64, login, avatar string, create bool) (*User, error) {
	var u User
	var disabled, needsPassword bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE users SET github_login = $2, github_avatar = $3, last_login_at = CASE WHEN disabled OR (role = 'admin' AND password_hash IS NOT NULL) THEN last_login_at ELSE now() END
			WHERE github_id = $1 RETURNING `+userCols+`, disabled, role = 'admin' AND password_hash IS NOT NULL`, ghID, login, avatar).
			Scan(&u.ID, &u.Username, &u.Role, &u.GitHubLogin, &u.Avatar, &disabled, &needsPassword)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !create {
			return ErrNotFound
		}
		// Alamat noreply GitHub: unik per akun, dan email asli tidak perlu diminta.
		email := fmt.Sprintf("%d+%s@users.noreply.github.com", ghID, strings.ToLower(login))
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (username, role, github_id, github_login, github_avatar, last_login_at)
			VALUES ($1, 'user', $2, $3, $4, now()) RETURNING `+userCols, email, ghID, login, avatar).
			Scan(&u.ID, &u.Username, &u.Role, &u.GitHubLogin, &u.Avatar); err != nil {
			return err
		}
		return notifyAdmin(ctx, tx, "user_joined", "info", "Pengguna baru bergabung", login+" mendaftar lewat GitHub.", "#/users", "")
	})
	if err != nil {
		return nil, err
	}
	if disabled {
		return nil, ErrDisabled
	}
	if needsPassword {
		return nil, ErrAdminLogin
	}
	return &u, nil
}

const keyOpenSignup = "signup.open"

// OpenSignup: siapa pun boleh mendaftar lewat GitHub. Bawaannya mati (harus lewat undangan).
func (s *Store) OpenSignup(ctx context.Context) (bool, error) {
	v, err := s.Setting(ctx, keyOpenSignup)
	return string(v) == "1", err
}

func (s *Store) SetOpenSignup(ctx context.Context, open bool) error {
	v := "0"
	if open {
		v = "1"
	}
	return s.PutSettings(ctx, map[string][]byte{keyOpenSignup: []byte(v)})
}

// HasGitHubOnlyUser: ada akun aktif tanpa password, yang hanya bisa masuk lewat GitHub.
func (s *Store) HasGitHubOnlyUser(ctx context.Context) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users
		WHERE NOT disabled AND github_id IS NOT NULL AND password_hash IS NULL)`).Scan(&ok)
	return ok, err
}

// LinkGitHub mengaitkan akun GitHub ke user yang sedang login.
func (s *Store) LinkGitHub(ctx context.Context, userID, ghID int64, login, avatar string) error {
	var other int64
	err := s.Pool.QueryRow(ctx, `SELECT id FROM users WHERE github_id = $1 AND id <> $2`, ghID, userID).Scan(&other)
	if err == nil {
		return fmt.Errorf("%w: akun GitHub ini sudah dikaitkan ke pengguna lain", ErrConflict)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE users SET github_id = $2, github_login = $3, github_avatar = $4 WHERE id = $1`, userID, ghID, login, avatar)
	return err
}
