# Instalasi sky-runner

Status: sesuai v0.13.1. Laporkan langkah yang tidak cocok lewat issue. Yang belum teruji ada di [limitations.md](limitations.md#belum-teruji).

## 0. Garis besar

Seluruh pengaturan dilakukan di browser; di server hanya ada dua langkah (jalankan Compose dan isi satu nilai):

1. **Server**: jalankan control plane dengan Docker Compose. Nilai yang wajib hanya `SKY_PUBLIC_URL` (alamat yang kamu buka di browser) dan `POSTGRES_PASSWORD` (skrip pemasang mengisinya acak).
2. **Browser, pertama kali**: buka `SKY_PUBLIC_URL`. Database masih kosong, jadi kamu diarahkan ke halaman **Buat akun super admin**, lalu masuk ke dashboard.
3. **Browser, menu Pengaturan, Aplikasi**: buat GitHub App di GitHub dengan menyalin Webhook URL, Callback URL, dan Webhook secret yang sudah disediakan, lalu tempel App ID dan private key. Tersimpan terenkripsi di database (§4).
4. **Tambah host** (mesin ber-KVM): satu perintah dari **Mesin → Host → Tambah host** (§5b), lalu pilih image yang boleh dijalankan. Tambah host sebanyak yang dibutuhkan (§5d).
5. **Pengguna** memasang GitHub App itu di akun/organisasinya dan menulis `runs-on: sky-runner-medium`.

Tidak ada file secret yang diisi manual, tidak ada skrip secret, dan tidak ada CLI yang wajib dipakai. CLI (`sky ...`) tetap tersedia untuk otomasi dan pemeriksaan cepat ([operations.md](operations.md)).

## 1. Prasyarat

- Mesin x86_64 atau aarch64 **bare metal**, atau VM dengan **nested virtualization aktif** (§6).
- **Bukan** container sistem: LXC, LXD, Proxmox CT, OpenVZ, Docker. `preflight.sh` menolaknya.
- **WSL2** bisa dipakai untuk uji coba atau kapasitas tambahan, dengan batasan di §6.6.
- Host agent: Debian 12 (disarankan, host kernel 6.1 divalidasi Firecracker) atau Ubuntu 24.04 LTS (best effort). OS lain, misalnya Debian 13, mendapat WARN di preflight dan berstatus best effort.
- Control plane: mesin **x86_64** dengan Docker Engine + Compose plugin 2.23.1 atau lebih baru (dipasang otomatis oleh `install-controller.sh` di Debian/Ubuntu), atau server Dokploy (§5c). Tidak butuh KVM. Image controller rilis hanya `linux/amd64`; di server ARM64 bangun image sendiri (`SKY_IMAGE`, §5e). Sisakan sekitar 1 GiB RAM untuk controller, Postgres, dan Redis.
- Host agent: systemd, nftables, iproute2, e2fsprogs (dipasang otomatis oleh skrip pemasang agent). Tidak butuh Docker.
- Koneksi keluar: control plane ke `api.github.com` dan `ghcr.io`; host agent ke control plane dan `github.com` (Firecracker dan base image diunduh dari rilis GitHub).
- Domain publik dengan **reverse proxy ber-TLS milikmu** (nginx, Caddy, Traefik, atau Dokploy) yang meneruskan ke controller. sky-runner tidak lagi membawa reverse proxy sendiri (ADR-0005).

## 2. Cek mesin

```bash
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
sudo ./scripts/preflight.sh --role controller   # mesin control plane
sudo ./scripts/preflight.sh --role agent        # mesin agent (skrip pemasang agent juga menjalankannya)
```

Semua item harus `PASS` atau `WARN`. Arti WARN yang umum:

| WARN | Arti |
|---|---|
| kernel di luar daftar validasi Firecracker | Ubuntu 24.04 (6.8). Biasanya berjalan; laporkan bila ada masalah boot VM |
| berjalan di VM dengan nested virtualization | Didukung, tetapi lebih lambat (§6.4) |
| RAM < 16 GiB / disk < 100 GiB | Kapasitas kecil: hanya sedikit VM paralel |

## 3. Domain, TLS, dan reverse proxy

Controller berbicara HTTP biasa di port 8080. TLS, sertifikat, dan domain diurus reverse proxy milikmu:

- **Proxy di host yang sama** (nginx, Caddy terpasang di host): teruskan ke `http://127.0.0.1:8080`. Port ini hanya dibuka di 127.0.0.1 (`SKY_HTTP_BIND`, `SKY_HTTP_PORT` di `.env`).
- **Proxy di jaringan Docker** (Dokploy/Traefik, nginx-proxy): teruskan ke service `controller` port `8080`.

Isi `SKY_PUBLIC_URL` dengan alamat https yang dipakai dari luar, misalnya `https://runner.contoh.com`. Alamat ini dipakai untuk perintah pemasangan agent dan pemeriksaan Origin di konsol web.

Yang harus diatur di proxy:

| Kebutuhan | Kenapa |
|---|---|
| TLS (https) | Webhook GitHub, token host agent, dan password konsol lewat koneksi ini |
| Batas body request 1 MB | Payload webhook jauh di bawah itu; menutup DoS body besar. Controller juga membatasi sendiri |
| Timeout baca minimal 45 detik | Agent memakai long-poll sampai 25 detik; koneksi sandbox yang diam dijaga ping tiap 30 detik |
| WebSocket | Dipakai sandbox: terminal browser, `sky-sbx`, dan jalur agent ke controller. Caddy, Traefik, dan Dokploy sudah meneruskannya; nginx butuh tiga baris di bawah |
| Header `X-Forwarded-For` dan `X-Forwarded-Proto` | Rate limit per IP dan cookie `Secure`. Header ini dipercaya hanya dari jaringan privat dan loopback (`SKY_TRUSTED_PROXIES`) |

`/metrics` tidak ada di port 8080; ia ada di port 9100 yang tidak dipublikasikan, jadi tidak ikut terekspos lewat proxy. `/healthz` dan `/readyz` aman untuk health check proxy.

**nginx** (`/etc/nginx/sites-available/sky-runner`, sertifikat misalnya dari certbot):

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
        # WebSocket (sandbox)
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $sky_connection;
    }
}
```

**Caddy** (`/etc/caddy/Caddyfile`, sertifikat otomatis):

```caddyfile
runner.contoh.com {
	request_body {
		max_size 1MB
	}
	reverse_proxy 127.0.0.1:8080
}
```

Kalau domain lewat Cloudflare dengan proxy (awan oranye), set SSL/TLS mode ke **Full (strict)**. Mode Flexible membuat redirect loop.

## 4. Menghubungkan GitHub App (dari dashboard)

Satu GitHub App melayani semua akun/organisasi tempat ia dipasang; setiap instalasi menjadi satu tenant. Halaman **GitHub App** di dashboard memandu langkahnya dan menampilkan semua nilai yang perlu disalin, jadi kamu tidak perlu membuka file apa pun di server.

### 4.1 Buat App di GitHub

Buka halaman **GitHub App** di dashboard, lalu klik tautan **New GitHub App**:

- Akun pribadi: **Settings → Developer settings → GitHub Apps → New GitHub App**.
- Organisasi: **Organization settings → Developer settings → GitHub Apps → New GitHub App**.

Isi dengan nilai dari dashboard (tombol **Salin** di tiap kolom):

| Field di GitHub | Nilai |
|---|---|
| GitHub App name | bebas, mis. `SkyXRunner` (muncul di URL publik App) |
| Homepage URL | disalin dari dashboard (= `SKY_PUBLIC_URL`) |
| Callback URL / Redirect URI | disalin dari dashboard. Dipakai untuk masuk dengan GitHub dan pengaitan akun. Centang **Request user authorization (OAuth) during installation**; biarkan **Enable Device Flow** dan **Expire user authorization tokens** tidak dicentang |
| Webhook → Active | dicentang |
| Webhook URL | disalin dari dashboard (`.../webhook`) |
| Webhook secret | disalin dari dashboard (dibuat otomatis oleh controller) |
| SSL verification | Enable |

**Permissions** (selain ini biarkan *No access*):

| Permission | Akses | Kenapa |
|---|---|---|
| Repository → Actions | Read-only | Membaca workflow run untuk kebijakan fork, dan menampilkan langkah serta log job di konsol |
| Repository → Administration | Read and write | JIT runner level repo; perlu bila dipasang di akun pribadi |
| Repository → Metadata | Read-only | Wajib untuk semua App |
| Organization → Self-hosted runners | Read and write | JIT runner level organisasi |

**Subscribe to events**: centang **Workflow job** saja. Event `installation` (App dihapus/ditangguhkan) dikirim GitHub ke semua App tanpa perlu dicentang.

> Perlu dicek ulang: izin persis yang membuat kotak **Workflow job** muncul. Kalau kotak itu tidak tampil setelah izin di atas dipilih, pilih izin yang disebut di halaman tersebut, lalu laporkan supaya dokumen ini diperbaiki.

**Where can this GitHub App be installed?** pilih *Any account* bila layanan dipakai akun/organisasi lain atau pendaftaran dibuka (§4.3), atau *Only on this account* bila hanya untuk dirimu sendiri (bisa diubah kapan saja).

Klik **Create GitHub App**.

### 4.2 Hubungkan ke controller

Di halaman App yang baru dibuat: catat **App ID** (angka di bagian atas, bukan Client ID), lalu **Private keys → Generate a private key** (browser mengunduh `.pem`). Kembali ke dashboard, isi **App ID** dan tempel isi file `.pem`, lalu klik **Simpan dan hubungkan**.

Controller memeriksa pasangan App ID + private key ke GitHub (`GET /app`) sebelum menyimpan. Bila salah, pesan error tampil di halaman dan tidak ada yang tersimpan. Private key dan webhook secret disimpan **terenkripsi** (AES-256-GCM) di Postgres; kuncinya diturunkan dari `SKY_MASTER_KEY`, atau dari `POSTGRES_PASSWORD` bila itu kosong, jadi dump database saja tidak cukup untuk membacanya. Hapus file `.pem` hasil unduhan setelah ini (`shred -u`).

Mengganti kunci (rotasi) atau App: kembali ke halaman yang sama dan isi ulang.

Kredensial GitHub App hanya hidup di database; tidak ada `GITHUB_APP_ID` atau file secret di compose/`.env`.

Uji webhook: di halaman App di GitHub → **Advanced → Recent Deliveries**, kirim ulang event `ping`. Respon harus `200`. `401` berarti webhook secret di GitHub berbeda dengan yang ditampilkan dashboard; `503` berarti App belum dihubungkan (§4.2).

### 4.3 Pasang App (pengguna)

Setelah terhubung, dashboard menampilkan tautan instalasi (`https://github.com/apps/<nama-app>/installations/new`). Bagikan ke pengguna: pilih akun/organisasi → *All repositories* atau repo tertentu → **Install**. Setelah terpasang, workflow cukup memakai `runs-on: sky-runner-medium`. Setiap instalasi otomatis menjadi tenant dengan limit global (ubah di dashboard **Limit** atau per tenant di **Tenant**).

