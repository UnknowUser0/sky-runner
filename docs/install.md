# Instalasi sky-runner

Status: lengkap untuk semua komponen, tetapi alur host agent + guest image **belum diuji di mesin KVM nyata**. Laporkan langkah yang tidak cocok lewat issue.

## 1. Prasyarat

- Mesin x86_64 **bare metal**, atau VM dengan **nested virtualization aktif** (§6).
- **Bukan** container sistem: LXC, LXD, Proxmox CT, OpenVZ, Docker. `preflight.sh` menolaknya.
- Debian 12 (disarankan, host kernel 6.1 divalidasi Firecracker) atau Ubuntu 24.04 LTS (best effort).
- Control plane: mesin apa pun dengan Docker Engine + Compose plugin (dipasang otomatis oleh `install-controller.sh` di Debian/Ubuntu), atau server Dokploy (§5c). Tidak butuh KVM.
- Host agent: systemd, nftables, iproute2, e2fsprogs (dipasang otomatis oleh skrip pemasang agent). Tidak butuh Docker.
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
| Timeout baca minimal 30 detik | Agent memakai long-poll sampai 25 detik |
| Header `X-Forwarded-For` dan `X-Forwarded-Proto` | Rate limit per IP dan cookie `Secure`. Header ini dipercaya hanya dari jaringan privat dan loopback (`SKY_TRUSTED_PROXIES`) |

`/metrics` tidak ada di port 8080; ia ada di port 9100 yang tidak dipublikasikan, jadi tidak ikut terekspos lewat proxy. `/healthz` dan `/readyz` aman untuk health check proxy.

**nginx** (`/etc/nginx/sites-available/sky-runner`, sertifikat misalnya dari certbot):

```nginx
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

## 4. Membuat GitHub App

Satu GitHub App melayani semua akun/organisasi tempat ia dipasang. Setiap instalasi menjadi satu tenant sky-runner.

### 4.1 Buat webhook secret dulu

Webhook secret dibuat oleh skrip bersama secret lain. Private key belum ada, jadi jalankan dulu tanpa argumen; skrip akan berhenti dengan pesan bahwa private key belum ada, tetapi webhook secret sudah dibuat:

```bash
sudo ./scripts/init-secrets.sh || true
sudo cat secrets/webhook_secret
```

### 4.2 Daftarkan App

- Untuk organisasi: **Organization settings → Developer settings → GitHub Apps → New GitHub App**.
- Untuk akun pribadi: **Settings → Developer settings → GitHub Apps → New GitHub App**.

Isi:

| Field | Nilai |
|---|---|
| GitHub App name | bebas, misalnya `sky-runner-<namamu>` |
| Homepage URL | `https://runner.contoh.com` |
| Webhook → Active | dicentang |
| Webhook URL | `https://runner.contoh.com/webhook` |
| Webhook secret | isi dari `secrets/webhook_secret` |
| SSL verification | Enable |

**Permissions** (selain ini biarkan *No access*):

| Permission | Akses | Kenapa |
|---|---|---|
| Repository → Actions | Read-only | Membaca workflow run untuk kebijakan fork |
| Repository → Administration | Read and write | **Hanya perlu bila dipasang di akun pribadi**: JIT runner level repo |
| Repository → Metadata | Read-only | Wajib untuk semua App |
| Organization → Self-hosted runners | Read and write | JIT runner level organisasi |

**Subscribe to events**: centang **Workflow job** saja. Event `installation` (App dihapus/ditangguhkan) dikirim GitHub ke semua App tanpa perlu dicentang.

> Perlu dicek ulang: izin persis yang membuat kotak **Workflow job** muncul. Kalau kotak itu tidak tampil setelah izin di atas dipilih, berarti izin yang diminta GitHub berbeda; pilih izin yang disebut di halaman tersebut, lalu laporkan supaya dokumen ini diperbaiki.

**Where can this GitHub App be installed?** pilih *Only on this account*, kecuali kamu memang menyediakan sky-runner untuk akun lain.

Klik **Create GitHub App**. Catat **App ID** (angka di bagian atas halaman, bukan Client ID).

### 4.3 Private key

Di halaman App, bagian **Private keys → Generate a private key**. Browser mengunduh file `.pem`.

