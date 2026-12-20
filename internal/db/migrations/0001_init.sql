-- Skema awal sky-runner. Lihat docs/architecture.md §3 dan §5.
-- Transisi state dijaga di kode Go; CHECK di sini hanya menjaga nilai valid.

-- Satu instalasi GitHub App = satu tenant.
CREATE TABLE tenants (
    installation_id          BIGINT PRIMARY KEY,
    account_login            TEXT        NOT NULL,
    account_type             TEXT        NOT NULL CHECK (account_type IN ('User', 'Organization')),
    runner_group_id          BIGINT      NOT NULL DEFAULT 1,
    max_parallel             INT         NOT NULL DEFAULT 4    CHECK (max_parallel > 0),
    max_jobs_per_day         INT         NOT NULL DEFAULT 200  CHECK (max_jobs_per_day > 0),
    max_minutes_per_day      INT         NOT NULL DEFAULT 600  CHECK (max_minutes_per_day > 0),
    max_job_timeout_minutes  INT         NOT NULL DEFAULT 360  CHECK (max_job_timeout_minutes BETWEEN 1 AND 4320),
    allow_fork_jobs          BOOLEAN     NOT NULL DEFAULT false, -- security-model §7
    suspended                BOOLEAN     NOT NULL DEFAULT false,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Idempotency webhook (X-GitHub-Delivery). Dibersihkan reconciler setelah 7 hari.
CREATE TABLE webhook_deliveries (
    guid        UUID        PRIMARY KEY,
    event       TEXT        NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX webhook_deliveries_received_at ON webhook_deliveries (received_at);

-- Host agent. Token disimpan sebagai hash SHA-256, token asli hanya dipegang agent.
CREATE TABLE hosts (
    id                TEXT        PRIMARY KEY,
    name              TEXT        NOT NULL UNIQUE,
    token_hash        BYTEA       NOT NULL UNIQUE,
    vcpu_total        INT         NOT NULL CHECK (vcpu_total > 0),
    memory_mib_total  INT         NOT NULL CHECK (memory_mib_total > 0),
    disk_gib_total    INT         NOT NULL CHECK (disk_gib_total > 0),
    agent_version     TEXT        NOT NULL DEFAULT '',
    status            TEXT        NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active', 'unhealthy', 'draining', 'revoked')),
    last_heartbeat_at TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Token join sekali pakai untuk mendaftarkan host baru.
CREATE TABLE host_join_tokens (
    token_hash   BYTEA       PRIMARY KEY,
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ,
    used_by_host TEXT        REFERENCES hosts (id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Satu baris per workflow_job dengan label sky-runner*.
CREATE TABLE jobs (
    id              BIGINT      PRIMARY KEY, -- workflow_job.id dari GitHub
    installation_id BIGINT      NOT NULL REFERENCES tenants (installation_id),
    repo_full_name  TEXT        NOT NULL,
    run_id          BIGINT      NOT NULL,
    run_attempt     INT         NOT NULL DEFAULT 1,
    workflow_name   TEXT        NOT NULL DEFAULT '',
    job_name        TEXT        NOT NULL DEFAULT '',
    label           TEXT        NOT NULL,
    status          TEXT        NOT NULL
                    CHECK (status IN ('queued', 'rejected', 'running', 'completed', 'orphaned')),
    conclusion      TEXT,
    reject_reason   TEXT,
    runner_name     TEXT,
    queued_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at      TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status = 'rejected') = (reject_reason IS NOT NULL))
);
CREATE INDEX jobs_tenant_queued_at ON jobs (installation_id, queued_at);

-- Antrean permintaan kapasitas. Di-claim agent dengan FOR UPDATE SKIP LOCKED (ADR-0002).
CREATE TABLE vm_requests (
    id               BIGSERIAL   PRIMARY KEY,
    installation_id  BIGINT      NOT NULL REFERENCES tenants (installation_id),
    job_id           BIGINT      NOT NULL UNIQUE REFERENCES jobs (id),
    label            TEXT        NOT NULL,
    vcpu             INT         NOT NULL CHECK (vcpu > 0),
    memory_mib       INT         NOT NULL CHECK (memory_mib > 0),
    disk_gib         INT         NOT NULL CHECK (disk_gib > 0),
    timeout_minutes  INT         NOT NULL CHECK (timeout_minutes > 0),
    status           TEXT        NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'claimed', 'fulfilled', 'expired', 'cancelled')),
    claimed_by_host  TEXT        REFERENCES hosts (id),
    lease_expires_at TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status = 'claimed') = (claimed_by_host IS NOT NULL AND lease_expires_at IS NOT NULL)
           OR status = 'fulfilled')
);
-- Partial index: query claim hanya menyentuh baris pending.
CREATE INDEX vm_requests_pending ON vm_requests (created_at) WHERE status = 'pending';

-- Satu microVM. id juga dipakai sebagai nama runner di GitHub (prefix "sr-").
CREATE TABLE vms (
    id               TEXT        PRIMARY KEY CHECK (id LIKE 'sr-%'),
    request_id       BIGINT      NOT NULL UNIQUE REFERENCES vm_requests (id),
    host_id          TEXT        NOT NULL REFERENCES hosts (id),
    installation_id  BIGINT      NOT NULL REFERENCES tenants (installation_id),
    label            TEXT        NOT NULL,
    vcpu             INT         NOT NULL,
    memory_mib       INT         NOT NULL,
    disk_gib         INT         NOT NULL,
    status           TEXT        NOT NULL DEFAULT 'provisioning'
                     CHECK (status IN ('provisioning', 'booting', 'ready', 'running',
                                       'stopping', 'destroyed', 'failed')),
    github_runner_id BIGINT,
    job_id           BIGINT      REFERENCES jobs (id), -- job yang benar-benar diambil runner
    failure_reason   TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    booted_at        TIMESTAMPTZ,
    started_at       TIMESTAMPTZ,
    stopped_at       TIMESTAMPTZ,
    destroyed_at     TIMESTAMPTZ,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX vms_host_active   ON vms (host_id)         WHERE status <> 'destroyed';
CREATE INDEX vms_tenant_active ON vms (installation_id) WHERE status NOT IN ('destroyed', 'failed');
CREATE INDEX vms_tenant_started ON vms (installation_id, started_at);