#### Pengaitan akun GitHub pengguna

Pengguna masuk dengan email dan password (dibuat admin atau lewat undangan, lihat bawah), lalu mengaitkan akun GitHub-nya dari workspace mereka. Agar pengguna bisa memilih repo sendiri, GitHub App perlu kredensial OAuth. Di halaman App di GitHub: centang **Request user authorization (OAuth) during installation** dan isi **Callback URL** dengan `<SKY_PUBLIC_URL>/auth/github/callback` (nilainya ditampilkan di dashboard, Pengaturan, Aplikasi). Lalu buat **Client secret**, dan isi **Client ID** serta secret-nya di dashboard. Setelah itu pengguna melihat tombol *Kaitkan GitHub* di workspace mereka. Pengguna hanya melihat workspace user (akun/organisasi miliknya, pilihan repo, pemakaian, job); semua pengaturan tetap milik admin. Token GitHub pengguna hanya dipakai saat masuk atau pengaitan dan tidak disimpan.

#### GitLab dan Gitea

Di **Pengaturan → Aplikasi**, buka tab GitLab atau Gitea. Buat aplikasi OAuth di platform itu dengan Redirect URI yang ditampilkan (`<SKY_PUBLIC_URL>/auth/gitlab/callback` atau `/auth/gitea/callback`), lalu isi alamat server, Client ID, dan secret-nya. Di GitLab centang *Confidential* dan scope `api`; di Gitea centang *Confidential Client*. Pengguna lalu mengaitkan akunnya dan mengaktifkan repo sendiri; webhook dipasang otomatis. Berbeda dengan GitHub, token pengguna disimpan terenkripsi karena dipakai untuk mendaftarkan runner ([ADR-0008](adr/0008-gitlab-gitea-login.md)).

#### Pendaftaran terbuka atau lewat undangan

Setelah Client ID dan secret minimal satu platform terisi, admin memilih siapa yang boleh membuat akun baru di **Akses → Pengguna**, bagian Pendaftaran:

