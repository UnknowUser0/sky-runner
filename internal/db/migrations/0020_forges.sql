-- Platform selain GitHub (ADR-0007). Satu koneksi (server + pemilik) = satu tenant.
ALTER TABLE tenants ADD COLUMN provider TEXT NOT NULL DEFAULT 'github'
    CHECK (provider IN ('github', 'gitea', 'gitlab'));

-- Nomor internal tenant dan job selain GitHub: mulai 2^52, tidak bertabrakan dengan nomor GitHub
-- dan masih tepat sebagai angka JavaScript.
CREATE SEQUENCE forge_ids START 4503599627370496;

CREATE TABLE forges (
    installation_id BIGINT      PRIMARY KEY REFERENCES tenants (installation_id) ON DELETE CASCADE,
    base_url        TEXT        NOT NULL,
    owner           TEXT        NOT NULL,
    token           BYTEA,      -- terenkripsi; NULL = koneksi diputus, riwayat dan limit tenant tetap ada
    webhook_secret  BYTEA,      -- terenkripsi
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (base_url, owner)
);

-- Nomor dan alamat job di platform asalnya; NULL untuk GitHub.
ALTER TABLE jobs ADD COLUMN external_id BIGINT, ADD COLUMN html_url TEXT NOT NULL DEFAULT '';
CREATE INDEX jobs_external ON jobs (installation_id, external_id) WHERE external_id IS NOT NULL;
