package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Notification adalah satu pemberitahuan di lonceng konsol.
type Notification struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	Severity  string    `json:"severity"` // info | warn | error
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	CreatedAt time.Time `json:"created_at"`
	Unread    bool      `json:"unread"`
}

// notifyAdmin membuat notifikasi untuk semua admin. key kosong = tanpa dedupe.
func notifyAdmin(ctx context.Context, db execer, kind, severity, title, body, link, key string) error {
	_, err := db.Exec(ctx, `INSERT INTO notifications (audience, kind, severity, title, body, link, dedupe_key)
		VALUES ('admin', $1, $2, $3, $4, $5, NULLIF($6, '')) ON CONFLICT (dedupe_key) DO NOTHING`,
		kind, severity, title, body, link, key)
	return err
}

// notifyTenant membuat notifikasi untuk pemilik instalasi.
func notifyTenant(ctx context.Context, db execer, installation int64, kind, severity, title, body, link, key string) error {
	_, err := db.Exec(ctx, `INSERT INTO notifications (audience, installation_id, kind, severity, title, body, link, dedupe_key)
		VALUES ('tenant', $1, $2, $3, $4, $5, $6, NULLIF($7, '')) ON CONFLICT (dedupe_key) DO NOTHING`,
		installation, kind, severity, title, body, link, key)
	return err
}

// NotifyAdmins dipakai di luar store (mis. pemberitahuan versi baru).
func (s *Store) NotifyAdmins(ctx context.Context, kind, severity, title, body, link, key string) error {
	return notifyAdmin(ctx, s.Pool, kind, severity, title, body, link, key)
}

// Notifications mengembalikan 50 notifikasi terbaru untuk user (admin: audience admin;
// user: instalasi miliknya) beserta jumlah yang belum dibaca.
func (s *Store) Notifications(ctx context.Context, userID int64, role string) ([]Notification, int, error) {
	where := `n.audience = 'tenant' AND n.installation_id IN (SELECT installation_id FROM user_installations WHERE user_id = $1)`
	if role == "admin" {
		where = `n.audience = 'admin' AND $1 > 0`
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT n.id, n.kind, n.severity, n.title, n.body, n.link, n.created_at, n.created_at > u.notif_seen_at
		FROM notifications n, users u WHERE u.id = $1 AND `+where+`
		ORDER BY n.created_at DESC, n.id DESC LIMIT 50`, userID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, unread := []Notification{}, 0
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Kind, &n.Severity, &n.Title, &n.Body, &n.Link, &n.CreatedAt, &n.Unread); err != nil {
			return nil, 0, err
		}
		if n.Unread {
			unread++
		}
		out = append(out, n)
	}
	return out, unread, rows.Err()
}

// MarkNotificationsRead menandai semua notifikasi sampai sekarang sebagai sudah dibaca.
func (s *Store) MarkNotificationsRead(ctx context.Context, userID int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET notif_seen_at = now() WHERE id = $1`, userID)
	return err
}
