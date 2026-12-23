# Batasan, non-goals, dan risiko tersisa

Dokumen ini jujur tentang apa yang **tidak** dilakukan sky-runner v1. Status: diperbarui setelah v0.2.0 (layanan bersama, penempatan VM, tanpa image-builder di Compose).

## Non-goals v1

- Runner arm64, macOS, dan Windows.
- GitLab, Gitea, Forgejo, atau CI lain selain GitHub Actions.
- GPU dan PCI passthrough.
- Host di dalam container sistem (LXC, LXD, Proxmox CT, OpenVZ, Docker).
- Host produksi di WSL2. Bisa untuk uji coba, tetapi agent ikut mati saat Windows tidur atau restart (docs/install.md §6.6).
- Kubernetes sebagai platform deploy.
- Cache bersama antar-job di host (sengaja: jalur kebocoran antar-tenant). Gunakan `actions/cache`.
- Snapshot/restore VM untuk boot lebih cepat.

## Perbedaan dengan `ubuntu-latest`

| | GitHub-hosted `ubuntu-latest` | sky-runner |
|---|---|---|
| Isi image | Ratusan tool dan SDK (puluhan GB) | Daftar kecil di `image/packages.txt`, lihat `/etc/sky-runner/software-list.txt` |
| Bahasa (Node, Go, Java, dll.) | Terpasang | Pasang dengan `actions/setup-*` |
| Docker | Ada | Ada, dockerd milik VM |
| `sudo` | Tanpa password | Tanpa password (batas isolasi = VM) |
| systemd | Ada | **Tidak ada**; init adalah `sky-guest`. `systemctl` tidak berfungsi |
| IPv6 | Ada | **Mati** |
| Label | `ubuntu-latest` | `sky-runner-*` sesuai daftar di Pengaturan → Label runs-on |
| Service containers (`services:`) | Didukung | Seharusnya berjalan karena Docker ada di VM; **belum diuji** |

## Perilaku GitHub yang perlu diketahui

- **Runner JIT tidak terikat ke job tertentu.** VM yang dibuat untuk job A bisa mengambil job B dengan label sama di tenant yang sama. Akibatnya job yang ditolak controller (kuota, fork) masih bisa dijalankan oleh VM lain. Kuota menit tetap dihitung dari VM yang benar-benar berjalan; untuk fork, hook `job-started` di guest menggagalkan job.
- **Job yang ditolak tidak dibatalkan di GitHub.** Ia tetap `queued` sampai GitHub membatalkannya sendiri (24 jam untuk self-hosted).
- **Biaya GitHub untuk runner self-hosted.** Pemakaian runner self-hosted di repo publik gratis. GitHub sempat mengumumkan biaya platform USD 0,002 per menit untuk runner self-hosted di repo privat mulai 1 Maret 2026, lalu menundanya tanpa tanggal baru ([pengumuman GitHub](https://github.com/resources/insights/2026-pricing-changes-for-github-actions)). Status ini perlu dicek ulang sebelum memakai sky-runner untuk repo privat dalam jumlah besar.
- **Repo publik di organisasi**: runner group *Default* secara bawaan tidak melayani repo publik (docs/install.md §4.4).

## Layanan bersama (multi-tenant)

- **Host dipakai bersama semua tenant.** Isolasi antar-tenant adalah microVM, bukan host terpisah. Host khusus untuk satu tenant (bawa mesin sendiri) belum ada.
- **GitHub App tunggal.** Semua tenant memakai satu App milik operator, yang diisi di dashboard; private key dan webhook secret hanya di control plane operator. Pengguna tidak bisa menjalankan control plane sendiri dengan App itu; yang ingin mandiri menjalankan control plane sendiri dan mengisi App-nya sendiri (docs/install.md §4).
- **Satu tingkat akun.** Dashboard punya akun super admin (dibuat saat setup), tanpa peran lain, tanpa undangan, tanpa SSO/2FA. Penambahan akun admin kedua belum ada di UI.
- **Pengunjung pertama menjadi super admin.** Halaman setup tidak dilindungi kode undangan; buat akun segera setelah deploy (docs/install.md §5).
- **Penempatan sederhana.** Job baru ke host dengan proporsi vCPU bebas terbesar, FIFO global, tanpa prioritas atau round-robin antar-tenant (tenant besar bisa menunda tenant kecil, dibatasi `max_parallel`). Request besar bisa menunggu lama saat host nyaris penuh karena request kecil di belakangnya boleh mendahului.
- **Polling per host.** Setiap agent yang menunggu memicu satu query claim per detik. Nyaman untuk puluhan sampai ratusan host; di atas itu ganti dengan `LISTEN/NOTIFY` (`ponytail` di kode).
- **Host milik tenant (BYO) belum ada.** Butuh token host yang terikat tenant dan filter claim per tenant (ADR-0006).
- **Tidak ada penagihan, akun pengguna, atau pendaftaran mandiri.** Kuota per tenant diatur operator lewat CLI/konsol.

## Operasional

- **Restart agent menghentikan semua VM di host itu.** VM tidak diambil alih lintas restart; job yang sedang berjalan gagal. Lakukan upgrade agent saat sepi.
- **Upgrade base image** tidak memengaruhi VM yang sedang berjalan (hard link ke inode lama); VM baru memakai image baru. Host agent butuh akses keluar ke lokasi base image (default github.com).
- **Satu controller.** Rate limit dan long-poll berada di memori satu proses (ditandai `ponytail:` di kode). Multi-replika controller belum didukung.
- **Log konsol VM** dibatasi 16 MiB per VM dan dihapus setelah 7 hari; output job yang sebenarnya ada di GitHub.
- **Ubuntu 24.04 (kernel 6.8)** bukan host kernel yang divalidasi Firecracker. Debian 12 (6.1) disarankan untuk produksi.

## Risiko keamanan tersisa

Ringkasan; detail di [security-model.md](security-model.md).

- Bug 0-day di KVM, Firecracker, atau kernel host dapat menembus isolasi. Mitigasi: update cepat.
- Egress internet publik terbuka: job bisa mengirim data keluar atau dipakai untuk penyalahgunaan atas nama IP host.
- Bandwidth per VM belum dibatasi.
- Data scratch disk yang dihapus bisa tersisa di blok disk host sampai tertimpa (hanya terbaca root host). Enkripsi disk host disarankan.
- Izin GitHub App **Administration: write** (dibutuhkan untuk instalasi di akun pribadi) cukup luas.
- Checksum kernel guest diverifikasi lewat TLS, belum lewat tanda tangan GPG.

## Belum teruji (per tahap 7)

- Belum ada uji e2e di mesin KVM nyata. Daftar hal yang ditandai "perlu dicek ulang" ada di [architecture.md](architecture.md) §10.1 dan §10.4.
- `docker compose up`, Postgres 18, Prometheus, Grafana, deploy lewat Dokploy, dan contoh konfigurasi nginx/Caddy di docs/install.md belum dijalankan di lingkungan pengembangan (tidak ada Docker daemon). Image controller dan base image dibangun CI rilis. Integration test (termasuk penempatan dan kapasitas antar-host di `internal/agentapi`) dijalankan di Postgres 16 secara lokal; CI memakai Postgres 18.
- Penempatan dengan lebih dari satu host nyata dan beberapa VM bersamaan di KVM nyata hanya diuji dengan agent/hypervisor tiruan, belum di mesin KVM (test/e2e).
