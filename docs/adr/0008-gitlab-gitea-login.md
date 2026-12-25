# ADR-0008: Masuk dengan GitLab dan Gitea

- Status: diterima
- Tanggal: 2026-12-25

## Konteks

Pengguna GitHub masuk, memilih repo, lalu job-nya jalan. Di Gitea dan GitLab (ADR-0007) hanya admin yang bisa menyambungkan, dengan access token, dan webhook dipasang manual. Pengguna biasa tidak bisa memakainya sendiri.

## Keputusan

1. **Admin mendaftarkan satu aplikasi OAuth per platform.** Satu server GitLab dan satu server Gitea untuk login. Client secret disimpan terenkripsi, dan pasangan kuncinya diuji ke server itu sebelum disimpan. Koneksi access token (ADR-0007) tetap ada untuk server lain.
2. **Satu akun platform = satu tenant.** Barisnya di `forges` dengan `external_id` berisi nomor akun di sana. Limit berlaku per akun. Pemiliknya dicatat di `user_installations`, sama seperti GitHub.
3. **Satu akun sky-runner bisa dikaitkan ke GitHub, GitLab, dan Gitea sekaligus**, paling banyak satu akun per platform, dan bisa masuk lewat yang mana saja. Akun tidak pernah digabung lewat kesamaan email: alamat di server lain tidak bisa dipercaya. Mengaitkan hanya bisa saat sudah masuk. Kaitan terakhir tidak bisa diputus bila akun itu tidak punya password.
4. **Admin tetap masuk dengan password**, seperti aturan untuk GitHub.
5. **Repo diaktifkan satu per satu oleh pengguna.** GitLab dan Gitea tidak punya layar pemilihan repo saat menyetujui aplikasi. Mengaktifkan repo memasang webhook-nya, mematikan menghapusnya. Satu repo hanya dilayani satu akun, supaya job tidak dijalankan dua kali.
6. **Webhook secret berbeda per repo** (HMAC dari secret akun dan nomor repo). Admin sebuah repo yang bisa membaca secret-nya tidak bisa memalsukan job repo lain. Nomor repo dan namanya dicocokkan sebelum job diterima.
7. **Token diperbarui controller.** Refresh token GitLab hanya berlaku sekali, jadi pembaruan mengunci baris koneksi. Reconciler memperbarui token akun yang punya repo aktif sebelum kedaluwarsa. Bila ditolak, pemiliknya mendapat notifikasi untuk masuk lagi.

## Alternatif yang ditolak

- **Pengguna menempel access token sendiri.** Lebih sulit, dan token itu biasanya berumur panjang.
- **Mengaktifkan semua repo saat login.** Memasang webhook di repo milik kantor tanpa ditanya.
- **Satu tenant per grup.** Token yang dipakai milik satu orang; saat ia keluar, repo orang lain ikut berhenti.

## Konsekuensi

- (+) Pengguna GitLab dan Gitea bisa mulai tanpa bantuan admin.
- (−) GitLab hanya punya scope `api` untuk memasang webhook, dan scope itu luas. Token disimpan terenkripsi dan tidak pernah masuk ke VM.
- (−) Gitea sebelum 1.23 mengabaikan scope, jadi token di sana berkuasa penuh atas akun itu.
- (−) Pendaftaran terbuka berlaku untuk semua platform yang disambungkan.
- (−) Webhook menyimpan alamat server. Bila domain sky-runner berubah, repo harus dimatikan lalu diaktifkan lagi.
