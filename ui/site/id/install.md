# Memasang server

sky-runner punya dua bagian. Control plane adalah situs web, antrean, dan databasenya. Host adalah mesin yang menjalankan VM. Keduanya boleh di satu mesin atau terpisah.

## Yang dibutuhkan

- **Untuk control plane:** server Linux x86_64 dengan Docker Engine dan Compose 2.23.1 atau lebih baru, atau server Dokploy. Tidak butuh KVM. Image rilis hanya untuk x86_64. Di Debian dan Ubuntu, skrip pemasang menambahkan Docker sendiri.
- **Untuk host:** mesin x86_64 atau ARM64 dengan KVM. Lihat [Menambah mesin](/#/docs/hosts).
- **Domain publik dengan HTTPS**, lewat reverse proxy milik Anda, misalnya Caddy, nginx, Traefik, atau Dokploy. GitHub mengirim event ke alamat ini.

## 1. Jalankan control plane

Control plane terdiri dari controller, database Postgres, dan cache Redis yang dijalankan Docker Compose. Pilih salah satu dari tiga cara di bawah. Hasilnya sama, dan semuanya mengunduh image jadi, jadi tidak ada yang dikompilasi di server Anda.

### Dengan skrip pemasang (Debian dan Ubuntu)

```bash
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
cp .env.example .env && nano .env
sudo ./scripts/install-controller.sh
```

Di `.env`, isi `SKY_PUBLIC_URL` dengan alamat yang akan dibuka orang, misalnya `https://runner.contoh.com`. Skrip memasang Docker bila belum ada, mengisi `POSTGRES_PASSWORD` acak bila Anda mengosongkannya, lalu menjalankan semuanya.

### Dengan Docker Compose

Pakai cara ini di distro lain, atau bila Docker Anda kelola sendiri. Cukup dua berkas dari rilis:

```bash
sudo mkdir -p /opt/sky-runner && cd /opt/sky-runner
V=0.13.1
sudo curl -fsSLo docker-compose.yml "https://raw.githubusercontent.com/UnknowUser0/sky-runner/v$V/docker-compose.yml"
sudo curl -fsSLo .env "https://raw.githubusercontent.com/UnknowUser0/sky-runner/v$V/.env.example"
sudo chmod 600 .env
sudo sed -i "s|^SKY_PUBLIC_URL=.*|SKY_PUBLIC_URL=https://runner.contoh.com|" .env
sudo sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" .env
sudo docker compose config -q
sudo docker compose pull
sudo docker compose up -d --wait
curl -fsS http://127.0.0.1:8080/healthz
```

`docker compose config -q` tidak menampilkan apa pun bila `.env` sudah lengkap. Baris terakhir menampilkan `ok` begitu controller berjalan. Jalankan perintah `docker compose` berikutnya dari folder yang sama.

### Di Dokploy

1. Buat service **Compose** dari repo Git `https://github.com/UnknowUser0/sky-runner.git`, dengan Compose path `./docker-compose.yml`.
2. Di **Environment**, isi `SKY_PUBLIC_URL` dan `POSTGRES_PASSWORD`.
3. Di **Domains**, tambahkan domain Anda ke service `controller` port `8080` dengan HTTPS.
4. Tekan **Deploy**. Sertifikat diurus Dokploy, jadi langkah 2 di bawah bisa dilewati.

Cara ini belum dicoba di server Dokploy sungguhan.

**Simpan salinan `.env` di tempat aman.** Password database juga mengenkripsi kredensial GitHub App, jadi jangan menggantinya nanti tanpa mengisi `SKY_MASTER_KEY` dengan nilai lama.

## 2. Atur reverse proxy

Control plane mendengarkan di `127.0.0.1:8080` lewat HTTP biasa. HTTPS diurus proxy Anda. Proxy butuh batas waktu baca minimal 45 detik, dukungan WebSocket, serta header `X-Forwarded-For` dan `X-Forwarded-Proto`.

Caddy mengurus semuanya sendiri, termasuk sertifikat:

```caddyfile
runner.contoh.com {
	request_body {
		max_size 1MB
	}
	reverse_proxy 127.0.0.1:8080
}
```

nginx:

```nginx
map $http_upgrade $sky_connection { default upgrade; '' ''; }
server {
    listen 443 ssl;
    http2 on;
    server_name runner.contoh.com;
    ssl_certificate     /etc/letsencrypt/live/runner.contoh.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/runner.contoh.com/privkey.pem;

    client_max_body_size 1m;
    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 60s;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $sky_connection;
    }
}
```

Bila domainnya lewat proxy Cloudflare, pilih mode SSL/TLS **Full (strict)**. Mode Flexible membuat pengalihan yang tidak berhenti.

## 3. Buat akun admin

Buka alamat Anda di browser. Kunjungan pertama meminta Anda membuat akun super admin.

**Lakukan segera.** Selama belum ada akun, siapa pun yang mencapai alamat itu bisa membuatnya. Bila belum sempat, batasi dulu aksesnya di proxy.

## 4. Hubungkan GitHub App

Satu GitHub App melayani semua akun yang memasangnya. Di dashboard, buka **Pengaturan**, lalu **GitHub App**. Halaman itu menampilkan semua nilai yang perlu disalin.

1. Di GitHub, buka **Settings → Developer settings → GitHub Apps → New GitHub App**.
2. Salin homepage URL, callback URL, webhook URL, dan webhook secret dari dashboard. Centang **Request user authorization (OAuth) during installation**.
3. Atur izin seperti di bawah. Biarkan yang lain *No access*.
4. Di **Subscribe to events**, centang **Workflow job** saja.
5. Pilih **Any account** bila orang lain akan memakai runner Anda. Bila tidak, pilih **Only on this account**.
6. Buat App-nya, catat **App ID**, dan buat private key.
7. Kembali ke dashboard, isi App ID, tempel isi berkas `.pem`, lalu tekan **Simpan dan hubungkan**. Hapus berkasnya setelah itu.

| Izin | Akses | Gunanya |
|---|---|---|
| Repository: Actions | Read-only | Memeriksa fork, serta menampilkan langkah dan log |
| Repository: Administration | Read and write | Mendaftarkan runner di akun pribadi |
| Repository: Metadata | Read-only | Wajib untuk semua App |
| Organization: Self-hosted runners | Read and write | Mendaftarkan runner di organisasi |

Supaya pengguna bisa mengaitkan akun GitHub-nya, buat juga **client secret** di GitHub dan isikan bersama client ID di dashboard.

## 5. Tambah host

Buka **Host**, tekan **Tambah host**, lalu jalankan perintahnya di mesin ber-KVM Anda. Setelah itu pilih image yang boleh dijalankan host. Selengkapnya di [Menambah mesin](/#/docs/hosts).

## 6. Jalankan job

Pasang GitHub App di akun atau organisasi Anda lewat tautan di dashboard, lalu tulis `runs-on: sky-runner-medium` di workflow. Contoh lengkapnya ada di [Mulai](/#/docs/start).

**Repo publik di organisasi:** grup runner *Default* milik GitHub tidak melayani repo publik. Bila job-nya terus mengantre, izinkan repo publik di **Organization settings → Actions → Runner groups**.

## Menjalankan host di dalam VM

Mesin di bawahnya harus meneruskan fitur virtualisasi, dan job berjalan lebih lambat daripada di mesin fisik.

- **Proxmox:** pilih tipe prosesor **host** untuk VM itu, lalu matikan dan nyalakan lagi. Container Proxmox (CT) tidak bisa.
- **VMware:** saat VM mati, centang **Expose hardware assisted virtualization to the guest OS**.
- **Hyper-V:** saat VM mati, jalankan `Set-VMProcessor -VMName <nama> -ExposeVirtualizationExtensions $true`.
- **Cloud:** server dedicated atau bare metal paling aman. Kebanyakan paket VPS kecil tidak menyediakan KVM.

### WSL2

WSL2 cukup untuk uji coba. Isi `systemd=true` di bagian `[boot]` pada `/etc/wsl.conf`. Di Windows 11, tambahkan ini ke `%UserProfile%\.wslconfig` supaya WSL tidak berhenti saat terminal ditutup:

```ini
[general]
instanceIdleTimeout=-1

[wsl2]
nestedVirtualization=true
vmIdleTimeout=-1
```

Jalankan `wsl --shutdown`, buka WSL lagi, lalu tambahkan host-nya.

## Pengaturan di .env

Yang wajib hanya `SKY_PUBLIC_URL` dan `POSTGRES_PASSWORD`. Setelah mengubah `.env`, jalankan `docker compose up -d` (di Dokploy, tekan **Deploy**).

| Pengaturan | Bawaan | Gunanya |
|---|---|---|
| `SKY_PUBLIC_URL` | (wajib) | Alamat https yang dibuka orang, tanpa path |
| `POSTGRES_PASSWORD` | (wajib) | Password database. Juga mengenkripsi kredensial GitHub App bila `SKY_MASTER_KEY` kosong |
| `SKY_VERSION` | rilis terbaru | Rilis control plane yang dijalankan |
| `SKY_HTTP_BIND`, `SKY_HTTP_PORT` | `127.0.0.1`, `8080` | Tempat controller mendengarkan di server |
| `SKY_MASTER_KEY` | password database | Isi dengan password lama bila Anda mengganti `POSTGRES_PASSWORD` |
| `SKY_REDIS_URL` | Redis bawaan | Server Redis lain, atau kosong untuk berjalan tanpa Redis |
| `SKY_TRUSTED_PROXIES` | jaringan lokal dan privat | Proxy mana yang boleh memberi tahu alamat IP pengunjung |
| `SKY_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, atau `error` |
| `SKY_SMTP_*` | mati | Mengirim undangan lewat email |
| `SKY_S3_*` | mati | Mencadangkan sandbox ke Cloudflare R2, AWS S3, atau MinIO |
| `GRAFANA_ADMIN_*` | `admin` | Login Grafana, hanya dengan `docker compose --profile monitoring up -d` |

`SKY_MASTER_KEY`, `SKY_TRUSTED_PROXIES`, dan `SKY_LOG_LEVEL` berlaku dengan `docker-compose.yml` dari v0.11.0 ke atas.

## Undangan lewat email

Tanpa server email, dashboard menampilkan tautan undangan untuk Anda kirim sendiri. Supaya terkirim lewat email, isi baris `SKY_SMTP_*` di `.env`, lalu jalankan `docker compose up -d`.

## Cadangan dan pembaruan

Cadangkan dua hal dan simpan terpisah: database dan `.env`. Tanpa `.env`, kredensial GitHub App di dalam cadangan tidak bisa dibaca.

```bash
docker compose exec -T postgres pg_dump -U skyrunner -Fc skyrunner > sky-runner.dump
```

Untuk memperbarui, baca catatan rilisnya, buat cadangan, lalu ambil versi baru. Ganti `X.Y.Z` dengan nomornya, dan isi `SKY_VERSION` di `.env` dengan nomor yang sama sebelum menjalankan baris terakhir:

```bash
git fetch --tags && git checkout vX.Y.Z
sudo ./scripts/install-controller.sh
```

Bila Anda memasang dengan Docker Compose, unduh lagi `docker-compose.yml` rilis itu seperti di langkah 1, biarkan `.env` Anda, lalu jalankan:

```bash
sudo docker compose pull && sudo docker compose up -d --wait --remove-orphans
```

Di Dokploy, ubah `SKY_VERSION` di **Environment**, lalu tekan **Deploy**.

Setelah itu tekan **Upgrade agent** di tiap host yang ditandai lama.

## Bila ada masalah

| Yang terlihat | Yang bisa dilakukan |
|---|---|
| `docker compose` menulis `required variable ... is missing a value` | Isi pengaturan itu di `.env`, dan jalankan perintahnya dari folder yang berisi `.env`. |
| `docker compose pull` menulis `no matching manifest` | Image rilis hanya berjalan di x86_64. Pakai server x86_64. |
| Situs tidak terbuka, atau GitHub melaporkan `502` | Jalankan `curl http://127.0.0.1:8080/healthz` di server. Bila berhasil, periksa proxy Anda. |
| GitHub melaporkan `401` untuk webhook | Salin ulang webhook secret dari dashboard ke GitHub. |
| GitHub melaporkan `503` untuk webhook | GitHub App belum terhubung. Selesaikan langkah 4. |
| Login ditolak karena origin | `SKY_PUBLIC_URL` harus sama dengan alamat di browser Anda. |
| Host baru tidak pernah online | Jalankan `journalctl -u sky-agent -f` di mesin itu. |
| Host online tetapi tidak menerima job | Pilih image di halamannya dan tunggu unduhannya selesai. |
| Job terus mengantre | Periksa label, limit, dan alasan di halaman job. |
