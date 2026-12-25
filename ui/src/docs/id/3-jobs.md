# Job dan log

## Perjalanan satu job

1. GitHub memberi tahu sky-runner bahwa ada job baru.
2. sky-runner memeriksa label, repo, dan kuota. Job yang tidak memenuhi syarat ditolak.
3. Mesin dengan ruang paling lega membuat VM. Kalau semua penuh, job menunggu.
4. Runner menjalankan job.
5. VM dihapus beserta seluruh isinya.

## Membaca log

Buka job di halaman [Job](/dashboard#/jobs), lalu tekan **Lihat log**. GitHub baru membuka isi log setelah job selesai. Selama job berjalan, Anda melihat daftar langkah dan statusnya.

Log repo privat hanya bisa dibuka oleh pemilik akun dan anggota organisasi yang punya akses ke repo itu di GitHub. Admin sky-runner tidak dikecualikan. Log repo publik bisa dibuka semua orang yang sudah masuk.

## Kalau job ditolak

Alasannya tampil di halaman job. Job yang ditolak tetap terlihat *Queued* di GitHub sampai Anda membatalkannya, atau sampai GitHub membatalkannya sendiri setelah 24 jam.

| Alasan | Yang bisa dilakukan |
|---|---|
| Label tidak dikenal | Periksa ejaan `runs-on` dengan daftar di halaman [Label](/dashboard#/labels). |
| Label sedang dinonaktifkan | Pakai label lain dari halaman [Label](/dashboard#/labels), atau minta admin mengaktifkannya lagi. |
| Repo belum diaktifkan | Aktifkan repo itu di halaman [Repo](/dashboard#/repos). |
| Ukuran VM melebihi batas | Pakai label yang lebih kecil, atau minta admin menaikkan batas. |
| Kuota harian tercapai | Tunggu hari berikutnya. Hari kuota dihitung dalam UTC. |
| Job dari fork ditolak | Admin harus mengizinkan job dari fork untuk akun Anda. |

Setelah penyebabnya diperbaiki, jalankan ulang job dari GitHub.

## Kalau job lama menunggu

Buka halaman [Kapasitas](/#/capacity). Kalau tidak ada vCPU kosong, job berjalan setelah VM lain selesai. Job juga menunggu bila akun Anda sudah mencapai batas VM bersamaan.