```bash
sudo ./scripts/init-secrets.sh ~/Downloads/<nama-app>.<tanggal>.private-key.pem
shred -u ~/Downloads/<nama-app>.*.private-key.pem   # salinan unduhan tidak dibutuhkan lagi
```

### 4.4 Pasang App

Halaman App → **Install App** → pilih akun/organisasi → *All repositories* atau pilih repo tertentu.

Untuk **organisasi dengan repo publik**: runner group *Default* secara bawaan tidak mengizinkan repo publik. Kalau job dari repo publik tetap `queued` walau VM sudah siap, buka **Organization settings → Actions → Runner groups → Default** dan izinkan repo publik, atau buat runner group khusus lalu isi `runner_group_id` tenant (perlu dicek ulang: nama menu persis di UI GitHub saat ini).

## 5. Jalankan control plane (Docker Compose, tanpa KVM)

Control plane (controller + Postgres) berjalan di Docker Compose dan **tidak butuh KVM**. Ia bisa di VPS biasa, terpisah dari mesin agent. Memakai Dokploy? Lewati bagian ini dan ikuti §5c.

```bash
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
cp .env.example .env && nano .env     # SKY_PUBLIC_URL, GITHUB_APP_ID (SKY_VERSION sudah terisi)
sudo ./scripts/install-controller.sh ~/Downloads/app.private-key.pem
```

`install-controller.sh` melakukan, dan aman dijalankan ulang:

1. memasang Docker Engine + Compose plugin dari repo apt resmi Docker bila belum ada (Debian/Ubuntu; distro lain: pasang manual dulu);
2. memeriksa `.env` (berhenti dan memberi tahu bila `SKY_VERSION`, `SKY_PUBLIC_URL`, atau `GITHUB_APP_ID` kosong; `SKY_PUBLIC_URL` harus https);
3. preflight `--role controller` (Docker dan port `SKY_HTTP_PORT` bebas);
4. membuat secret (`init-secrets.sh`, mode 0400, di `SKY_SECRETS_DIR` atau `./secrets`);
5. menarik image controller versi `SKY_VERSION` dari GitHub Container Registry (dibangun CI rilis), lalu `docker compose up --wait`, `sky-runner doctor`, dan mengecek `http://127.0.0.1:8080/healthz`.

Bila image versi itu belum ada di registry, atau `SKY_VERSION` berisi `dev`, skrip membangunnya di mesin ini (`docker-compose.build.yml`). Opsi `--build` memaksa build lokal. Upgrade dari versi yang masih memakai Caddy: skrip menjalankan `docker compose up --remove-orphans`, jadi container caddy lama ikut dihapus; pasang reverse proxy milikmu dulu supaya webhook tidak terputus lama.

Setelah itu, arahkan reverse proxy (§3) ke `http://127.0.0.1:8080`.

Control plane tidak menyimpan base image VM. Ia hanya memberi tahu setiap host agent versi mana yang dipakai (default: sama dengan versi rilis controller), dan agent mengunduhnya sendiri (§5b).

Asal-usul artefak rilis bisa dicek dengan GitHub CLI: `gh attestation verify oci://ghcr.io/unknowuser0/sky-runner/controller:<versi> --repo UnknowUser0/sky-runner`, atau `gh attestation verify <file> --repo UnknowUser0/sky-runner` untuk `sky-agent`, `vmlinux`, dan `rootfs.ext4.gz` yang diunduh dari halaman rilis.

`doctor` menandai FAIL "host agent" sampai langkah 5b selesai; itu wajar.

**Konsol web:** buka `SKY_PUBLIC_URL` (misalnya `https://runner.contoh.com/`) dan masuk dengan password di `secrets/dashboard_password` (`sudo cat secrets/dashboard_password`). Dari konsol kamu bisa melihat antrean, job, dan host, menambah host, mencabut host, dan mengubah kuota tenant. Untuk mematikan konsol, kosongkan file itu (`sudo truncate -s 0 secrets/dashboard_password`) lalu `docker compose up -d controller`.

Uji webhook: di halaman App → **Advanced → Recent Deliveries**, kirim ulang event `ping`. Respon harus `200`. Respon `401` berarti webhook secret di GitHub berbeda dengan `secrets/webhook_secret`. Respon `502`/`504` berarti reverse proxy belum bisa menjangkau controller.

