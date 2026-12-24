# sky-sbx, sandbox tidur, limit, pembaruan, dan pilihan OS

Disetujui 2026-12-24. Tujuan: sandbox terasa seperti komputer milik pengguna sendiri. Mudah dimasuki,
isinya tetap ada, dan tidak memakan RAM saat ditinggal.

## Rilis 1: sky-sbx, limit, pembaruan
- `sky-sandbox-cli` menjadi `sky-sbx`. Server bawaan `https://runner.skyxserver.com`; `login --server` memilih yang lain.
- `curl -fsSL <konsol>/sky-sbx.sh | sh` dan padanan PowerShell. Di Debian/Ubuntu skrip mendaftarkan repo apt.
  Homebrew lewat tap `UnknowUser0/tap`. Winget setelah lolos pemeriksaan Microsoft.
- `ssh sbx_ID@sky-sbx` memakai ssh biasa, jadi scp dan VS Code ikut bisa. `login` menulis blok `Host sky-sbx`.
- Limit dan pemakaian tampil di atas halaman Ringkasan dan Sandbox pengguna.
- Rilis baru dicek tiap menit dengan permintaan bersyarat memakai token App (304 tidak memakan batas API),
  tanpa token tiap 5 menit, lalu didorong ke konsol yang terbuka.

## Rilis 2: tidur dan durasi
- Durasi = lama tanpa terminal atau SSH yang tersambung sebelum tidur. Admin boleh memilih tidak pernah tidur.
- Tidur = VM dimatikan, disk disimpan. File, paket, dan image Docker tetap ada; program berhenti.
- vCPU dan RAM dilepas, disk tetap dihitung. Bangun di host yang sama saat dibuka; bila penuh, menunggu.
- Port publik mati saat tidur dan alamatnya berganti.
- Dihapus setelah tidur 7 hari dengan peringatan; angkanya bisa diubah admin.
- Tiap pilihan durasi: aktif/nonaktif, tambah, ubah, hapus.

## Rilis 3: OS
- Ubuntu 26.04 menggantikan 24.04, termasuk untuk job. Debian 13 image baru. OS dipilih saat membuat sandbox.

## Pilihan yang tidak diambil
- Menyimpan isi RAM (snapshot Firecracker): disk tambahan sebesar RAM, koneksi jaringan tidak dijamin selamat.
