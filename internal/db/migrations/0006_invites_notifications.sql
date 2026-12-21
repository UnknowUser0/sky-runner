-- Undangan pengguna lewat email, dan notifikasi untuk admin dan pengguna.

-- users.username kini berisi alamat email (huruf kecil). Akun lama yang belum
-- berformat email tetap bisa masuk sampai email-nya diganti (sky-runner users set-email).

CREATE TABLE invites (
    id         BIGSERIAL   PRIMARY KEY,
    token_hash BYTEA       NOT NULL UNIQUE,
    email      TEXT        NOT NULL UNIQUE,
    role       TEXT        NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    invited_by BIGINT      REFERENCES users (id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- audience 'admin': semua admin. 'tenant': pemilik instalasi (user_installations).
-- dedupe_key mencegah notifikasi yang sama dibuat dua kali.
CREATE TABLE notifications (
    id              BIGSERIAL   PRIMARY KEY,
    audience        TEXT        NOT NULL CHECK (audience IN ('admin', 'tenant')),
    installation_id BIGINT      REFERENCES tenants (installation_id) ON DELETE CASCADE,
    kind            TEXT        NOT NULL,
    severity        TEXT        NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warn', 'error')),
    title           TEXT        NOT NULL,
    body            TEXT        NOT NULL DEFAULT '',
    link            TEXT        NOT NULL DEFAULT '',
    dedupe_key      TEXT        UNIQUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((audience = 'tenant') = (installation_id IS NOT NULL))
);
CREATE INDEX notifications_created ON notifications (created_at DESC);
CREATE INDEX notifications_tenant  ON notifications (installation_id, created_at DESC);

-- Notifikasi lebih baru dari ini dianggap belum dibaca.
ALTER TABLE users ADD COLUMN notif_seen_at TIMESTAMPTZ NOT NULL DEFAULT now();
