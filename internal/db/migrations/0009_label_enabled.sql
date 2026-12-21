-- Label bisa dinonaktifkan tanpa dihapus: workflow dengan label itu tidak dilayani.
ALTER TABLE labels ADD COLUMN enabled BOOLEAN NOT NULL DEFAULT true;
