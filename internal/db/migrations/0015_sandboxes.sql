-- Sandbox: microVM milik pengguna konsol, tanpa job GitHub.
CREATE TABLE sandboxes (
    id             TEXT        PRIMARY KEY CHECK (id LIKE 'sb-%'),
    -- NULL setelah akunnya dihapus; barisnya tetap memakai kapasitas sampai VM-nya hilang.
    user_id        BIGINT      REFERENCES users (id) ON DELETE SET NULL,
    host_id        TEXT        NOT NULL REFERENCES hosts (id) ON DELETE CASCADE,
    name           TEXT        NOT NULL,
    image          TEXT        NOT NULL,
    vcpu           INT         NOT NULL CHECK (vcpu > 0),
    memory_mib     INT         NOT NULL CHECK (memory_mib > 0),
    disk_gib       INT         NOT NULL CHECK (disk_gib > 0),
    status         TEXT        NOT NULL DEFAULT 'provisioning'
                   CHECK (status IN ('provisioning', 'booting', 'running', 'stopping', 'destroyed', 'failed')),
    ports          JSONB       NOT NULL DEFAULT '[]',
    failure_reason TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at     TIMESTAMPTZ NOT NULL,
    warned_at      TIMESTAMPTZ, -- peringatan "segera habis" sudah dikirim
    claimed_at     TIMESTAMPTZ,
    booted_at      TIMESTAMPTZ,
    stopped_at     TIMESTAMPTZ,
    destroyed_at   TIMESTAMPTZ,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sandboxes_host ON sandboxes (host_id) WHERE status <> 'destroyed';
CREATE INDEX sandboxes_user ON sandboxes (user_id) WHERE status <> 'destroyed';
CREATE INDEX sandboxes_updated ON sandboxes (updated_at);
CREATE UNIQUE INDEX sandboxes_name ON sandboxes (user_id, name) WHERE status IN ('provisioning', 'booting', 'running');

-- Semua yang memakai kapasitas host. Hitungan sisa ruang selalu lewat sini, bukan lewat vms saja.
CREATE VIEW machines AS
    SELECT id, host_id, status, vcpu, memory_mib, disk_gib, created_at, stopped_at, destroyed_at, updated_at FROM vms
    UNION ALL
    SELECT id, host_id, status, vcpu, memory_mib, disk_gib, created_at, stopped_at, destroyed_at, updated_at FROM sandboxes;

-- Notifikasi untuk satu pengguna (sandbox-nya sendiri).
ALTER TABLE notifications ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE notifications DROP CONSTRAINT notifications_audience_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_audience_check CHECK (audience IN ('admin', 'tenant', 'user'));
ALTER TABLE notifications ADD CONSTRAINT notifications_user_check CHECK ((audience = 'user') = (user_id IS NOT NULL));
CREATE INDEX notifications_user ON notifications (user_id, created_at DESC) WHERE user_id IS NOT NULL;

-- Perangkat yang masuk lewat sky-sandbox-cli.
CREATE TABLE cli_tokens (
    id           BIGSERIAL   PRIMARY KEY,
    token_hash   BYTEA       NOT NULL UNIQUE,
    user_id      BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    device       TEXT        NOT NULL,
    ssh_key      TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX cli_tokens_user ON cli_tokens (user_id);