Base image kustom (misalnya setelah mengubah `image/packages.txt`): bangun dengan `docker buildx build -f image/Dockerfile --target artifacts --output type=local,dest=out .`, lalu `gzip -9 out/rootfs.ext4 && (cd out && sha256sum vmlinux rootfs.ext4.gz software-list.txt > SHA256SUMS)`. Taruh isi `out/` di server HTTPS mana pun, lalu set `SKY_BASE_IMAGE_VERSION` (nama versi baru) dan `SKY_BASE_IMAGE_URL` (boleh memuat `{version}`) di `.env` dan jalankan `docker compose up -d controller`. Semua agent mengunduh versi baru dalam 10 menit.

## 5b. Pasang host agent (mesin ber-KVM, tanpa Docker)

Di konsol web buka **Host → Tambah host**. Modal menampilkan satu perintah untuk mesin agent, misalnya:

```bash
curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --controller https://runner.contoh.com --join srj_...
```

Salin, jalankan di mesin ber-KVM, dan biarkan modal terbuka. Modal memeriksa statusnya tiap 3 detik: **menunggu perintah dijalankan** → **host terdaftar, agent mengunduh base image VM** → **agent online**. Token di perintah itu sekali pakai, berlaku 1 jam, dan tidak bisa ditampilkan lagi setelah modal ditutup. Tanpa JavaScript, tombol yang sama membuka halaman berisi perintah yang sama; status host lalu terlihat di halaman Host.

Token juga bisa dibuat dari CLI di mesin control plane, lalu dipakai dengan perintah di atas:

```bash
docker compose exec controller /sky-runner host join-token    # sekali pakai, berlaku 1 jam
```

Skrip pemasang (`/install/agent.sh` disajikan controller, isinya sama dengan `scripts/install-agent.sh` versi controller itu, jadi tidak perlu clone repo):

1. memasang paket yang dibutuhkan bila belum ada: `nftables`, `iproute2`, `e2fsprogs`, `curl`, `ca-certificates` (Debian/Ubuntu). `nftables.service` sengaja tidak diaktifkan, karena konfigurasi bawaannya menghapus semua aturan saat boot;
2. mengunduh file pendampingnya (preflight, unit systemd, contoh `agent.env`) dari control plane, lalu menjalankan preflight `--role agent`;
3. mengunduh Firecracker + jailer dari GitHub (versi dipin, checksum diverifikasi);
4. mengunduh `sky-agent` **dari control plane** (`/agent/v1/artifacts`, diautentikasi join token atau token host, sha256 diverifikasi). Versi agent selalu sama dengan controller. Docker tidak dibutuhkan di mesin ini;
5. memasang unit systemd, mendaftarkan host, dan menjalankan agent.

Saat start, `sky-agent` menanyakan versi base image ke control plane lalu mengunduh `vmlinux` dan `rootfs.ext4.gz` (sekitar 480 MB untuk v0.1.0, 2,2 GB setelah diekstrak) dari rilis GitHub (atau `SKY_BASE_IMAGE_URL`), memverifikasi `SHA256SUMS`, dan menyimpannya di `/var/lib/sky-runner/images`. Unduhan hanya terjadi sekali per versi. Agent baru mengirim heartbeat dan mengambil job setelah image siap; itulah kapan modal menampilkan **online**. Setiap 10 menit agent mengecek apakah versinya berubah; versi baru diunduh di latar belakang dan VM yang sedang berjalan tetap memakai image lama.

Konfigurasi agent ada di `/etc/sky-runner/agent.env` (contoh: [`deploy/agent.env.example`](../deploy/agent.env.example)): cadangan CPU/RAM/disk untuk host, subnet VM, DNS guest, dan allowlist/denylist egress. Setelah mengubahnya: `sudo systemctl restart sky-agent`. Di mesin uji dengan disk kecil, turunkan `SKY_RESERVED_DISK_GIB` (default 20) supaya label terkecil (scratch 20 GiB) muat; scratch disk dibuat sparse.

Upgrade agent (tanpa `--join`; alamat control plane dan token host dibaca dari pendaftaran sebelumnya):

