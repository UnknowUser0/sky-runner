-- Sandbox tanpa batas waktu, hanya untuk admin: expires_at NULL.
ALTER TABLE sandboxes ALTER COLUMN expires_at DROP NOT NULL;
