# ADR-0005: Reverse proxy dan TLS tidak dibawa sky-runner

- Status: diterima
- Tanggal: 2026-12-21

## Konteks

Sampai v0.1.0, `docker-compose.yml` membawa Caddy untuk TLS otomatis (port 80/443) di depan controller. Operator yang sudah punya reverse proxy (nginx, Traefik) atau platform seperti Dokploy harus mematikan atau mengakali Caddy, karena port 80/443 bentrok dan Dokploy sudah menyediakan Traefik dengan sertifikat sendiri.

## Keputusan

Compose hanya berisi controller dan Postgres. Controller mendengar HTTP di `:8080`, dipublikasikan ke `127.0.0.1` secara default, dan operator meneruskan domain ber-TLS ke sana dengan proxy pilihannya. Fungsi yang dulu ada di Caddy pindah ke controller:

| Dulu di Caddy | Sekarang |
|---|---|
| TLS dan sertifikat | Reverse proxy milik operator |
| Memblokir `/metrics` dari luar | `/metrics` di listener terpisah `:9100` yang tidak dipublikasikan |
| Batas body 1 MB | `http.MaxBytesReader` di controller (sudah ada), plus anjuran di proxy |
| Rate limit dasar | Rate limit per IP di controller; `X-Forwarded-For` hanya dipercaya dari CIDR `SKY_TRUSTED_PROXIES` (default loopback + jaringan privat) |
| Domain untuk perintah pemasangan agent | `SKY_PUBLIC_URL` |

## Konsekuensi

- Satu komponen lebih sedikit untuk dipin dan di-upgrade; cocok dengan Dokploy dan proxy yang sudah ada.
- Operator wajib menyediakan TLS. `install-controller.sh` menolak `SKY_PUBLIC_URL` yang bukan https, dan installer agent menolak controller `http://` kecuali untuk uji lokal (`--allow-http`).
- Konfigurasi proxy yang salah (Host diganti, header forwarding hilang) bisa membuat cek Origin konsol menolak login atau rate limit menghitung semua klien sebagai satu IP. Dokumentasi memberi contoh nginx dan Caddy, dan `SKY_PUBLIC_URL` dipakai sebagai cadangan untuk cek Origin.
- Upgrade dari v0.1.0: `install-controller.sh` menjalankan `docker compose up --remove-orphans` sehingga container Caddy lama dihapus; proxy baru harus dipasang supaya webhook tidak terputus.