```bash
curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash
```

Base image diperbarui agent sendiri saat versi di control plane berubah. Rollback binary: `curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --rollback`. Semua VM yang sedang berjalan dihentikan saat agent restart. Dari clone repo, `sudo ./scripts/install-agent.sh` dengan opsi yang sama juga bisa dipakai.

Control plane dan agent boleh di satu mesin (mesin itu butuh KVM dan Docker); perintahnya sama.

## 5c. Control plane di Dokploy

> Belum diuji di Dokploy sungguhan; langkah ini disusun dari dokumentasi Dokploy (Desember 2026) dan perlu dicek ulang. Laporkan bila ada yang berbeda.

Dokploy menjalankan `docker-compose.yml` repo ini apa adanya; domain dan TLS diurus Traefik milik Dokploy.

1. **Secret di server Dokploy** (lewat SSH). Secret harus berupa file mode 0400 dengan pemilik uid container, jadi dibuat dengan skrip, bukan lewat UI:

   ```bash
   git clone https://github.com/UnknowUser0/sky-runner.git /opt/sky-runner-setup && cd /opt/sky-runner-setup
   sudo SKY_SECRETS_DIR=/etc/sky-runner/secrets ./scripts/init-secrets.sh ~/app.private-key.pem
   sudo cat /etc/sky-runner/secrets/webhook_secret      # untuk pengaturan GitHub App
   sudo cat /etc/sky-runner/secrets/dashboard_password  # password konsol web
   ```

2. **Buat service**: Project → Create Service → **Compose**. Sumber: Git, repo `https://github.com/UnknowUser0/sky-runner.git`, branch `main` (atau tag rilis), Compose Path `./docker-compose.yml`. Pilih tipe Docker Compose, bukan Stack (secret file 0400 hanya berlaku di Compose biasa).
3. **Environment** (tab Environment; Dokploy menulisnya ke `.env` di sebelah compose file, dan compose membacanya untuk `${...}`):

   ```env
   SKY_VERSION=0.1.0
   SKY_PUBLIC_URL=https://runner.contoh.com
   GITHUB_APP_ID=123456
   SKY_SECRETS_DIR=/etc/sky-runner/secrets
   ```

   Opsional: `SKY_HTTP_PORT` bila port 8080 di host sudah dipakai aplikasi lain (port ini hanya di 127.0.0.1 dan tidak dibutuhkan Traefik).
4. **Label runner** (opsional, bila ingin mengubah `config/labels.yaml`): Advanced → Mounts → File Mount bernama `labels.yaml` berisi salinan `config/labels.yaml`, lalu tambahkan `SKY_LABELS_FILE=../files/labels.yaml` di Environment. Tanpa ini, file dari repo yang dipakai.
5. **Domain**: tab Domains → Add Domain → service `controller`, port `8080`, HTTPS dengan Let's Encrypt. Isi host yang sama dengan `SKY_PUBLIC_URL`.
6. **Deploy**, lalu cek log service `controller` (harus ada `controller berjalan`). Buka `SKY_PUBLIC_URL`, masuk, dan lanjutkan ke §5b untuk menambah host.

Catatan:

- Dokumentasi Dokploy menyarankan File Mount (`../files/...`) daripada path absolut di host. Secret tetap memakai path absolut karena File Mount tidak bisa mengatur mode 0400 dan pemilik uid yang diperiksa controller dan Postgres.
- Upgrade: ubah `SKY_VERSION` di Environment, lalu Deploy. `docker-compose.yml` tidak punya bagian `build`, jadi Dokploy selalu menarik image rilis dari GHCR.
- Traefik Dokploy menyambung ke controller dari jaringan Docker (alamat privat), jadi `X-Forwarded-For` darinya dipercaya tanpa pengaturan tambahan.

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
| Google Compute Engine | Buat instance dengan `--enable-nested-virtualization` (hanya CPU Intel, seri tertentu) |
| Microsoft Azure | Seri yang mendukung nested virtualization (umumnya Dv3/Ev3 ke atas) |
| AWS EC2 | Instance `*.metal` adalah bare metal dan paling aman. Dukungan nested virtualization di instance non-metal: perlu dicek ulang |
| Hetzner, OVH, dll. | Server dedicated = bare metal (disarankan). VPS biasanya tidak meneruskan VT-x |

