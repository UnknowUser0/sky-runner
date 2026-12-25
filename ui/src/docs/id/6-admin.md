# Mengelola server

Halaman ini untuk admin.

## Hubungkan GitHub, GitLab, dan Gitea

Ketiganya diatur di satu halaman: [Aplikasi](/dashboard#/settings/apps). Hubungkan minimal satu, karena tanpa itu tidak ada job yang masuk. Alamat server harus https dan bisa dijangkau dari internet.

- **[GitHub](/dashboard#/settings/apps/github).** Buat satu GitHub App dan ikuti empat langkahnya.
- **[GitLab](/dashboard#/settings/apps/gitlab).** Buat aplikasi di GitLab dengan Redirect URI yang ditampilkan, **Confidential** dicentang, dan scope `api`. Lalu isi Application ID dan Secret-nya.
- **[Gitea](/dashboard#/settings/apps/gitea).** Buat aplikasi OAuth2 di Gitea dengan Redirect URI yang ditampilkan dan **Confidential Client** dicentang. Lalu isi Client ID dan Client Secret-nya.

Setelah itu pengguna mengaitkan akunnya, memilih repo sendiri, dan webhook dipasang otomatis. Tombol masuk untuk tiap platform muncul setelah [pendaftaran dibuka](/dashboard#/users).

Untuk login, satu server GitLab dan satu server Gitea. Gitea sebelum 1.23 memberi aplikasi akses penuh ke akun pengguna; versi yang lebih baru membatasinya.

### Koneksi access token

Tidak wajib. Pakai ini untuk server kedua, atau untuk satu organisasi atau grup yang Anda urus sendiri tanpa login pengguna.

1. Buat access token. Di Gitea izinnya repository (read and write), organization (read), dan user (read), dan pemiliknya harus admin di repo yang dipakai. Di GitLab scope-nya `api`, dan pemiliknya harus Maintainer atau Owner di project yang dipakai.
2. Isi alamat server, pemilik, dan token di tab platformnya, lalu pilih **Tambah koneksi**.
3. Pasang webhook di Gitea atau GitLab dengan alamat dan secret yang ditampilkan. Centang hanya **Workflow Job** di Gitea, atau **Job events** di GitLab.

Tenant dari koneksi ini hanya terlihat oleh admin.

### Yang perlu disiapkan

Kalau sky-runner memakai alamat IP privat, Gitea memblokir webhook sampai alamat itu ditambahkan ke `ALLOWED_HOST_LIST` di bagian `[webhook]` pada `app.ini`.

Alamat Gitea atau GitLab harus bisa dijangkau dari server ini dan dari dalam VM. Perbarui dulu base image di host ke image-v0.9.0 atau lebih baru.

Di Gitea, tulis labelnya di `runs-on`:

```yaml
jobs:
  build:
    runs-on: sky-runner-small
```

Di GitLab, tulis di `tags`:

```yaml
build:
  tags: [sky-runner-small]
  script: make
```

Setiap akun yang dikaitkan dan setiap koneksi menjadi satu [tenant](/dashboard#/tenants) dengan limit yang sama seperti tenant lain. Log job dibuka di Gitea atau GitLab.

## Siapa yang boleh memakai

- **Undangan.** Undang lewat email di halaman [Pengguna](/dashboard#/users). Tautannya berlaku 7 hari.
- **Pendaftaran terbuka.** Kalau diaktifkan, siapa saja yang punya akun di platform yang dihubungkan (GitHub, GitLab, atau Gitea) bisa mendaftar dan menjalankan job di mesin Anda. Batas pemakaian tetap berlaku.

Admin yang punya password masuk dengan email dan password itu, bukan lewat GitHub, GitLab, atau Gitea. Admin tanpa password masuk lewat akun platformnya.

## Admin dan super admin

Akun pertama yang dibuat saat setup adalah **super admin**. Admin lain tidak bisa menurunkan, menonaktifkan, atau menghapusnya, dan server menolak permintaan itu walau dikirim langsung ke API.

Di halaman [Pengguna](/dashboard#/users), admin bisa:

- **Jadikan admin** untuk pengguna yang sudah pernah masuk, termasuk lewat GitHub, GitLab, atau Gitea. Untuk akun tanpa password, siapa pun yang menguasai akun platformnya ikut menguasai konsol, jadi pastikan akun itu memakai 2FA.
- **Jadikan pengguna** untuk admin selain super admin. Sesi admin orang itu langsung dicabut.

Harus selalu tersisa minimal satu admin aktif. Tidak ada yang bisa mengubah akunnya sendiri.

Untuk memindahkan super admin ke admin lain, jalankan di mesin control plane:

```bash
docker compose exec -T controller /sky-runner users set-super <email>
```

## Label, limit, dan tenant

- [Label](/dashboard#/labels) mengatur nama yang ditulis di `runs-on` atau `tags` beserta ukuran VM-nya. Label nonaktif tidak dilayani untuk user biasa, tetapi tetap bisa dipakai tenant yang terhubung ke akun admin.
- [Limit](/dashboard#/limits) berlaku untuk semua tenant.
- [Tenant](/dashboard#/tenants) adalah akun atau organisasi yang memasang GitHub App, serta akun dan koneksi GitLab dan Gitea. Tiap tenant bisa diberi batas sendiri atau ditangguhkan.

Perubahan berlaku untuk job berikutnya, tanpa restart.

## Sandbox

[Sandbox](/#/docs/sandbox) mati sampai Anda mengisi jatahnya di halaman [Sandbox](/dashboard#/sandboxes). Jatah itu batas untuk semua sandbox bersama-sama, bukan ruang yang dikunci: runner tetap memakainya selama tidak ada sandbox. Host butuh agent v0.8.0 dan image v0.8.0 atau lebih baru.

Pengguna memilih Ubuntu atau Debian saat membuat sandbox. Supaya Debian bisa dipilih, centang image Debian di halaman salah satu host.

Di halaman yang sama, tiap ukuran dan **durasi sebelum tidur** bisa ditambah, diubah, dihapus, atau dinonaktifkan. Sandbox yang sudah ada tidak ikut berubah.

Sandbox yang tidur melepas vCPU dan RAM, tetapi disknya tetap dihitung. Setelah 7 hari tanpa dibuka ia dihapus; ubah angkanya di **Atur jatah**.

Dua hal khusus untuk admin:

- Ukuran dan durasi yang nonaktif tetap bisa dipakai admin.
- Saat membuat sandbox, admin bisa memilih **Tidak pernah tidur**. Sandbox itu memakai jatah sampai dihapus, dan menyala lagi sendiri setelah agent atau host di-restart.

Upgrade agent menidurkan semua sandbox di host itu setelah job-nya selesai. Isinya tetap ada.

Disk sandbox hanya ada di satu host, kecuali penyimpanan R2 atau S3 diatur di `.env` server. Setelah itu disknya dicadangkan setiap kali sandbox tidur, dan host lain bisa melanjutkannya bila host-nya mati. Menghapus sandbox juga menghapus cadangannya, biasanya dalam satu menit.

Buat satu bucket privat dan satu kunci API yang dibatasi ke bucket itu, isi `SKY_S3_ENDPOINT`, `SKY_S3_BUCKET`, `SKY_S3_ACCESS_KEY`, dan `SKY_S3_SECRET_KEY`, lalu jalankan `docker compose up -d`. Host butuh agent v0.11.0. Halaman Sandbox menampilkan waktu cadangan terakhir dan sebabnya bila gagal.

## Memperbarui

Halaman [Pembaruan](/dashboard#/settings/updates) memberi tahu bila ada versi baru dan cara memasangnya. Cadangkan database sebelum memperbarui.

## Lupa password admin

Jalankan di mesin control plane:

```bash
printf "%s\n" "Password-Baru-1!" | docker compose exec -T controller /sky-runner users set-password <email>
```
