package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CLITokenTTL: sky-sandbox-cli harus masuk lagi setelah ini.
const CLITokenTTL = 30 * 24 * time.Hour

// CLIDevice: perangkat yang masuk lewat sky-sandbox-cli.
type CLIDevice struct {
	ID         int64      `json:"id"`
	Device     string     `json:"device"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
}

// CreateCLIToken menyimpan hash token; token aslinya hanya ada di jawaban ini.
func (s *Store) CreateCLIToken(ctx context.Context, userID int64, device, sshKey string) (string, error) {
	tok := newID("sbc_") + newID("")
	_, err := s.Pool.Exec(ctx, `
		WITH gc AS (DELETE FROM cli_tokens WHERE expires_at < now())
		INSERT INTO cli_tokens (token_hash, user_id, device, ssh_key, expires_at)
		VALUES ($1, $2, $3, $4, now() + $5::interval)`, hashSession(tok), userID, device, sshKey, interval(CLITokenTTL))
	return tok, err
}

// CLITokenUser: pemilik token dan kunci SSH perangkatnya; ErrNotFound bila dicabut, kedaluwarsa, atau akun nonaktif.
func (s *Store) CLITokenUser(ctx context.Context, tok string) (*User, string, error) {
	var u User
	var key string
	err := s.Pool.QueryRow(ctx, `
		WITH used AS (UPDATE cli_tokens SET last_used_at = now()
		  WHERE token_hash = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute'))
		SELECT u.id, u.username, u.role, t.ssh_key FROM cli_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1 AND t.expires_at > now() AND NOT u.disabled`, hashSession(tok)).
		Scan(&u.ID, &u.Username, &u.Role, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return &u, key, err
}

func (s *Store) CLIDevices(ctx context.Context, userID int64) ([]CLIDevice, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, device, created_at, last_used_at, expires_at FROM cli_tokens
		WHERE user_id = $1 AND expires_at > now() ORDER BY created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CLIDevice])
}

func (s *Store) DeleteCLIToken(ctx context.Context, userID, id int64) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM cli_tokens WHERE id = $1 AND user_id = $2`, id, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