Semua nama seri dan flag di tabel ini perlu dicek ulang ke dokumentasi provider, karena sering berubah.

### 6.5 Penalti performa

Di nested virtualization, setiap VM exit dari guest Firecracker ditangani dua lapis hypervisor. Dampaknya:

- Boot microVM lebih lambat.
- Workload berat syscall, I/O disk, dan jaringan (misalnya `docker build`, `npm install`) bisa jauh lebih lambat daripada bare metal.
- CPU-bound murni (kompilasi) biasanya paling sedikit terdampak.

Angka pastinya bergantung hypervisor dan CPU; ukur sendiri dengan workflow nyata sebelum produksi. Isolasinya juga bergantung pada hypervisor lapis luar, yang di luar kendali sky-runner.

## 7. Troubleshooting

| Gejala | Penyebab umum | Langkah |
|---|---|---|
| Controller restart terus, log `mode ... terlalu terbuka` | File secret bisa dibaca semua user | `sudo ./scripts/init-secrets.sh` |
| Controller log `secret ... permission denied` | Pemilik file salah | `sudo ./scripts/init-secrets.sh` (mengatur uid 65532/999) |
| Recent Deliveries `502`/`504`, atau konsol tidak terbuka | Reverse proxy tidak menjangkau controller | `curl http://127.0.0.1:8080/healthz` di host control plane; cek alamat upstream proxy (§3) |
| Login konsol ditolak `origin ditolak` | Proxy mengganti header Host dan `SKY_PUBLIC_URL` tidak cocok dengan alamat di browser | Samakan `SKY_PUBLIC_URL` dengan alamat yang dibuka, atau teruskan header Host di proxy |
| Perintah di modal Tambah host memakai alamat yang salah | `SKY_PUBLIC_URL` kosong atau salah | Isi `SKY_PUBLIC_URL`, lalu `docker compose up -d controller` |
| Modal tetap di "Host terdaftar" lebih dari 15 menit | Agent belum selesai mengunduh base image, atau gagal | `journalctl -u sky-agent -f` di mesin agent |
| Recent Deliveries `401` | Webhook secret berbeda | Samakan isi `secrets/webhook_secret` dengan pengaturan App |
| Job tetap `queued` di GitHub | Label salah ketik, kuota habis, fork ditolak, belum ada host agent | `docker compose logs controller | grep job`; alasan penolakan tercatat di field `reason` |
| `generate-jitconfig gagal` 403 | Izin App kurang, atau App belum di-install di repo/org itu | Cek §4.2, lalu terima permintaan izin baru di halaman instalasi |
| `generate-jitconfig gagal` 404 | Repo/org tidak bisa dijangkau App | Pastikan repo termasuk dalam instalasi |
| Log agent: `base image belum siap, coba lagi 30 detik` | rilis versi itu belum ada, URL salah, atau mesin agent tidak bisa menjangkau github.com | cek `SKY_VERSION`/`SKY_BASE_IMAGE_*` di control plane dan koneksi keluar mesin agent |
| Skrip pemasang agent: `401` saat mengunduh artefak | join token salah, kedaluwarsa (1 jam), atau sudah dipakai | buat token baru dari konsol |
| Skrip pemasang agent: `--controller harus https://` | `SKY_PUBLIC_URL` berisi http:// | Pakai alamat https dari reverse proxy. Untuk uji lokal saja: tambahkan `--allow-http` |
| `sky-agent`: `pindah ke cgroup leaf` | Unit tanpa `Delegate=yes` atau cgroup v1 | Pasang ulang unit dari `deploy/`; host harus cgroup v2 |
| VM boot tetapi job tidak pernah jalan, log agent `serve_jit` timeout | Guest tidak bisa mengambil JIT lewat vsock, atau kernel guest tanpa vsock | Lihat `/var/lib/sky-runner/logs/<id>.log` (konsol guest) |
| Job jalan tetapi tidak bisa mengunduh apa pun | Trafik VM dijatuhkan chain FORWARD Docker, atau uplink salah | `sudo iptables -L DOCKER-USER -n` harus berisi aturan `srh+`; cek `SKY_UPLINK` |
