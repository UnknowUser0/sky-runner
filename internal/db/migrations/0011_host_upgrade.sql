-- Upgrade agent dari konsol: selama upgrade_requested_at terisi, host tidak menerima job baru
-- dan heartbeat meminta agent meng-upgrade dirinya setelah VM-nya selesai.
ALTER TABLE hosts
  ADD COLUMN upgrade_requested_at timestamptz,
  ADD COLUMN upgrade_error text NOT NULL DEFAULT '';
