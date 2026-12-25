-- Super admin: admin pertama. Tidak bisa dinonaktifkan, dihapus, atau diturunkan lewat konsol
-- oleh admin lain; dipindahkan hanya dari server (sky-runner users set-super).
ALTER TABLE users
    ADD COLUMN super_admin BOOLEAN NOT NULL DEFAULT false,
    ADD CONSTRAINT users_super_admin_role CHECK (NOT super_admin OR role = 'admin');
-- Paling banyak satu super admin.
CREATE UNIQUE INDEX users_one_super_admin ON users ((true)) WHERE super_admin;
-- Instalasi lama: admin aktif tertua (yang membuat konsol). Bila semua admin nonaktif, admin tertua.
UPDATE users SET super_admin = true
WHERE id = (SELECT id FROM users WHERE role = 'admin' ORDER BY disabled, id LIMIT 1);
