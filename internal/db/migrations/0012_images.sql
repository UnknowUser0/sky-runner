-- Image VM per label, dan image yang boleh dijalankan tiap host (dipilih admin di konsol).
-- Yang sudah ada sebelum ini semuanya memakai linux-x64; host baru mulai tanpa image.
ALTER TABLE labels ADD COLUMN image text NOT NULL DEFAULT 'linux-x64';
ALTER TABLE vm_requests ADD COLUMN image text NOT NULL DEFAULT 'linux-x64';
ALTER TABLE hosts
  ADD COLUMN images text[] NOT NULL DEFAULT '{}',
  ADD COLUMN image_state jsonb; -- laporan agent; NULL = agent lama yang hanya mengenal linux-x64
UPDATE hosts SET images = '{linux-x64}';
