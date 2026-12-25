# Mengelola server

Halaman ini untuk admin.

## Hubungkan GitHub

Tanpa GitHub App, sky-runner tidak menerima job. Buka [GitHub App](/dashboard#/settings/github) dan ikuti langkahnya. Alamat server harus https dan bisa dijangkau dari internet.

## Hubungkan Gitea atau GitLab

Buka [Gitea dan GitLab](/dashboard#/settings/forges). Satu koneksi untuk satu organisasi, grup, atau pengguna.

1. Buat access token. Di Gitea izinnya repository (read and write), organization (read), dan user (read), dan pemiliknya harus admin di repo yang dipakai. Di GitLab scope-nya `api`, dan pemiliknya harus Maintainer atau Owner di project yang dipakai.
2. Isi alamat server, pemilik, dan token, lalu pilih **Hubungkan**.
3. Pasang webhook di Gitea atau GitLab dengan alamat dan secret yang ditampilkan. Centang hanya **Workflow Job** di Gitea, atau **Job events** di GitLab.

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

Setiap koneksi menjadi satu [tenant](/dashboard#/tenants) dengan limit yang sama seperti tenant lain. Hanya admin yang melihatnya, dan log job dibuka di Gitea atau GitLab.

## Siapa yang boleh memakai

- **Undangan.** Undang lewat email di halaman [Pengguna](/dashboard#/users). Tautannya berlaku 7 hari.
- **Pendaftaran terbuka.** Kalau diaktifkan, siapa saja yang punya akun GitHub bisa mendaftar dan menjalankan job di mesin Anda. Batas pemakaian tetap berlaku.

Admin masuk dengan email dan password. Akun admin tidak bisa masuk dengan GitHub.

## Admin dan super admin

Akun pertama yang dibuat saat setup adalah **super admin**. Admin lain tidak bisa menurunkan, menonaktifkan, atau menghapusnya, dan server menolak permintaan itu walau dikirim langsung ke API.

Di halaman [Pengguna](/dashboard#/users), admin bisa:

- **Jadikan admin** untuk pengguna yang sudah pernah masuk dengan email dan password. Akun yang hanya masuk lewat GitHub tidak bisa dijadikan admin, karena admin wajib masuk dengan password.
- **Jadikan pengguna** untuk admin selain super admin. Sesi admin orang itu langsung dicabut.

Harus selalu tersisa minimal satu admin aktif. Tidak ada yang bisa mengubah akunnya sendiri.

Untuk memindahkan super admin ke admin lain, jalankan di mesin control plane:

```bash
docker compose exec -T controller /sky-runner users set-super <email>
```

## Label, limit, dan tenant

- [Label](/dashboard#/labels) mengatur nama yang ditulis di `runs-on` beserta ukuran VM-nya. Label nonaktif tidak dilayani untuk user biasa, tetapi tetap bisa dipakai tenant yang terhubung ke akun admin.
- [Limit](/dashboard#/limits) berlaku untuk semua tenant.
- [Tenant](/dashboard#/tenants) adalah akun atau organisasi yang memasang GitHub App. Tiap tenant bisa diberi batas sendiri atau ditangguhkan.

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

Disk sandbox hanya ada di satu host, kecuali penyimpanan R2 atau S3 diatur di `.env` server. Setelah itu disknya dicadangkan setiap kali sandbox tidur, dan host lain bisa melanjutkannya bila host-nya mati.

Buat satu bucket privat dan satu kunci API yang dibatasi ke bucket itu, isi `SKY_S3_ENDPOINT`, `SKY_S3_BUCKET`, `SKY_S3_ACCESS_KEY`, dan `SKY_S3_SECRET_KEY`, lalu jalankan `docker compose up -d`. Host butuh agent v0.11.0. Halaman Sandbox menampilkan waktu cadangan terakhir dan sebabnya bila gagal.

## Memperbarui

Halaman [Pembaruan](/dashboard#/settings/updates) memberi tahu bila ada versi baru dan cara memasangnya. Cadangkan database sebelum memperbarui.

## Lupa password admin

Jalankan di mesin control plane:

```bash
printf "%s\n" "Password-Baru-1!" | docker compose exec -T controller /sky-runner users set-password <email>
```
