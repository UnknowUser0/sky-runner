-- Cadangan disk sandbox di penyimpanan S3, supaya host lain bisa melanjutkannya saat host-nya mati.
ALTER TABLE sandboxes
  ADD COLUMN backup_at TIMESTAMPTZ,  -- cadangan lengkap terakhir; basi bila lebih lama dari claimed_at
  ADD COLUMN backup_size BIGINT,     -- ukuran disk, byte
  ADD COLUMN backup_image TEXT,      -- versi base image; isi disk hanya cocok dengan versi itu
  ADD COLUMN backup_chunks TEXT[],   -- sha256 tiap potongan, berurutan; '' = kosong
  ADD COLUMN backup_error TEXT,      -- sebab cadangan terakhir gagal
  ADD COLUMN backup_used BOOLEAN NOT NULL DEFAULT false, -- mungkin masih ada objeknya di bucket
  -- Terisi: sandbox dipulihkan dari cadangan. Selama belum menyala di host_id, disk aslinya di sini
  -- tidak dihapus, dan dipakai lagi bila host ini kembali lebih dulu.
  ADD COLUMN home_host_id TEXT,
  ADD COLUMN home_disk TEXT;
CREATE INDEX sandboxes_backup_used ON sandboxes (id) WHERE backup_used;
