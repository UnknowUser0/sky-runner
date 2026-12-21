-- Akun admin konsol web dan pengaturan yang dibuat lewat UI (koneksi GitHub App).

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT        NOT NULL UNIQUE CHECK (username ~ '^[a-zA-Z0-9._-]{3,32}$'),
    password_hash TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Sesi di server: logout benar-benar mencabut sesi. Yang disimpan hanya hash token.
CREATE TABLE sessions (
    token_hash BYTEA       PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX sessions_expires ON sessions (expires_at);

-- Pengaturan kunci-nilai. Nilai rahasia (private key, webhook secret) disimpan
-- terenkripsi (AES-GCM, kunci dari file master_key), bukan teks biasa.
CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      BYTEA       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
