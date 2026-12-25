# Batasan, non-goals, dan risiko tersisa

Dokumen ini jujur tentang apa yang **tidak** dilakukan sky-runner v1. Status: sesuai v0.14.0.

## Non-goals v1

- **Runner macOS/iOS.** Build iOS butuh Xcode di macOS, dan lisensi macOS hanya mengizinkan virtualisasi di perangkat Apple. Tidak bisa di VPS Linux; perlu agent terpisah untuk mesin Mac.
- **Runner Windows.** Firecracker hanya mendukung guest Linux dan OSv, jadi perlu hypervisor kedua (misalnya QEMU/KVM) beserta sandbox dan agent guest sendiri. Image Windows juga tidak boleh kami sebarkan; operator harus membangunnya dari ISO dan lisensinya sendiri.
- CI selain GitHub Actions, Gitea Actions, dan GitLab CI (misalnya Forgejo, Jenkins, Buildkite).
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
| OS | Mengikuti versi `ubuntu-latest` | Ubuntu 26.04, atau Debian 13 untuk label yang memakai image Debian |
| systemd | Ada | **Tidak ada**; init adalah `sky-guest`. `systemctl` tidak berfungsi |
| IPv6 | Ada | **Mati** |
| Label | `ubuntu-latest` | `sky-runner-*` sesuai daftar di Mesin → Label |
| Service containers (`services:`) | Didukung | Didukung; CI proyek ini memakainya untuk Postgres dan Redis |

## Image ARM64

- **Di host ARM** (aarch64 dengan KVM) image ini berjalan langsung di CPU host. Kode dan artefaknya ada, tetapi **belum diuji di mesin ARM sungguhan**.
- **Di host x86** CPU ARM diterjemahkan QEMU di dalam microVM (docs/architecture.md §11). Diukur pada VM 4 vCPU dan 3 GiB: loop Python 13 kali lebih lambat (2,5 detik, x64 0,19 detik) dan runner siap sekitar 6 detik setelah boot (x64 1,6 detik). Cocok untuk build ringan dan uji kecocokan, bukan kompilasi besar. Label ARM di host x86 sebaiknya minimal 4 vCPU dan 4 GiB RAM: 512 MiB dipakai emulator. ICMP (`ping`) keluar tidak berfungsi.
- **Host ARM tidak bisa menjalankan image x64.** Opsinya terkunci di konsol.

## Perilaku GitHub yang perlu diketahui

