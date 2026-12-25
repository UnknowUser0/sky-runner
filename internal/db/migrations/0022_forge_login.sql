-- Masuk dengan GitLab dan Gitea (ADR-0008). external_id = nomor akun di sana; NULL = koneksi
-- access token yang dibuat admin (ADR-0007).
ALTER TABLE forges
    ADD COLUMN external_id      BIGINT,
    ADD COLUMN refresh_token    BYTEA,       -- terenkripsi
    ADD COLUMN token_expires_at TIMESTAMPTZ, -- NULL = tidak kedaluwarsa
    DROP CONSTRAINT forges_base_url_owner_key;
CREATE UNIQUE INDEX forges_owner ON forges (base_url, owner) WHERE external_id IS NULL;
CREATE UNIQUE INDEX forges_account ON forges (base_url, external_id) WHERE external_id IS NOT NULL;

-- Repo yang diaktifkan pengguna di GitLab atau Gitea. Satu repo hanya dilayani satu akun.
ALTER TABLE tenant_repos
    ADD COLUMN base_url    TEXT,
    ADD COLUMN external_id BIGINT, -- nomor repo di sana, tetap sama saat repo berganti nama
    ADD COLUMN hook_id     BIGINT; -- NULL = webhook belum terpasang
CREATE UNIQUE INDEX tenant_repos_external ON tenant_repos (base_url, external_id) WHERE external_id IS NOT NULL;
