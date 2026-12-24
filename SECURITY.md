# Kebijakan keamanan

sky-runner menjalankan kode dari pihak lain (job GitHub Actions) di mesinmu, jadi laporan keamanan kami anggap prioritas.

## Melaporkan kerentanan

**Jangan buka issue publik.** Laporkan secara privat lewat GitHub: tab **Security → Report a vulnerability** di repositori ini (GitHub private vulnerability reporting).

Sertakan bila bisa:

- versi atau commit sky-runner;
- komponen (controller, agent, guest init, image, skrip);
- langkah reproduksi dan dampaknya (mis. job keluar dari VM, akses ke host, kebocoran secret, job lintas tenant);
- saran perbaikan, kalau ada.

Target kami: konfirmasi laporan dalam 3 hari kerja, penilaian awal dalam 7 hari kerja, lalu perbaikan dan advisory dikoordinasikan dengan pelapor. Ini proyek komunitas tanpa SLA berbayar; target bisa meleset, dan kami akan bilang kalau begitu.

## Cakupan

Termasuk cakupan:

- keluar dari microVM ke host, atau dari jailer;
- job mengakses VM lain, host, jaringan privat, atau metadata cloud padahal kebijakan default menolak;
- secret controller (private key GitHub App, webhook secret, password database) bocor ke VM, log, atau respons HTTP;
- JIT config sampai ke VM yang salah, atau bisa dipakai ulang;
- melewati verifikasi HMAC webhook, idempotency, kuota tenant, atau kebijakan fork PR;
- token host agent atau join token yang bisa ditebak, dipakai ulang, atau dicuri;
- celah di skrip instalasi (mis. download tanpa verifikasi).

Di luar cakupan (lihat [docs/limitations.md](docs/limitations.md) dan [docs/security-model.md](docs/security-model.md)):

- kerentanan di Firecracker, kernel Linux, Docker, atau GitHub runner itu sendiri: laporkan ke proyek masing-masing (kabari kami bila berdampak ke konfigurasi sky-runner);
- serangan yang butuh root di host atau akses ke `.env` control plane;
- job yang memakai egress internet publik sesuai desain (mis. mining); batasnya kuota dan timeout;
- risiko yang sudah didokumentasikan, mis. JIT runner bisa mengambil job lain yang cocok di tenant yang sama;
- deployment yang mematikan pengaman (mis. `allow_fork_jobs=true`, egress allowlist ke jaringan privat).

## Versi yang didukung

Sebelum rilis 1.0, hanya [rilis terbaru](https://github.com/UnknowUser0/sky-runner/releases/latest) yang menerima perbaikan keamanan.

## Untuk operator

- Ikuti [docs/operations.md](docs/operations.md) untuk upgrade dan rotasi secret.
- Jalankan `scripts/verify-isolation.sh` (di dalam job) dan `scripts/check-host-clean.sh` (di host) setelah upgrade.
