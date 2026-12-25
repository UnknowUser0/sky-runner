# Mengelola server

Halaman ini untuk admin.

## Hubungkan GitHub

Tanpa GitHub App, sky-runner tidak menerima job. Buka [GitHub App](/dashboard#/settings/github) dan ikuti langkahnya. Alamat server harus https dan bisa dijangkau dari internet.

## Siapa yang boleh memakai

- **Undangan.** Undang lewat email di halaman [Pengguna](/dashboard#/users). Tautannya berlaku 7 hari.
- **Pendaftaran terbuka.** Kalau diaktifkan, siapa saja yang punya akun GitHub bisa mendaftar dan menjalankan job di mesin Anda. Batas pemakaian tetap berlaku.

Admin masuk dengan email dan password. Akun admin tidak bisa masuk dengan GitHub.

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

## Memperbarui

Halaman [Pembaruan](/dashboard#/settings/updates) memberi tahu bila ada versi baru dan cara memasangnya. Cadangkan database sebelum memperbarui.

## Lupa password admin

Jalankan di mesin control plane:

```bash
printf "%s\n" "Password-Baru-1!" | docker compose exec -T controller /sky-runner users set-password <email>
```