- **Tertutup** (bawaan): akun baru hanya lewat undangan atau dibuat admin. Tombol masuk GitHub, GitLab, dan Gitea disembunyikan, kecuali masih ada akun aktif tanpa password yang hanya bisa masuk lewat platform itu.
- **Terbuka**: halaman masuk menampilkan tombol untuk tiap platform yang dihubungkan, dan siapa saja yang masuk lewat sana langsung mendapat akun pengguna dan bisa memakai runner. App harus bisa dipasang di *Any account*. Periksa dulu halaman **Limit**, karena orang yang tidak dikenal ikut memakai host Anda.

Menutup pendaftaran tidak menghapus akun yang sudah dibuat; nonaktifkan akunnya di halaman yang sama. Akun admin selalu masuk dengan email dan password.

#### Yang terlihat tanpa masuk dan oleh semua pengguna

Alamat utama (`/`) adalah halaman publik. Halaman masuk dan dashboard ada di `/dashboard`; tautan lama seperti `/#/jobs/…` dan undangan yang sudah terkirim dialihkan ke sana.

- **Kapasitas** (`/#/capacity`, tanpa masuk): datacenter 3D yang bisa dijelajahi. Tiap host tampil sebagai satu server 2U di dalam rak, dengan keadaannya (running, idle, atau mati), jumlah VM, serta pemakaian CPU dan RAM-nya. Jumlah host terlihat, tetapi nama, alamat, dan ID-nya tidak pernah dikirim. Angka gabungan vCPU, RAM, dan disk ada di `/#/capacity?view=angka`, yang juga tampil otomatis bila browser tidak mendukung WebGL.
- **Runner aktif** (halaman utama `/`, tanpa masuk): semua runner yang sedang hidup, termasuk nama repo publik, workflow, dan job-nya. Untuk repo privat hanya nama akun GitHub pemilik, status, dan lamanya.
- **Log job** (wajib masuk): repo publik untuk semua pengguna; repo privat hanya untuk pemiliknya, atau anggota organisasi yang punya akses ke repo itu di GitHub. Admin konsol tidak dikecualikan. GitHub baru memberi isi log setelah job selesai; sebelum itu hanya langkahnya yang tampil.

#### Email undangan (SMTP, opsional)

Admin menambah pengguna dengan mengetik emailnya (Pengguna, *Undang lewat email*): penerima mendapat email berisi tombol ke halaman pembuatan akun dan hanya perlu memilih password. Isi di `.env`:

```
SKY_SMTP_HOST=smtp.contoh.com
SKY_SMTP_PORT=587          # 587 = STARTTLS, 465 = TLS langsung
SKY_SMTP_USER=...
SKY_SMTP_PASSWORD=...
SKY_SMTP_FROM="sky-runner <noreply@contoh.com>"
```

Tanpa SMTP, konsol menampilkan tautan undangan untuk disalin dan dikirim sendiri. Tautan berlaku 7 hari dan sekali pakai. Admin juga bisa langsung *Buat akun* dengan password awal. Password wajib minimal 8 karakter dengan huruf kecil, huruf kapital, angka, dan simbol.

#### Cadangan sandbox (R2 atau S3, opsional)

Tanpa ini, disk sandbox hanya ada di satu host dan hilang bila host itu rusak. Dengan ini, disknya diunggah ke bucket setiap kali sandbox tidur, dan host lain bisa melanjutkannya. Yang diperlukan satu bucket dan satu kunci API:

1. Buat bucket privat, misalnya di Cloudflare R2.
2. Buat kunci API dengan izin baca dan tulis objek, dibatasi ke bucket itu saja.
3. Isi di `.env`, lalu `docker compose up -d`:

```
SKY_S3_ENDPOINT=https://<ID akun>.r2.cloudflarestorage.com   # tanpa nama bucket
SKY_S3_BUCKET=sky-sandbox
SKY_S3_REGION=auto            # AWS S3: region bucket, mis. ap-southeast-1
SKY_S3_ACCESS_KEY=...
SKY_S3_SECRET_KEY=...
```

Log controller menulis `cadangan sandbox aktif` bila bucket bisa dibaca, atau sebabnya bila tidak. Kunci tetap di controller; host hanya menerima alamat sementara untuk sandbox-nya sendiri, tetapi harus bisa menjangkau alamat S3 itu. Mencadangkan dan memulihkan butuh agent v0.11.0. Jangan pasang aturan penghapusan otomatis di bucket: cadangan yang sudah tidak dipakai dihapus controller.

Untuk **organisasi dengan repo publik**: runner group *Default* secara bawaan tidak mengizinkan repo publik. Kalau job dari repo publik tetap `queued` walau VM sudah siap, buka **Organization settings → Actions → Runner groups → Default** dan izinkan repo publik, atau buat runner group khusus dan isi `runner_group_id` tenant itu.

## 5. Jalankan control plane (Docker Compose, tanpa KVM)

Control plane (controller, Postgres, dan Redis) berjalan di Docker Compose dan **tidak butuh KVM**. Ia bisa di VPS biasa, terpisah dari mesin agent. Ada tiga cara memasangnya, dan hasilnya sama:

| Cara | Cocok untuk |
|---|---|
| Skrip `install-controller.sh` (bagian ini) | Debian/Ubuntu. Skrip juga memasang Docker dan mengisi password database acak |
| Docker Compose langsung (§5a) | Distro lain, atau Docker yang sudah kamu kelola sendiri |
| Dokploy (§5c) | Server Dokploy. Domain dan TLS diurus Traefik milik Dokploy |

Dengan skrip:

```bash
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
cp .env.example .env && nano .env     # SKY_PUBLIC_URL=https://runner.contoh.com (POSTGRES_PASSWORD boleh kosong)
sudo ./scripts/install-controller.sh
```

`install-controller.sh` melakukan, dan aman dijalankan ulang:

1. memasang Docker Engine + Compose plugin dari repo apt resmi Docker bila belum ada (Debian/Ubuntu; distro lain: pasang manual dulu);
2. memeriksa `.env` (berhenti bila `SKY_PUBLIC_URL` kosong; wajib `https://`, kecuali `http://localhost...` untuk mencoba lokal);
3. preflight `--role controller` (Docker dan port `SKY_HTTP_PORT` bebas);
4. menarik image controller (versi `SKY_VERSION`, default versi rilis di `docker-compose.yml`) dari GitHub Container Registry (dibangun CI rilis, sudah berisi UI), lalu `docker compose up --wait`, `sky-runner doctor`, dan mengecek `http://127.0.0.1:8080/healthz`.

