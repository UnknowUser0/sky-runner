# Menambah mesin

Halaman ini untuk admin. Mesin yang menjalankan VM disebut host.

## Syarat

- CPU x86_64 atau ARM64 dengan KVM aktif: mesin fisik, atau VM dengan nested virtualization.
- Debian 12 disarankan. Ubuntu 24.04 juga bisa.
- Bukan container sistem seperti LXC, Proxmox CT, atau OpenVZ.
- WSL2 bisa untuk uji coba, tetapi host ikut mati saat Windows tidur.

Periksa KVM di mesinnya:

```bash
ls -l /dev/kvm
```

## Pasang

1. Buka [Host](/dashboard#/hosts), lalu tekan **Tambah host** dan beri nama.
2. Salin perintahnya dan jalankan di mesin itu. Perintah hanya bisa dipakai sekali.
3. Setelah host online, pilih image yang boleh dijalankan. Tanpa image, host tidak menerima job.

## Kapasitas

Host menyisihkan 2 vCPU, 2 GiB RAM, dan 20 GiB disk untuk sistemnya sendiri. Sisanya dipakai VM, tanpa overcommit: VM baru dibuat hanya kalau vCPU, RAM, dan disk benar-benar cukup.

## Pemeliharaan

- **Kosongkan** menghentikan job baru dan membiarkan VM yang berjalan selesai. Pakai ini sebelum me-restart mesin.
- **Upgrade agent** muncul bila agent di host sudah lama. Host dikosongkan, dipasangi versi baru, lalu menerima job lagi.
- **Cabut host** memutus mesin secara permanen. VM yang masih berjalan di sana ditandai gagal.

Perintah yang berguna di mesinnya:

```bash
sudo sky-agent status
sudo sky-agent logs -f
```
