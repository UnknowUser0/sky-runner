# Batasan

Yang tidak dilakukan sky-runner, bedanya dengan runner milik GitHub, dan yang belum diuji. Halaman ini sesuai dengan v0.14.1.

## Tidak didukung

- **Runner macOS dan Windows.** Firecracker hanya menjalankan guest Linux.
- **CI selain GitHub Actions, Gitea Actions, dan GitLab CI**, seperti Forgejo dan Jenkins.
- **Job GPU** dan PCI passthrough.
- **Host di dalam container sistem**, seperti LXC, Proxmox CT, OpenVZ, atau Docker.
- **WSL2 untuk produksi.** Host berhenti saat Windows tidur atau restart.
- **Cache bersama antar-job di host.** Data satu tenant bisa bocor ke tenant lain. Gunakan `actions/cache`.

## Dibandingkan dengan ubuntu-latest

| | ubuntu-latest | sky-runner |
|---|---|---|
| Alat yang sudah terpasang | Ratusan | Sedikit |
| Bahasa seperti Node, Go, dan Java | Terpasang | Pakai `actions/setup-*` |
| Docker dan service container | Ada | Ada, di dalam VM |
| `sudo` | Tanpa password | Tanpa password |
| systemd | Ada | Tidak ada, `systemctl` tidak berfungsi |
| IPv6 | Ada | Mati |

## Gitea dan GitLab

- **GitLab belum diuji dengan server sungguhan.** Gitea sudah diuji dengan versi 1.26.2, tetapi belum di dalam VM.
- **Host butuh image-v0.9.0.** Base image yang lebih lama tidak bisa menjalankan job ini.
- **Login pengguna belum diuji dengan server GitLab dan Gitea sungguhan.** Satu server GitLab dan satu server Gitea untuk login; server lain lewat access token dengan webhook manual.
- **Izin aplikasinya luas.** GitLab hanya punya scope `api` untuk ini, dan Gitea sebelum 1.23 memberi akses penuh ke akun.
- **Log job dibuka di Gitea atau GitLab**, bukan di dashboard.
- **Job fork yang ditolak di Gitea bisa berjalan beberapa detik** bila diambil VM dengan label yang sama. Server lalu menghentikan VM itu.

## Perilaku GitHub yang perlu diketahui

- **VM tidak terikat ke satu job.** VM yang dibuat untuk job A bisa mengambil job B bila labelnya sama dan tenant-nya sama.
- **Job yang ditolak tidak dibatalkan di GitHub.** Job itu tetap mengantre sampai Anda membatalkannya, atau sampai GitHub membatalkannya setelah 24 jam.
- **Log baru bisa dibuka setelah job selesai.** GitHub tidak menyediakannya lebih awal.

## Satu instalasi dipakai bersama

- **Semua tenant berbagi host.** Pemisahnya adalah VM. Host khusus untuk satu tenant belum ada.
- **Belum ada login dua faktor.**
- **Tidak ada penagihan.** Limit tiap tenant diatur admin.
- **Job tidak punya prioritas.** Tenant dengan banyak job bisa menunda yang lain, sampai batas VM bersamaan miliknya.

## Sandbox

- **Tanpa penyimpanan R2 atau S3, disknya hanya ada di satu host.** Bila host itu rusak, isinya hilang. Dengan penyimpanan itu, disk dicadangkan saat sandbox tidur, jadi perubahan setelahnya masih bisa hilang.
- **Tidur mematikan VM.** Program yang berjalan berhenti, karena isi memori tidak disimpan.
- **Port HTTP yang dibagikan tidak punya jaminan ketersediaan.** Lalu lintasnya lewat layanan gratis Cloudflare, dan alamatnya acak.

## Menjalankannya

- **Restart agent menghentikan semua VM di host itu.** Job yang berjalan gagal, dan sandbox ditidurkan.
- **Hanya ada satu control plane.** Menjalankan beberapa salinan belum didukung.
- **Satu VM tidak bisa memakai dua disk.** Label 80 GiB butuh satu disk dengan sisa 80 GiB.
- **Semua VM membaca sistemnya dari disk utama.** Bila disk itu lambat atau rusak, semua VM di host ikut terdampak.

## Belum diuji

- **ARM64 di mesin ARM sungguhan.** Image-nya sudah dirilis, tetapi belum pernah berjalan di mesin ARM.
- **Uji end-to-end resmi**, termasuk isolasi antara dua tenant yang berjalan bersamaan. Yang sudah terbukti adalah pemakaian sehari-hari: CI proyek ini berjalan di sky-runner.
- **Satu base image untuk beberapa disk**, baru di v0.10.0, belum dijalankan dengan VM sungguhan.
- **Lebih dari satu host.** Pembagian job hanya diuji dengan agent tiruan.
- Pemasangan di Dokploy, Prometheus dan Grafana, serta contoh pengaturan proxy.