Password database ada di `.env` (`POSTGRES_PASSWORD`; skrip mengisinya acak bila kosong). Password yang sama menjadi kunci enkripsi kredensial GitHub App di database. Jangan mengganti `POSTGRES_PASSWORD` begitu data ada tanpa mengisi `SKY_MASTER_KEY` dengan nilai lamanya; `.env` perlu di-backup terpisah dari dump database.

Compose juga menjalankan **Redis** sebagai cache konsol (maksimal 128 MB, tanpa volume, tanpa port di host). Untuk memakai Redis sendiri isi `SKY_REDIS_URL=redis://[:password@]host:6379/0` di `.env`; untuk berjalan tanpa Redis isi `SKY_REDIS_URL=` (kosong).

Compose tidak punya `build:`; image controller selalu di-pull dari GHCR. Untuk membangun dari source: `docker build -t sky-runner-controller:dev .`, lalu isi `SKY_IMAGE=sky-runner-controller` dan `SKY_VERSION=dev` di `.env`. Upgrade dari versi yang masih memakai Caddy: skrip menjalankan `docker compose up --remove-orphans`, jadi container caddy lama ikut dihapus; pasang reverse proxy milikmu dulu supaya webhook tidak terputus lama.

Setelah itu, arahkan reverse proxy (§3) ke `http://127.0.0.1:8080`.

Control plane tidak menyimpan base image VM. Ia hanya memberi tahu setiap host agent versi mana yang dipakai (`image/VERSION` yang ditanam di controller; nomornya terpisah dari versi controller), dan agent mengunduhnya sendiri (§5b).

Asal-usul artefak rilis bisa dicek dengan GitHub CLI: `gh attestation verify oci://ghcr.io/unknowuser0/sky-runner/controller:<versi> --repo UnknowUser0/sky-runner`, atau `gh attestation verify <file> --repo UnknowUser0/sky-runner` untuk `sky-agent`, `vmlinux`, dan `rootfs.ext4.gz` yang diunduh dari halaman rilis (base image ada di rilis `image-v*`).

`doctor` menandai FAIL "host agent" sampai langkah 5b selesai; itu wajar.

**Pertama kali membuka dashboard:** buka `SKY_PUBLIC_URL` (misalnya `https://runner.contoh.com/`). Karena database masih kosong, kamu langsung diarahkan ke **Buat akun super admin**: isi email dan password (minimal 8 karakter: huruf kecil, kapital, angka, simbol), lalu masuk ke dashboard. Halaman setup hanya ada selama belum ada satu pun akun; sesudahnya selalu menampilkan halaman masuk.

> **Buka dan buat akun segera setelah control plane hidup.** Siapa pun yang mencapai alamat itu lebih dulu bisa membuat akun super admin. Bila control plane sudah terbuka ke internet sebelum kamu sempat membuat akun, buat akun sekarang, atau batasi akses ke proxy lebih dulu (mis. IP allowlist) sampai akun dibuat.

Dari dashboard kamu bisa menghubungkan GitHub App (§4), melihat antrean dan job, menambah, mengosongkan, dan mencabut host, serta mengubah kuota tenant. Lupa password? Lihat [operations.md](operations.md) (reset akun).

**Base image kustom** (misalnya setelah mengubah `image/packages.txt`) butuh image controller sendiri, karena alamat unduhannya ditetapkan di kode:

1. Bangun: `docker buildx build -f image/Dockerfile --target artifacts --output type=local,dest=out .` (Ubuntu x64; untuk Debian dan ARM64 lihat job `base-image` di `.github/workflows/ci.yml`).
2. Kemas: `gzip -9 out/rootfs.ext4 && (cd out && sha256sum vmlinux rootfs.ext4.gz software-list.txt > SHA256SUMS)`, lalu taruh isi `out/` di server HTTPS.
3. Ubah `BaseImageURL` di `internal/config/config.go` ke alamat itu (boleh memuat `{version}`) dan isi `image/VERSION` dengan nama versi baru.
4. Bangun controller dengan `docker build --build-arg VERSION=<versi-anda> -t sky-runner-controller:<versi-anda> .`, lalu isi `SKY_IMAGE` dan `SKY_VERSION`. Versi yang memuat `dev` tidak mengatur base image.

Agent mengunduh versi baru dalam semenit.

## 5a. Docker Compose tanpa skrip

Untuk distro selain Debian/Ubuntu, atau bila Docker sudah kamu kelola sendiri. Hasilnya sama dengan skrip: controller, Postgres, dan Redis, dengan controller di `127.0.0.1:8080`.

Prasyarat: Docker Engine dengan Compose plugin **2.23.1 atau lebih baru** (`docker compose version`; `configs.content` di compose butuh versi itu) di mesin x86_64. Perintah `docker` di bawah ditulis dengan `sudo`; lewati bila user-mu ada di grup `docker`.

1. **Ambil compose file dan contoh `.env` dari tag rilis.** Compose tidak memakai file lain (konfigurasi Prometheus dan Grafana ditanam di dalamnya), jadi clone repo tidak wajib:

   ```bash
   sudo mkdir -p /opt/sky-runner && cd /opt/sky-runner
   V=0.13.1   # versi rilis terbaru, tanpa "v"
   sudo curl -fsSLo docker-compose.yml "https://raw.githubusercontent.com/UnknowUser0/sky-runner/v$V/docker-compose.yml"
   sudo curl -fsSLo .env "https://raw.githubusercontent.com/UnknowUser0/sky-runner/v$V/.env.example"
   sudo chmod 600 .env
   ```

   Atau dari clone: `git clone --branch v0.13.1 https://github.com/UnknowUser0/sky-runner.git && cd sky-runner && cp .env.example .env`.

2. **Isi dua nilai wajib** di `.env`. Pakai `nano .env`, atau:

   ```bash
   sudo sed -i "s|^SKY_PUBLIC_URL=.*|SKY_PUBLIC_URL=https://runner.contoh.com|" .env
   sudo sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" .env
   ```

   `SKY_PUBLIC_URL` harus `https://domain` tanpa path (controller menolak bentuk lain). `POSTGRES_PASSWORD` hanya dipakai Postgres saat volume `pgdata` pertama kali dibuat dan sekaligus menjadi kunci enkripsi kredensial GitHub App, jadi tetapkan sekali dan simpan. Variabel lain di §5e.

3. **Periksa konfigurasi.** Tidak ada output berarti valid; bila nilai wajib kosong, pesan galatnya menyebut variabel itu:

   ```bash
   sudo docker compose config -q
   ```

