# Mengelola server

Halaman ini untuk admin.

## Hubungkan GitHub

Tanpa GitHub App, sky-runner tidak menerima job. Buka [GitHub App](/dashboard#/settings/github) dan ikuti langkahnya. Alamat server harus https dan bisa dijangkau dari internet.

## Siapa yang boleh memakai

- **Undangan.** Undang lewat email di halaman [Pengguna](/dashboard#/users). Tautannya berlaku 7 hari.
- **Pendaftaran terbuka.** Kalau diaktifkan, siapa saja yang punya akun GitHub bisa mendaftar dan menjalankan job di mesin Anda. Batas pemakaian tetap berlaku.

Admin masuk dengan email dan password. Akun admin tidak bisa masuk dengan GitHub.

## Label, limit, dan tenant

- [Label](/dashboard#/labels) mengatur nama yang ditulis di `runs-on` beserta ukuran VM-nya.
- [Limit](/dashboard#/limits) berlaku untuk semua tenant.
- [Tenant](/dashboard#/tenants) adalah akun atau organisasi yang memasang GitHub App. Tiap tenant bisa diberi batas sendiri atau ditangguhkan.

Perubahan berlaku untuk job berikutnya, tanpa restart.

## Sandbox

[Sandbox](/#/docs/sandbox) mati sampai Anda mengisi jatahnya di halaman [Sandbox](/dashboard#/sandboxes). Jatah itu batas untuk semua sandbox bersama-sama, bukan ruang yang dikunci: runner tetap memakainya selama tidak ada sandbox. Host butuh agent dan image v0.6.0 atau lebih baru.

Di halaman yang sama, **Ukuran dan durasi** mengatur ukuran dan pilihan lama sandbox. Ukuran bisa ditambah, diubah, dihapus, atau dinonaktifkan. Sandbox yang sudah menyala tidak ikut berubah.

Dua hal khusus untuk admin:

- Ukuran yang nonaktif tetap bisa dipakai admin.
- Saat membuat sandbox, admin bisa memilih **Tanpa batas**. Sandbox itu menyala sampai dihapus dan memakai jatah selama itu. Isinya tetap hilang bila agent atau host di-restart, dan upgrade agent di host itu menunggu sampai sandbox-nya dihapus.

## Memperbarui

Halaman [Pembaruan](/dashboard#/settings/updates) memberi tahu bila ada versi baru dan cara memasangnya. Cadangkan database sebelum memperbarui.

## Lupa password admin

Jalankan di mesin control plane:

```bash
printf "%s\n" "Password-Baru-1!" | docker compose exec -T controller /sky-runner users set-password <email>
```
