-- Label runs-on dan ukuran VM-nya kini disimpan di database dan diatur dari konsol.
-- Tabel diisi saat controller pertama jalan dari config/labels.yaml (hanya bila kosong).
CREATE TABLE labels (
    name       TEXT        PRIMARY KEY CHECK (name ~ '^sky-runner[a-z0-9-]*$'),
    vcpu       INT         NOT NULL CHECK (vcpu BETWEEN 1 AND 64),
    memory_mib INT         NOT NULL CHECK (memory_mib >= 512),
    disk_gib   INT         NOT NULL CHECK (disk_gib >= 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