4. **Unduh image dan jalankan.** `--wait` menunggu sampai semua service sehat:

   ```bash
   sudo docker compose pull
   sudo docker compose up -d --wait
   ```

5. **Cek hasilnya:**

   ```bash
   sudo docker compose ps                                  # postgres, redis, controller: running (healthy)
   curl -fsS http://127.0.0.1:8080/healthz                 # ok
   sudo docker compose exec controller /sky-runner doctor  # FAIL "host agent" wajar sebelum §5b
   ```

6. Arahkan reverse proxy (§3) ke `http://127.0.0.1:8080`, buka `SKY_PUBLIC_URL`, dan **langsung** buat akun super admin (§5).

Perintah sehari-hari dijalankan dari folder yang sama (`/opt/sky-runner`):

| Tujuan | Perintah |
|---|---|
| Log controller | `sudo docker compose logs -f controller` |
| Menerapkan perubahan `.env` | `sudo docker compose up -d` |
| Upgrade | backup database ([operations.md §2](operations.md#2-backup-dan-restore)), ganti `docker-compose.yml` dengan milik tag baru (ulangi `curl` langkah 1 tanpa menimpa `.env`), ubah `SKY_VERSION` di `.env`, lalu `sudo docker compose pull && sudo docker compose up -d --wait --remove-orphans` |
| Prometheus + Grafana | `sudo docker compose --profile monitoring up -d` ([operations.md §1.2](operations.md#12-prometheus-dan-grafana)) |
| Berhenti, data tetap | `sudo docker compose down` |
| Hapus semua, termasuk database | `sudo docker compose down -v` (tidak bisa dibatalkan) |

## 5b. Pasang host agent (mesin ber-KVM, tanpa Docker)

Di konsol web buka **Host → Tambah host**. Isi **nama host** (nama inilah yang tampil di konsol, apa pun hostname mesinnya), lalu modal menampilkan satu perintah untuk mesin agent, misalnya:

```bash
curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --controller https://runner.contoh.com --join srj_...
```

Salin, jalankan di mesin ber-KVM, dan biarkan modal terbuka. Modal memeriksa statusnya tiap 3 detik: **menunggu perintah dijalankan** → **host terdaftar** → **agent online**. Setelah online, tekan **Pilih image** dan centang image yang boleh dijalankan di mesin itu; host belum menerima job sebelum image-nya selesai diunduh. Token di perintah itu sekali pakai, berlaku 1 jam, dan tidak bisa ditampilkan lagi setelah modal ditutup.

Token juga bisa dibuat dari CLI di mesin control plane, lalu dipakai dengan perintah di atas:

```bash
docker compose exec controller /sky-runner host join-token --name kvm-sg-01   # sekali pakai, berlaku 1 jam
```

Skrip pemasang (`/install/agent.sh` disajikan controller, isinya sama dengan `scripts/install-agent.sh` versi controller itu, jadi tidak perlu clone repo):

1. memasang paket yang dibutuhkan bila belum ada: `nftables`, `iproute2`, `e2fsprogs`, `curl`, `ca-certificates` (Debian/Ubuntu). `nftables.service` sengaja tidak diaktifkan, karena konfigurasi bawaannya menghapus semua aturan saat boot;
2. mengunduh file pendampingnya (preflight, unit systemd, contoh `agent.env`) dari control plane, lalu menjalankan preflight `--role agent`;
3. membuat `/swapfile` sebesar 1/4 RAM dan mencatatnya di `/etc/fstab`, **hanya bila** belum ada swap (aktif atau di `fstab`) dan disk masih menyisakan 20 GiB. Ini juga berlaku saat upgrade. Swap melindungi proses host; microVM tidak memakainya (`memory.swap.max=0`), jadi RAM job tidak pernah ditulis ke disk;
4. mengunduh Firecracker + jailer dari GitHub (versi dipin, checksum diverifikasi);
5. mengunduh `sky-agent` **dari control plane** (`/agent/v1/artifacts`, diautentikasi join token atau token host, sha256 diverifikasi). Yang terpasang selalu versi yang dibawa controller itu. Docker tidak dibutuhkan di mesin ini;
6. memasang unit systemd, mendaftarkan host, dan menjalankan agent. Bila dijalankan ulang dan tidak ada yang berubah, agent tidak di-restart.

**Pilihan image** ada di halaman host pada konsol. Agent menjemputnya dalam belasan detik, lalu mengunduh image itu (x64 sekitar 580 MB; ARM64 sekitar 480 MB, plus emulator 34 MB di host x86; masing-masing lebih dari 2 GB setelah diekstrak) dari rilis GitHub, memverifikasi `SHA256SUMS`, dan menyimpannya di `/var/lib/sky-runner/images/<image>`. Unduhan hanya terjadi sekali per versi; versi baru diunduh di latar belakang dan VM yang sedang berjalan tetap memakai image lama.

- Tersedia Ubuntu 26.04 dan Debian 13, masing-masing x64 dan ARM64. Debian butuh agent v0.9.0. Host x86_64 bisa menjalankan semuanya, tetapi ARM64 lewat emulasi yang jauh lebih lambat ([limitations.md](limitations.md#image-arm64)). Host aarch64 hanya ARM64.
- Image yang dilepas dihapus dari disk **satu jam** kemudian. Jam hapusnya tampil di halaman host; centang lagi sebelum itu untuk membatalkannya.
- Image sebuah label dipilih di halaman **Label**. Job menunggu di antrean sampai ada host yang dipilih untuk image itu.

Konfigurasi agent ada di `/etc/sky-runner/agent.env` (contoh: [`deploy/agent.env.example`](../deploy/agent.env.example)): cadangan CPU/RAM/disk untuk host, subnet VM, DNS guest, dan allowlist/denylist egress. Setelah mengubahnya: `sudo systemctl restart sky-agent`. Di mesin uji dengan disk kecil, turunkan `SKY_RESERVED_DISK_GIB` (default 5) supaya label terkecil (scratch 20 GiB) muat; scratch disk dibuat sparse.

Upgrade agent: tekan **Upgrade agent** di halaman host pada konsol, atau jalankan `sudo sky-agent upgrade` di mesinnya ([operations.md §3.2](operations.md#32-host-agent)). Untuk agent sebelum v0.5.0 (tanpa `--join`; alamat control plane dan token host dibaca dari pendaftaran sebelumnya):

```bash
curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash
```

Base image diperbarui agent sendiri saat versi di control plane berubah. Rollback binary: `curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --rollback`. Semua VM yang sedang berjalan dihentikan saat agent restart, sedangkan sandbox hanya ditidurkan; bila binary dan unit systemd tidak berubah, agent tidak di-restart. Dari clone repo, `sudo ./scripts/install-agent.sh` dengan opsi yang sama juga bisa dipakai.

Control plane dan agent boleh di satu mesin (mesin itu butuh KVM dan Docker); perintahnya sama.

## 5c. Control plane di Dokploy

> Belum diuji di Dokploy sungguhan; langkah ini disusun dari dokumentasi Dokploy (Desember 2026) dan perlu dicek ulang. Laporkan bila ada yang berbeda.

Dokploy menjalankan `docker-compose.yml` repo ini apa adanya; domain dan TLS diurus Traefik milik Dokploy. Compose tidak memakai path host sama sekali (hanya volume bernama `pgdata`, `prometheus_data`, `grafana_data`; konfigurasi Prometheus/Grafana ditanam lewat `configs`), jadi tidak ada langkah SSH atau File Mount. Butuh Docker Compose 2.23+ di server Dokploy.

1. **Buat service**: Project → Create Service → **Compose**. Sumber: Git, repo `https://github.com/UnknowUser0/sky-runner.git`, branch `main` (atau tag rilis), Compose Path `./docker-compose.yml`. Pilih tipe Docker Compose, bukan Stack.
2. **Environment** (tab Environment; Dokploy menulisnya ke `.env` di sebelah compose file). Isi dua baris wajib:

   ```env
   SKY_PUBLIC_URL=https://runner.contoh.com
   POSTGRES_PASSWORD=<acak panjang, mis. openssl rand -hex 24>
   ```

   Opsional: `GRAFANA_ADMIN_PASSWORD` (bila memakai profile monitoring), `SKY_HTTP_PORT` bila port 8080 di host sudah dipakai, `SKY_VERSION` untuk menahan versi. Daftar lengkap ada di §5e.
3. **Domain**: tab Domains → Add Domain → service `controller`, port `8080`, HTTPS dengan Let's Encrypt. Isi host yang sama dengan `SKY_PUBLIC_URL`.
4. **Deploy**, lalu buka `SKY_PUBLIC_URL` di browser: buat akun super admin, lalu isi GitHub App di menu **Pengaturan, Aplikasi** (§4) dan tambah host (§5b). Cek log service `controller` bila halaman tidak muncul (harus ada `controller berjalan`).

Catatan:

- **Label runner** diatur di konsol: **Mesin → Label** (tambah, ubah, hapus nama dan ukuran VM). `config/labels.yaml` di image hanya mengisi daftar awal saat database masih kosong.
- **Upgrade dari v0.2.0:** isi `POSTGRES_PASSWORD` dengan nilai lama dari file `postgres_password` (`controller_db_password` sama nilainya) supaya Postgres lama tetap bisa dibuka. File secret lama tidak dipakai lagi (termasuk `dashboard_password`); kredensial GitHub App diisi ulang di menu GitHub App.
- Upgrade: ubah `SKY_VERSION` di Environment (atau tarik `main`/tag baru bila tidak dipin), lalu Deploy. `docker-compose.yml` tidak punya bagian `build`, jadi Dokploy selalu menarik image rilis dari GHCR.
- Traefik Dokploy menyambung ke controller dari jaringan Docker (alamat privat), jadi `X-Forwarded-For` darinya dipercaya tanpa pengaturan tambahan.

## 5d. Menambah host sebanyak-banyaknya

Tidak ada batas jumlah host di kode. Setiap host adalah mesin ber-KVM yang menjalankan `sky-agent`; menambah kapasitas berarti mengulangi §5b di mesin baru (satu join token per host, sekali pakai). Control plane yang membagi pekerjaan, bukan kamu:

- **Banyak VM per mesin.** Satu host menjalankan beberapa VM sekaligus selama vCPU, RAM, dan disknya cukup (batas atas `SKY_MAX_VMS`, default 64). Host 32 vCPU dan 128 GiB RAM dengan cadangan bawaan menjalankan 15 VM `small`, 7 `medium`, atau 3 `large` bersamaan, atau campurannya.
- **Controller yang menempatkan.** Ia menghitung sisa kapasitas tiap host dari VM yang masih hidup, tidak menerima klaim yang melebihi total host, dan memberi job baru ke host yang paling lengang lebih dulu (host yang sibuk mengalah 3 detik, lalu siapa pun yang muat boleh mengambil). Detailnya di [architecture.md §6](architecture.md#6-scheduler).
- **Tanpa konfigurasi di controller.** Host baru langsung ikut menerima job begitu agent online.
- **Mengosongkan host** sebelum diperbarui atau dihapus: `sky hosts drain <nama>` (tidak ada job baru, VM berjalan dibiarkan selesai), tunggu `sky hosts` menunjukkan 0 VM, lalu upgrade atau `sky hosts revoke <nama>`. `sky hosts undrain <nama>` membuka lagi. Alias `sky` ada di [operations.md](operations.md).
- **Kapasitas total** terlihat di `sky status`, konsol web, dan metric `sky_runner_capacity_vcpu` / `sky_runner_used_vcpu`.

## 5e. Referensi variabel `.env`

Semua variabel yang dibaca `docker-compose.yml`. Yang wajib hanya dua; sisanya punya nilai bawaan. Di Dokploy, isi di tab Environment. Setelah mengubah `.env`, jalankan `docker compose up -d` (Dokploy: Deploy) supaya container dibuat ulang dengan nilai baru.

| Variabel | Wajib | Bawaan | Fungsi |
|---|---|---|---|
| `SKY_PUBLIC_URL` | ya | - | Alamat control plane seperti dibuka di browser, `https://domain` tanpa path. Dipakai untuk Webhook URL, perintah pemasangan agent, dan cek Origin di konsol |
| `POSTGRES_PASSWORD` | ya | - | Password database, dan kunci enkripsi kredensial GitHub App bila `SKY_MASTER_KEY` kosong. Jangan diganti setelah data ada ([operations.md §6](operations.md#6-rotasi-secret)) |
| `SKY_VERSION` | - | versi di `docker-compose.yml` (0.13.1) | Tag image controller, tanpa `v`. Controller itu juga menentukan versi agent dan base image |
| `SKY_IMAGE` | - | `ghcr.io/unknowuser0/sky-runner/controller` | Image controller lain, mis. hasil `docker build` sendiri (image rilis hanya `linux/amd64`) |
| `SKY_HTTP_BIND` | - | `127.0.0.1` | Alamat di host tempat port controller dibuka. Proxy di mesin lain: isi IP privat mesin ini, jangan `0.0.0.0` di server yang terbuka ke internet |
| `SKY_HTTP_PORT` | - | `8080` | Port controller di host. Proxy di jaringan Docker (Dokploy) tetap memakai `controller:8080` |
| `POSTGRES_DB`, `POSTGRES_USER` | - | `skyrunner` | Nama database dan user. Hanya berlaku saat volume `pgdata` pertama dibuat |
| `SKY_MASTER_KEY` | - | = `POSTGRES_PASSWORD` | Kunci enkripsi kredensial GitHub App. Isi dengan password lama bila `POSTGRES_PASSWORD` diganti |
| `SKY_REDIS_URL` | - | `redis://redis:6379/0` | Cache konsol. Isi alamat Redis lain, atau kosongkan (`SKY_REDIS_URL=`) untuk berjalan tanpa Redis |
| `SKY_TRUSTED_PROXIES` | - | loopback + jaringan privat | CIDR proxy yang `X-Forwarded-For`-nya dipercaya, dipisah koma. `none` bila controller langsung terbuka ke internet |
| `SKY_LOG_LEVEL` | - | `info` | `debug`, `info`, `warn`, atau `error` |
| `SKY_SMTP_HOST`, `SKY_SMTP_PORT`, `SKY_SMTP_USER`, `SKY_SMTP_PASSWORD`, `SKY_SMTP_FROM` | - | port `587` | Email undangan pengguna (§4.3). 587 = STARTTLS, 465 = TLS langsung. Host atau From kosong = tautan undangan disalin manual |
| `SKY_S3_ENDPOINT`, `SKY_S3_BUCKET`, `SKY_S3_REGION`, `SKY_S3_ACCESS_KEY`, `SKY_S3_SECRET_KEY` | - | region `auto` | Cadangan sandbox di R2 atau S3 (§4.3). Kosong = tanpa cadangan. Terisi sebagian = controller menolak mulai |
| `GRAFANA_ADMIN_USER`, `GRAFANA_ADMIN_PASSWORD` | - | `admin` / `admin` | Hanya untuk profile `monitoring`. Isi password sebelum Grafana pertama kali jalan |

`SKY_MASTER_KEY`, `SKY_TRUSTED_PROXIES`, dan `SKY_LOG_LEVEL` diteruskan ke controller oleh `docker-compose.yml` mulai v0.11.0. Dengan `docker-compose.yml` v0.10.0 atau lebih lama, ketiganya diabaikan walau ada di `.env`.

Konfigurasi host agent tidak ada di sini, melainkan di `/etc/sky-runner/agent.env` di setiap host (§5b). GitHub App, label, kuota, dan pengguna diatur di konsol dan disimpan di database.

## 6. Nested virtualization

sky-runner butuh `/dev/kvm`. Di VM, itu hanya ada bila hypervisor di bawahnya meneruskan ekstensi virtualisasi (Intel VT-x / AMD-V).

### 6.1 KVM / Proxmox VE (host fisik)

Di **host fisik** Proxmox/KVM:

```bash
cat /sys/module/kvm_intel/parameters/nested   # Intel; AMD: /sys/module/kvm_amd/parameters/nested
# Y atau 1 = aktif. Kalau N/0:
echo "options kvm_intel nested=1" | sudo tee /etc/modprobe.d/kvm-nested.conf   # AMD: options kvm_amd nested=1
# matikan semua VM, lalu:
sudo modprobe -r kvm_intel && sudo modprobe kvm_intel
```

Lalu di Proxmox: VM → **Hardware → Processors → Type: host**, matikan dan nyalakan ulang VM. Pada libvirt: `<cpu mode='host-passthrough'/>`.

> Proxmox **CT (LXC)** tidak didukung sama sekali, walau `/dev/kvm` di-passthrough ke container. Container berbagi kernel dengan host, jadi isolasi antar-tenant tidak lagi ditentukan hypervisor.

### 6.2 VMware (ESXi, Workstation, Fusion)

VM dalam keadaan mati → **Edit Settings → CPU → Expose hardware assisted virtualization to the guest OS** (dicentang). Di file `.vmx` setara dengan `vhv.enable = "TRUE"`.

### 6.3 Hyper-V

Dengan VM mati, di PowerShell (admin) pada host:

```powershell
Set-VMProcessor -VMName <nama-vm> -ExposeVirtualizationExtensions $true
```

Dynamic Memory sebaiknya dimatikan untuk VM ini.

### 6.4 Cloud

| Provider | Catatan |
|---|---|
| Google Compute Engine | Buat instance dengan `--enable-nested-virtualization`. Tidak bisa di E2, ARM, AMD selain N4D, dan memory-optimized selain M4/M4N ([dokumentasi](https://cloud.google.com/compute/docs/instances/nested-virtualization/overview)) |
| Microsoft Azure | Pilih ukuran yang baris "Nested Virtualization"-nya *Supported* di halaman ukuran VM, misalnya [Dv5](https://learn.microsoft.com/en-us/azure/virtual-machines/sizes/general-purpose/dv5-series) |
| AWS EC2 | Instance `*.metal` adalah bare metal dan paling aman. Instance biasa bisa bila seri Intel-nya didukung (antara lain M7i, C7i, R7i, M8i, C8i, R8i) dan dibuat dengan `--cpu-options "NestedVirtualization=enabled"` ([dokumentasi](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/amazon-ec2-nested-virtualization.html)) |
| Hetzner, OVH, dll. | Server dedicated = bare metal (disarankan). VPS biasanya tidak meneruskan VT-x |

Dicocokkan dengan dokumentasi provider pada 24 Desember 2026; sky-runner sendiri belum diuji di cloud ini. Seri yang didukung sering bertambah, jadi cek lagi sebelum menyewa.

### 6.5 Penalti performa

Di nested virtualization, setiap VM exit dari guest Firecracker ditangani dua lapis hypervisor. Dampaknya:

- Boot microVM lebih lambat.
- Workload berat syscall, I/O disk, dan jaringan (misalnya `docker build`, `npm install`) bisa jauh lebih lambat daripada bare metal.
- CPU-bound murni (kompilasi) biasanya paling sedikit terdampak.

Angka pastinya bergantung hypervisor dan CPU; ukur sendiri dengan workflow nyata sebelum produksi. Isolasinya juga bergantung pada hypervisor lapis luar, yang di luar kendali sky-runner.

### 6.6 WSL2

WSL2 adalah VM Hyper-V dengan kernel Linux sendiri, jadi `/dev/kvm` bisa tersedia (WSL1 tidak bisa). Preflight, jaringan VM, dan cgroup sudah diuji di Ubuntu 26.04 dengan `networkingMode=Mirrored`, begitu juga microVM dan sandbox. Job GitHub di WSL2 **belum tercatat diuji**.

1. Di WSL, `/etc/wsl.conf` harus berisi:

   ```ini
   [boot]
   systemd=true
   ```

2. Di Windows 11, `%UserProfile%\.wslconfig`. Tanpa ini WSL dimatikan sekitar 15 detik setelah terminal terakhir ditutup, karena service systemd tidak dihitung sebagai pemakaian:

   ```ini
   [general]
   instanceIdleTimeout=-1

   [wsl2]
   nestedVirtualization=true
   vmIdleTimeout=-1
   ```

3. Jalankan `wsl --shutdown` di PowerShell, buka WSL lagi, lalu pasang agent seperti di §5b.

Batasannya:

- Agent mati saat Windows tidur atau restart, dan WSL tidak menyala sendiri setelah Windows restart. Buat tugas di Task Scheduler (*At log on*) yang menjalankan `wsl.exe -d Ubuntu --exec sleep infinity`; proses ini juga menjaga WSL tetap hidup bila pengaturan di atas diabaikan.
- RAM WSL secara default hanya separuh RAM Windows (`memory=` di bagian `[wsl2]`).
- WSL biasanya sudah punya swap sendiri (`swap=` di `.wslconfig`), jadi installer tidak menambahkannya.

## 7. Troubleshooting

| Gejala | Penyebab umum | Langkah |
|---|---|---|
| `docker compose` berhenti dengan `required variable SKY_PUBLIC_URL is missing a value` (atau `POSTGRES_PASSWORD`) | Nilai wajib kosong, atau `.env` tidak berada di folder yang sama dengan `docker-compose.yml` | Isi nilainya, lalu jalankan dari folder itu (§5a) |
| `docker compose pull`: `no matching manifest for linux/arm64` | Image controller rilis hanya `linux/amd64` | Pakai mesin x86_64, atau bangun image sendiri dan isi `SKY_IMAGE`/`SKY_VERSION` (§5e) |
| Controller restart terus, log `SKY_PUBLIC_URL ... harus berbentuk https://domain tanpa path` | Ada path, query, atau skema lain di `SKY_PUBLIC_URL` | Isi hanya `https://domain` (boleh dengan port) |
| Controller restart terus, log `POSTGRES_PASSWORD kosong` | Variabel belum diisi di `.env`/Environment | Isi `POSTGRES_PASSWORD` |
| Controller log `password authentication failed` | `POSTGRES_PASSWORD` berbeda dengan yang dipakai saat volume `pgdata` pertama dibuat | Kembalikan nilai lama, atau ubah password di Postgres (`ALTER USER`) |
| Recent Deliveries `502`/`504`, atau konsol tidak terbuka | Reverse proxy tidak menjangkau controller | `curl http://127.0.0.1:8080/healthz` di host control plane; cek alamat upstream proxy (§3) |
| Login konsol ditolak `origin ditolak` | Proxy mengganti header Host dan `SKY_PUBLIC_URL` tidak cocok dengan alamat di browser | Samakan `SKY_PUBLIC_URL` dengan alamat yang dibuka, atau teruskan header Host di proxy |
| Perintah di modal Tambah host memakai alamat yang salah | `SKY_PUBLIC_URL` kosong atau salah | Isi `SKY_PUBLIC_URL`, lalu `docker compose up -d controller` |
| Modal tetap di "Host terdaftar" lebih dari semenit | Agent tidak berjalan atau tidak menjangkau control plane | `journalctl -u sky-agent -f` di mesin agent |
| Host di WSL2 terputus setelah terminal ditutup | WSL dimatikan karena dianggap menganggur | Atur `.wslconfig` (§6.6) |
| Recent Deliveries `401` | Webhook secret berbeda | Salin ulang Webhook secret dari halaman GitHub App di dashboard ke pengaturan App di GitHub |
| Recent Deliveries `503` | GitHub App belum dihubungkan di controller | Isi App ID dan private key di menu Pengaturan, Aplikasi (§4.2) |
| Dashboard: “GitHub menolak App ID atau private key” | App ID salah, atau `.pem` bukan milik App itu | Cek App ID (angka di bagian atas halaman App) dan unduh private key baru |
| Lupa password super admin | - | `docker compose exec -T controller /sky-runner users set-password <email>` (password baru dari stdin) |
| Job tetap `queued` di GitHub | Label salah ketik, kuota habis, fork ditolak, belum ada host agent, semua host penuh atau `draining` (`sky hosts`) | `docker compose logs controller \| grep job`; alasan penolakan tercatat di field `reason` |
| `generate-jitconfig gagal` 403 | Izin App kurang, atau App belum di-install di repo/org itu | Cek §4.2, lalu terima permintaan izin baru di halaman instalasi |
| `generate-jitconfig gagal` 404 | Repo/org tidak bisa dijangkau App | Pastikan repo termasuk dalam instalasi |
| Host online tetapi tidak menerima job, tulisannya "Belum ada image" atau "Menunggu image" | Image belum dipilih, atau masih diunduh | Pilih image di halaman host dan lihat keadaannya di sana |
| Halaman host: `Unduhan gagal`, log agent: `unduh image gagal` | rilis versi itu belum ada, URL salah, atau mesin agent tidak bisa menjangkau github.com | cek `SKY_VERSION` di control plane dan koneksi keluar mesin agent |
| Skrip pemasang agent: `401` saat mengunduh artefak | join token salah, kedaluwarsa (1 jam), atau sudah dipakai | buat token baru dari konsol |
| Skrip pemasang agent: `--controller harus https://` | `SKY_PUBLIC_URL` berisi http:// | Pakai alamat https dari reverse proxy. Untuk uji lokal saja: tambahkan `--allow-http` |
| `sky-agent`: `pindah ke cgroup leaf` | Unit tanpa `Delegate=yes` atau cgroup v1 | Pasang ulang unit dari `deploy/`; host harus cgroup v2 |
| VM boot tetapi job tidak pernah jalan, log agent `serve_jit` timeout | Guest tidak bisa mengambil JIT lewat vsock, atau kernel guest tanpa vsock | Lihat `/var/lib/sky-runner/logs/<id>.log` (konsol guest) |
| Job jalan tetapi tidak bisa mengunduh apa pun | Trafik VM dijatuhkan chain FORWARD Docker, atau uplink salah | `sudo iptables -L DOCKER-USER -n` harus berisi aturan `srh+`; cek `SKY_UPLINK` |
