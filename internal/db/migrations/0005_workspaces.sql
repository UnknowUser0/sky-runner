-- Dua workspace (admin dan user), login GitHub, limit yang bisa dinonaktifkan,
-- dan pilihan repo per tenant.

-- Akun: admin lokal (password) atau user GitHub (tanpa password).
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_username_check;
ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;
ALTER TABLE users
    ADD COLUMN role           TEXT        NOT NULL DEFAULT 'admin' CHECK (role IN ('admin', 'user')),
    ADD COLUMN github_id      BIGINT      UNIQUE,
    ADD COLUMN github_login   TEXT,
    ADD COLUMN github_avatar  TEXT,
    ADD COLUMN disabled       BOOLEAN     NOT NULL DEFAULT false,
    ADD COLUMN last_login_at  TIMESTAMPTZ;

-- Limit per tenant disimpan sebagai override JSON; kunci yang tidak ada = ikuti global.
-- Bentuk: {"max_parallel": {"enabled": true, "value": 8}, "max_jobs_per_day": {"enabled": false}}
ALTER TABLE tenants ADD COLUMN limits JSONB NOT NULL DEFAULT '{}';
UPDATE tenants SET limits = jsonb_strip_nulls(jsonb_build_object(
    'max_parallel',            CASE WHEN max_parallel <> 4 THEN jsonb_build_object('enabled', true, 'value', max_parallel) END,
    'max_jobs_per_day',        CASE WHEN max_jobs_per_day <> 200 THEN jsonb_build_object('enabled', true, 'value', max_jobs_per_day) END,
    'max_minutes_per_day',     CASE WHEN max_minutes_per_day <> 600 THEN jsonb_build_object('enabled', true, 'value', max_minutes_per_day) END,
    'max_job_timeout_minutes', CASE WHEN max_job_timeout_minutes <> 360 THEN jsonb_build_object('enabled', true, 'value', max_job_timeout_minutes) END));
ALTER TABLE tenants
    DROP COLUMN max_parallel,
    DROP COLUMN max_jobs_per_day,
    DROP COLUMN max_minutes_per_day,
    DROP COLUMN max_job_timeout_minutes;

-- Repo mana yang boleh memakai runner: semua repo instalasi, atau hanya yang dipilih.
ALTER TABLE tenants ADD COLUMN repo_mode TEXT NOT NULL DEFAULT 'all' CHECK (repo_mode IN ('all', 'selected'));
CREATE TABLE tenant_repos (
    installation_id BIGINT NOT NULL REFERENCES tenants (installation_id) ON DELETE CASCADE,
    repo_full_name  TEXT   NOT NULL,
    PRIMARY KEY (installation_id, repo_full_name)
);

-- Instalasi yang boleh dikelola seorang user (diperbarui tiap login GitHub).
CREATE TABLE user_installations (
    user_id         BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    installation_id BIGINT NOT NULL REFERENCES tenants (installation_id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, installation_id)
);
CREATE INDEX user_installations_inst ON user_installations (installation_id);