- **Runner JIT tidak terikat ke job tertentu.** VM yang dibuat untuk job A bisa mengambil job B dengan label sama di tenant yang sama. Akibatnya job yang ditolak controller (kuota, fork) masih bisa dijalankan oleh VM lain. Kuota menit tetap dihitung dari VM yang benar-benar berjalan; untuk fork, hook `job-started` di guest menggagalkan job.
- **Job yang ditolak tidak dibatalkan di GitHub.** Ia tetap `queued` sampai GitHub membatalkannya sendiri (24 jam untuk self-hosted).
- **Biaya GitHub untuk runner self-hosted.** Pemakaian runner self-hosted di repo publik gratis. GitHub sempat mengumumkan biaya platform USD 0,002 per menit untuk runner self-hosted di repo privat mulai 1 Maret 2026, lalu menundanya tanpa tanggal baru ([pengumuman GitHub](https://github.com/resources/insights/2026-pricing-changes-for-github-actions)). Status ini perlu dicek ulang sebelum memakai sky-runner untuk repo privat dalam jumlah besar.
- **Repo publik di organisasi**: runner group *Default* secara bawaan tidak melayani repo publik (docs/install.md §4.4).

## Gitea dan GitLab

Rancangannya di [ADR-0007](adr/0007-gitea-gitlab-adapters.md) dan [ADR-0008](adr/0008-gitlab-gitea-login.md).

- **GitLab belum diuji dengan server sungguhan**, hanya dengan server tiruan yang mengikuti kode sumbernya. Gitea diuji dengan Gitea 1.26.2 dan gitea-runner 6.2.1 (job, `actions/checkout`, PR dari fork), tetapi runner-nya berjalan di container, belum di dalam microVM.
- **Butuh image-v0.9.0.** VM dari base image lama tidak bisa menjalankan job Gitea dan GitLab.
- **Gitea harus mendukung runner ephemeral** dan mengirim webhook *Workflow Job*. Versi yang belum mendukungnya ditolak saat runner didaftarkan, dan job-nya tetap antre.
- **Job yang ditolak bisa sempat berjalan.** Seperti di GitHub, VM bisa mengambil job lain dengan label sama di repo yang sama. Controller menghentikan VM itu begitu webhook-nya masuk, jadi job fork bisa berjalan beberapa detik. Di Gitea tidak ada hook di guest sebagai lapis kedua.
- **Login dengan GitLab dan Gitea hanya diuji dengan server tiruan.** Satu server per platform untuk login; server lain lewat access token.
- **Repo yang ditambah belakangan tidak aktif sendiri.** Pengguna mengaktifkan repo satu per satu atau semuanya sekaligus, dan satu repo hanya dilayani satu akun.
- **Webhook menyimpan alamat server.** Bila `SKY_PUBLIC_URL` berubah, matikan lalu aktifkan lagi repo GitLab dan Gitea.
- **Webhook koneksi access token dipasang manual.** GitLab Free tidak punya webhook grup, jadi pasang di tiap project.
- **Log job dibuka di platformnya**, bukan di dashboard.
- **Job GitLab selalu berjalan di container** (executor Docker, bawaan `debian:trixie`). Image pembantu GitLab Runner diunduh di setiap VM.
- **Job Gitea berjalan langsung di VM.** Node.js untuk action JavaScript diunduh di setiap VM.
- **Server di jaringan privat** tidak bisa dijangkau VM kecuali rentangnya diizinkan di host.

## Layanan bersama (multi-tenant)

- **Host dipakai bersama semua tenant.** Isolasi antar-tenant adalah microVM, bukan host terpisah. Host khusus untuk satu tenant (bawa mesin sendiri) belum ada.
- **GitHub App tunggal.** Semua tenant memakai satu App milik operator, yang diisi di dashboard; private key dan webhook secret hanya di control plane operator. Pengguna tidak bisa menjalankan control plane sendiri dengan App itu; yang ingin mandiri menjalankan control plane sendiri dan mengisi App-nya sendiri (docs/install.md §4).
- **Dua peran akun.** Admin dan pengguna, tanpa 2FA. Admin yang punya password tidak bisa masuk lewat GitHub, GitLab, atau Gitea; admin tanpa password hanya masuk lewat sana, jadi keamanannya mengikuti akun platform itu.
- **Log job hanya setelah selesai.** API GitHub tidak memberi isi log selama job berjalan; konsol menampilkan langkah dan statusnya. Log yang sangat panjang dipotong ke 2 MiB terakhir.
- **Cache konsol untuk satu controller.** Bila tidak ada browser yang tersambung lewat SSE, data di halaman publik bisa terlambat sampai 5 detik. Jumlah job per status dihitung dari seluruh tabel job (sekitar 0,1 detik untuk 500 ribu job, setengah detik saat mencari).
- **Pengunjung pertama menjadi super admin.** Halaman setup tidak dilindungi kode undangan; buat akun segera setelah deploy (docs/install.md §5).
- **Penempatan sederhana.** Job baru ke host dengan proporsi vCPU bebas terbesar, FIFO global, tanpa prioritas atau round-robin antar-tenant (tenant besar bisa menunda tenant kecil, dibatasi `max_parallel`). Request besar bisa menunggu lama saat host nyaris penuh karena request kecil di belakangnya boleh mendahului.
- **Polling per host.** Setiap agent yang menunggu memicu satu query claim per detik. Nyaman untuk puluhan sampai ratusan host; di atas itu ganti dengan `LISTEN/NOTIFY`.
- **Host milik tenant (BYO) belum ada.** Butuh token host yang terikat tenant dan filter claim per tenant (ADR-0006).
- **Tidak ada penagihan.** Kuota per tenant diatur operator lewat CLI/konsol. Bila pendaftaran dibuka, satu orang bisa memakai beberapa akun GitHub untuk mendapat kuota lebih.

## Sandbox

- **Tanpa R2/S3, disknya hanya ada di satu host.** Host yang rusak atau dicabut menghilangkan isinya, dan sandbox tidak bisa pindah host.
- **Dengan R2/S3, cadangan hanya dibuat saat sandbox tidur.** Yang belum pernah tidur, termasuk yang tidak pernah tidur, belum punya cadangan; perubahan sejak tidur terakhir hilang bila host-nya mati selagi sandbox menyala. Jeda sandbox untuk mencadangkannya saat itu juga. Satu host mencadangkan satu sandbox pada satu waktu. Isinya tidak dienkripsi oleh sky-runner, hanya oleh penyimpanan dan HTTPS. Cadangan dihapus segera setelah sandbox dihapus; potongan yang masih diunggah saat itu disapu sekitar 70 menit kemudian.
- **Mencadangkan memakai CPU, RAM, dan disk host.** Seluruh isi disk sandbox dibaca setiap kali ia tidur, dan RAM agent bisa naik sampai sekitar 300 MB selama itu. Kecepatan baca disknya belum dibatasi.
- **Cadangan butuh base image versi asalnya.** Host pengganti mengunduhnya dari sumber image, jadi rilis lama jangan dihapus. Sandbox dengan image yang dipasang manual tidak bisa dicadangkan.
- **Tidur mematikan VM.** RAM tidak disimpan, jadi program berhenti. Yang dihitung hanya terminal dan SSH: pengunjung port HTTP atau program yang sibuk tidak menunda tidur.
- **Ubuntu 24.04 tidak tersedia lagi** untuk job dan sandbox baru sejak image-v0.8.0.
- **Base image-nya tetap yang dipakai saat dibuat**, karena isi disknya bergantung pada image itu. Image lama ikut tersimpan sampai sandbox dihapus.
- **Semua VM membaca base image dari disk utama**, termasuk VM di disk lain (agent v0.10.0). Disk utama yang lambat atau rusak berdampak ke semua VM di host itu. Jangan turunkan agent ke versi sebelum v0.10.0 selama ada sandbox di disk lain: agent lama tidak bisa membangunkannya.
- **Port HTTP memakai quick tunnel Cloudflare**: tanpa jaminan ketersediaan, alamat acak, dan paling banyak 200 permintaan bersamaan. Server-Sent Events tidak didukung di sana. Alamat baru bisa butuh sampai semenit, kadang beberapa saat lagi sampai semua pengunjung bisa membukanya. Cloudflare juga membatasi pembuatan alamat per IP (`429`), dan semua sandbox di satu host berbagi batas itu. Domain sendiri belum ada.
- **Sesi berada di memori controller.** Restart controller memutus terminal dan SSH; shell di VM tetap hidup dan terminal menyambung lagi.
- **Tidak ada antrean.** Bila jatah atau host penuh, pembuatan ditolak; yang bangun menunggu selama halamannya terbuka. Jatah bukan cadangan, jadi job yang ramai bisa menghabiskan tempatnya.
- **`sky-sbx` hanya berbahasa Indonesia** dan tidak memperbarui dirinya sendiri kecuali dipasang lewat apt, Homebrew, atau winget. Repo apt hanya memuat versi terbaru.

## Operasional

- **Restart agent menghentikan semua VM di host itu.** Sandbox hanya ditidurkan. VM tidak diambil alih lintas restart; job yang sedang berjalan gagal. Lakukan upgrade agent saat sepi.
- **Upgrade base image** tidak memengaruhi VM yang sedang berjalan (hard link ke inode lama); VM baru memakai image baru. Image yang dilepas dari sebuah host dihapus dari disk setelah satu jam; bila control plane tidak terjangkau, penghapusan ditunda sampai tersambung lagi. Host agent butuh akses keluar ke lokasi base image (default github.com).
- **Satu controller.** Rate limit dan long-poll berada di memori satu proses. Multi-replika controller belum didukung.
- **Log konsol VM** dibatasi 16 MiB per VM dan dihapus setelah 7 hari; output job yang sebenarnya ada di GitHub.
- **Ubuntu 24.04 (kernel 6.8)** bukan host kernel yang divalidasi Firecracker. Debian 12 (6.1) disarankan untuk produksi.
- **Satu VM tidak bisa membentang di dua disk.** Label 80 GiB tidak muat di dua disk yang masing-masing tersisa 50 GiB. Hanya ext4, XFS, dan btrfs yang dikenali; ZFS belum.
- **`sky-agent disk add` belum punya kebalikan.** Untuk melepas disk: hapus centangnya di konsol, tunggu VM-nya selesai, lalu `umount` dan hapus barisnya dari `/etc/fstab`.
- **Di WSL, disk yang baru di-mount bisa tidak terlihat** sampai `sudo sky-agent restart`, karena root WSL tidak meneruskan mount ke layanan.

## Risiko keamanan tersisa

Ringkasan; detail di [security-model.md](security-model.md).

- Bug 0-day di KVM, Firecracker, atau kernel host dapat menembus isolasi. Mitigasi: update cepat.
- Egress internet publik terbuka: job bisa mengirim data keluar atau dipakai untuk penyalahgunaan atas nama IP host.
- Bandwidth VM job belum dibatasi (sandbox dibatasi 100 Mbit/s per arah), begitu juga I/O disk semua VM.
- Data scratch disk yang dihapus bisa tersisa di blok disk host sampai tertimpa (hanya terbaca root host). Enkripsi disk host disarankan.
- Izin GitHub App **Administration: write** (dibutuhkan untuk instalasi di akun pribadi) cukup luas.
- Checksum kernel guest diverifikasi lewat TLS, belum lewat tanda tangan GPG.

## Belum teruji

- `sky-agent disk add` di disk fisik: pemeriksaan isinya hanya diuji lewat unit test. VM di dua disk, melepas disk, dan disk yang tercabut sudah diuji dengan microVM sungguhan. Itu sebelum v0.11.0: satu base image untuk semua disk baru diuji dengan urutan mount yang sama seperti jailer, belum dengan microVM.
- Sandbox: host ARM64 dan reverse proxy sungguhan. Terminal, SSH, penerusan port, port HTTP lewat Cloudflare, Docker, jaringan, restart controller, tidur, bangun, agent yang mati mendadak, dan penghapusan sudah diuji dengan microVM sungguhan di WSL2.
- **Uji e2e resmi** ([test/e2e](../test/e2e/README.md)) belum tercatat, termasuk uji isolasi antar-VM dengan dua tenant bersamaan. Yang sudah terbukti adalah pemakaian nyata: job Go dan UI pada CI proyek ini, dengan Docker dan service container, berjalan di sky-runner. Hal yang masih ditandai "perlu dicek ulang" ada di [architecture.md](architecture.md).
- Belum ada catatan uji untuk Prometheus, Grafana, langkah Dokploy, dan contoh konfigurasi nginx/Caddy di docs/install.md. Integration test berjalan di CI dengan Postgres 18.
- Penempatan dengan lebih dari satu host hanya diuji dengan agent tiruan.
