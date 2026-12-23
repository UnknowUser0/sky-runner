-- Host dengan lebih dari satu disk. Tiap VM berada utuh di satu disk; '' = disk utama (SKY_STATE_DIR),
-- selain itu titik mount-nya.
ALTER TABLE hosts
  ADD COLUMN disks text[] NOT NULL DEFAULT '{""}', -- yang boleh dipakai VM, dipilih admin
  ADD COLUMN disk_state jsonb, -- laporan agent (hoststats.Disk); NULL = agent lama yang hanya mengenal disk utama
  DROP CONSTRAINT hosts_disk_gib_total_check,
  ADD CONSTRAINT hosts_disk_gib_total_check CHECK (disk_gib_total >= 0); -- disk terpilih bisa terlepas semua
ALTER TABLE vms ADD COLUMN disk text NOT NULL DEFAULT '';
ALTER TABLE sandboxes ADD COLUMN disk text NOT NULL DEFAULT '';
CREATE OR REPLACE VIEW machines AS
    SELECT id, host_id, status, vcpu, memory_mib, disk_gib, created_at, stopped_at, destroyed_at, updated_at, disk FROM vms
    UNION ALL
    SELECT id, host_id, status, vcpu, memory_mib, disk_gib, created_at, stopped_at, destroyed_at, updated_at, disk FROM sandboxes;
