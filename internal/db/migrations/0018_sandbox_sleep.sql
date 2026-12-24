-- Sandbox tidur: VM dimatikan, disknya tetap di host. Lama pilihan pengguna kini berarti lama tanpa
-- terminal atau SSH sebelum tidur, bukan umur sandbox.
ALTER TABLE sandboxes
  ADD COLUMN idle_minutes INT CHECK (idle_minutes > 0), -- NULL = tidak pernah tidur, hanya untuk admin
  ADD COLUMN active_at TIMESTAMPTZ NOT NULL DEFAULT now(), -- terakhir ada terminal atau SSH yang tersambung
  ADD COLUMN slept_at TIMESTAMPTZ,
  ADD COLUMN wake_requested_at TIMESTAMPTZ, -- pemiliknya sedang menunggu; diperbarui selama halamannya terbuka
  DROP CONSTRAINT sandboxes_status_check,
  ADD CONSTRAINT sandboxes_status_check CHECK (status IN
    ('provisioning', 'booting', 'running', 'suspending', 'sleeping', 'stopping', 'destroyed', 'failed'));
-- Yang sudah ada tidur pada saat waktunya semula habis.
UPDATE sandboxes SET idle_minutes = greatest(1, ceil(extract(epoch FROM expires_at - created_at) / 60)), active_at = created_at
  WHERE expires_at IS NOT NULL;
ALTER TABLE sandboxes DROP COLUMN expires_at, DROP COLUMN warned_at;

DROP INDEX sandboxes_name;
CREATE UNIQUE INDEX sandboxes_name ON sandboxes (user_id, name)
  WHERE status IN ('provisioning', 'booting', 'running', 'suspending', 'sleeping');

-- Yang tidur melepas vCPU dan RAM, tetapi disknya tetap terpakai.
CREATE OR REPLACE VIEW machines AS
    SELECT id, host_id, status, vcpu, memory_mib, disk_gib, created_at, stopped_at, destroyed_at, updated_at, disk FROM vms
    UNION ALL
    SELECT id, host_id, status, CASE WHEN status = 'sleeping' THEN 0 ELSE vcpu END, CASE WHEN status = 'sleeping' THEN 0 ELSE memory_mib END,
      disk_gib, created_at, stopped_at, destroyed_at, updated_at, disk FROM sandboxes;
