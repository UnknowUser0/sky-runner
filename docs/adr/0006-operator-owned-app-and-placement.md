# ADR-0006: GitHub App milik operator dan penempatan VM oleh controller

- Status: diterima
- Tanggal: 2026-12-21

## Konteks

Instalasi v0.2.0 menuntut setiap pengguna menyiapkan GitHub App sendiri, membuat file secret lewat skrip, dan `.env` berisi belasan nilai. Tujuan berikutnya adalah layanan bersama: satu operator menjalankan sky-runner untuk banyak akun/organisasi, dan kapasitas ditambah dengan menambah host. Pull-scheduler yang ada sudah mendukung beberapa host dan beberapa VM per host, tetapi kapasitas host hanya dipercaya dari laporan agent, tidak ada cara mengosongkan host, dan host yang sibuk bisa mengambil job sebelum host yang menganggur.

## Keputusan

1. **Satu GitHub App milik operator, diisi di dashboard.** Pengguna memasangnya dan menulis `runs-on`; mereka tidak membuat App. Operator membuat App sekali di GitHub dengan menyalin Webhook URL, Callback URL, dan Webhook secret yang disediakan menu "GitHub App", lalu mengisi App ID dan private key. Keduanya (bersama webhook secret) disimpan di Postgres terenkripsi AES-256-GCM; kunci (`master_key`) ada di volume secret terpisah. Kredensial dari env/file tetap didukung untuk instalasi lama. Alur manifest GitHub ditolak: operator ingin mengisi sendiri dan melihat nilainya.
2. **Operator hanya mengisi `SKY_PUBLIC_URL`.** Nilai lain punya default di `docker-compose.yml`. Secret dibuat otomatis oleh service `secrets-init` di volume `sky_secrets` (instalasi lama memakai `SKY_SECRETS_DIR` ke folder yang ada). Tidak ada skrip secret dan tidak ada file yang diisi manual.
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
- (−) Kehilangan `master_key` membuat kredensial GitHub di database tidak terbaca (isi ulang di dashboard); backup volume secret terpisah dari dump database.
- (−) Secret lokasi berubah dari file di host (v0.2.0) ke volume Docker; instalasi lama tetap jalan lewat `SKY_SECRETS_DIR`.
