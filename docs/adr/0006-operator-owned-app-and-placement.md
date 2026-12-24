# ADR-0006: GitHub App milik operator dan penempatan VM oleh controller

- Status: diterima
- Tanggal: 2026-12-21
- Berubah sejak itu: label runner diatur di konsol tanpa membangun image, dan rilis baru dicek tiap menit (tiap lima menit tanpa instalasi GitHub App).

## Konteks

Instalasi v0.2.0 menuntut setiap pengguna menyiapkan GitHub App sendiri, membuat file secret lewat skrip, dan `.env` berisi belasan nilai. Tujuan berikutnya adalah layanan bersama: satu operator menjalankan sky-runner untuk banyak akun/organisasi, dan kapasitas ditambah dengan menambah host. Pull-scheduler yang ada sudah mendukung beberapa host dan beberapa VM per host, tetapi kapasitas host hanya dipercaya dari laporan agent, tidak ada cara mengosongkan host, dan host yang sibuk bisa mengambil job sebelum host yang menganggur.

## Keputusan

1. **Satu GitHub App milik operator, diisi di dashboard.** Pengguna memasangnya dan menulis `runs-on`; mereka tidak membuat App. Operator membuat App sekali di GitHub dengan menyalin Webhook URL, Callback URL, dan Webhook secret yang disediakan menu "GitHub App", lalu mengisi App ID dan private key. Semuanya disimpan di Postgres terenkripsi AES-256-GCM dengan kunci turunan `SKY_MASTER_KEY` (default: `POSTGRES_PASSWORD`, yang tidak ikut dump database). Tidak ada `GITHUB_APP_ID` atau file secret di environment. Alur manifest GitHub ditolak: operator ingin mengisi sendiri dan melihat nilainya.
2. **Konfigurasi infrastruktur hanya di `.env`, tanpa path host.** Wajib: `SKY_PUBLIC_URL` dan `POSTGRES_PASSWORD`. Alamat API GitHub, versi API, interval cek rilis (1 jam), dan sumber base image ditetapkan di kode. Compose hanya memakai volume Docker bernama; konfigurasi Prometheus/Grafana ditanam lewat `configs.content` dan label runner ditanam di image, supaya jalan di Dokploy tanpa mengatur path di mesin host. Tidak ada service `secrets-init` dan tidak ada `docker-compose.build.yml` (build lokal: `docker build`, lalu `SKY_IMAGE`).
2a. **Akun super admin dibuat di browser.** Saat tabel `users` kosong, UI mengarahkan ke halaman setup. Setelah ada satu akun, setup ditutup. Login memakai sesi server (hash token di Postgres, 7 hari), password PBKDF2. Dashboard adalah SPA Svelte (Bun + Vite) yang di-embed ke binary controller dan memanggil API JSON `/api/v1`; CLI tetap ada dan tidak berubah. Reset password lewat CLI (`users set-password`).
3. **Controller menempatkan VM.** `Store.Claim` menghitung kapasitas bebas dari VM yang belum `destroyed` (tidak percaya laporan agent semata), mengunci baris host, menolak host `draining`, dan menahan request baru 3 detik bagi host yang lebih sibuk bila ada host lain yang hidup, `active`, dan muat. Tidak ada batas satu VM per host: selama vCPU, RAM, dan disk cukup (dan `SKY_MAX_VMS` di agent), beberapa VM berjalan bersamaan.
4. **Drain.** `sky hosts drain|undrain` mengatur status `draining` yang tidak ditimpa heartbeat.
5. **Image-builder dihapus dari Compose.** Base image dibangun CI rilis dan diunduh agent (sudah begitu sejak v0.2.0; sisa service Compose dibuang).

## Alternatif yang ditolak

- **Controller mendorong job ke host terpilih (push).** Butuh koneksi masuk ke host (NAT/firewall), daftar kapasitas yang bisa basi, dan penanganan host yang mati. Pull dengan penolakan sementara memberi hasil serupa tanpa itu.
- **Scheduler dengan skor global (bin-packing).** Lebih rapi tetapi butuh state tambahan dan satu titik keputusan; selisih manfaatnya belum terbukti untuk skala puluhan host.
- **Host milik tenant (BYO).** Butuh token host yang dibatasi ke tenant dan filter claim per tenant. Belum dikerjakan; dicatat di docs/limitations.md.

## Konsekuensi

- (+) Pengguna baru tidak menyentuh server; operator memasang sekali.
- (+) Host baru langsung terpakai; host lengang dapat job lebih dulu; host bisa dikosongkan untuk pemeliharaan.
- (−) Satu GitHub App berarti batas rate API GitHub dipakai bersama semua tenant. Dipantau lewat metrics; belum ada pemisahan.
- (−) Penundaan 3 detik pada request baru saat ada host lain yang lebih lengang. Tidak berlaku bila tidak ada host lain yang layak.
- (−) Siapa pun yang mencapai control plane lebih dulu bisa membuat akun super admin. Tanpa kode undangan karena instalasi harus cukup `SKY_PUBLIC_URL`; dimitigasi dengan dokumentasi (buat akun segera) dan tidak ada data sensitif sebelum App dihubungkan.
- (−) Kehilangan `.env` (password database / `SKY_MASTER_KEY`) membuat kredensial GitHub di database tidak terbaca (isi ulang di dashboard); back up `.env` terpisah dari dump database. Mengganti `POSTGRES_PASSWORD` tanpa mengisi `SKY_MASTER_KEY` lama berakibat sama.
- (−) Password database kini environment variable (terlihat lewat `docker inspect` oleh pengguna Docker di host, yang sudah root-equivalent), bukan file mode 0400. Label runner tidak bisa diubah tanpa membangun image.
