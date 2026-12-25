# Menambah mesin

Halaman ini untuk admin. Mesin yang menjalankan VM disebut host.

## Syarat

- CPU x86_64 atau ARM64 dengan KVM aktif: mesin fisik, atau VM dengan nested virtualization.
- Debian 12 disarankan. Ubuntu 24.04 juga bisa. Sistem lain, misalnya Debian 13, mendapat peringatan dari pemeriksaan dan tidak dijamin.
- Bukan container sistem seperti LXC, Proxmox CT, atau OpenVZ.
- WSL2 bisa untuk uji coba, tetapi host ikut mati saat Windows tidur.

Periksa KVM di mesinnya:

```bash
ls -l /dev/kvm
```

## Pasang

1. Buka [Host](/dashboard#/hosts), lalu tekan **Tambah host** dan beri nama.
2. Salin perintahnya dan jalankan di mesin itu. Perintah hanya bisa dipakai sekali.
3. Setelah host online, pilih image yang boleh dijalankan. Tanpa image, host tidak menerima job. Image Debian butuh agent v0.9.0.

## Kapasitas

Host menyisihkan 1 vCPU, 1 GiB RAM, dan 5 GiB di tiap disk untuk sistemnya sendiri. Sisanya dipakai VM, tanpa overcommit: VM baru dibuat hanya kalau vCPU, RAM, dan disk benar-benar cukup.

## Pemakaian mesin

Halaman host menampilkan grafik CPU, RAM, disk terisi, baca dan tulis disk, serta jaringan selama 1 jam, 24 jam, atau 7 hari. Angkanya untuk seluruh mesin, termasuk VM dan program lain. Host butuh agent v0.12.0 atau lebih baru. Garis yang terputus berarti host tidak melapor saat itu.

## Lebih dari satu disk

Di halaman host, bagian **Disk**, centang disk yang boleh dipakai VM. Awalnya hanya disk utama. Host butuh agent v0.7.0 atau lebih baru.

- Satu VM berada utuh di satu disk, yaitu yang paling lega. Sisa dua disk tidak digabung: VM 80 GiB butuh satu disk dengan 80 GiB kosong.
- Image cukup satu untuk semua disk, dan disimpan di disk utama. Pakai disk tercepat sebagai disk utama, karena semua VM membaca sistemnya dari sana. Agent sebelum v0.10.0 masih menyalin image ke tiap disk, sekitar 2,4 GB per image.
- Disk yang dilepas tidak menerima VM baru. VM di sana berjalan sampai selesai.
- Disk harus ext4, XFS, atau btrfs, dan berukuran sedikitnya 10 GiB.

Disk yang sudah di-mount muncul sendiri. Untuk disk yang masih kosong, jalankan ini di mesinnya. Perintahnya meminta konfirmasi, memformat disk, dan me-mount-nya. Disk yang sudah berisi ditolak.

```bash
sudo sky-agent disk list
sudo sky-agent disk add /dev/sdb
```

Di WSL, disk baru sering baru muncul setelah `sudo sky-agent restart`. Restart menghentikan VM yang berjalan.

## Pemeliharaan

- **Kosongkan** menghentikan job baru dan membiarkan VM yang berjalan selesai. Pakai ini sebelum me-restart mesin.
- **Upgrade agent** muncul bila agent di host sudah lama. Host dikosongkan, dipasangi versi baru, lalu menerima job lagi.
- **Cabut host** memutus mesin secara permanen. VM yang masih berjalan di sana ditandai gagal.

Perintah yang berguna di mesinnya:

```bash
sudo sky-agent status
sudo sky-agent logs -f
```
