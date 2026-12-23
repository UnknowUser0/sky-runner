package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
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

// NotifPage: Unread menghitung semua halaman. SeenAt adalah batas baca sebelum halaman ini dibuka.
type NotifPage struct {
	Page[Notification]
	Unread int       `json:"unread"`
	SeenAt time.Time `json:"seen_at"`
}

// Notifications mengembalikan satu halaman notifikasi, terbaru dulu (admin: audience admin; user: instalasi miliknya).
func (s *Store) Notifications(ctx context.Context, userID int64, role string, page int) (*NotifPage, error) {
	where := `n.audience = 'tenant' AND n.installation_id IN (SELECT installation_id FROM user_installations WHERE user_id = $1)`
	if role == "admin" {
		where = `n.audience = 'admin'`
	}
	where = `(` + where + ` OR n.user_id = $1)`
	p := &NotifPage{}
	var total int
	if err := s.Pool.QueryRow(ctx, `
		SELECT u.notif_seen_at, (SELECT count(*) FROM notifications n WHERE `+where+`),
		  (SELECT count(*) FROM notifications n WHERE `+where+` AND n.created_at > u.notif_seen_at)
		FROM users u WHERE u.id = $1`, userID).Scan(&p.SeenAt, &total, &p.Unread); err != nil {
		return nil, err
	}
	p.Page = newPage[Notification](page, total, total)
	rows, err := s.Pool.Query(ctx, `
		SELECT n.id, n.kind, n.severity, n.title, n.body, n.link, n.created_at, n.created_at > $2
		FROM notifications n WHERE `+where+`
		ORDER BY n.created_at DESC, n.id DESC LIMIT $3 OFFSET $4`, userID, p.SeenAt, perPage, p.offset())
	if err != nil {
		return nil, err
	}
	p.Items, err = pgx.AppendRows(p.Items, rows, pgx.RowToStructByPos[Notification])
	return p, err
}

// MarkNotificationsRead menandai semua notifikasi sampai sekarang sebagai sudah dibaca.
func (s *Store) MarkNotificationsRead(ctx context.Context, userID int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET notif_seen_at = now() WHERE id = $1`, userID)
	return err
}
