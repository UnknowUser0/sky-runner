# Instalasi sky-runner

Status: **tahap 3**. Bagian control plane (Caddy, controller, Postgres) dan GitHub App sudah bisa diikuti. Bagian host agent dan image builder dilengkapi di tahap 4 dan 5.

## 1. Prasyarat

- Mesin x86_64 **bare metal**, atau VM dengan **nested virtualization aktif** (§6).
- **Bukan** container sistem: LXC, LXD, Proxmox CT, OpenVZ, Docker. `preflight.sh` menolaknya.
- Debian 12 (disarankan, host kernel 6.1 divalidasi Firecracker) atau Ubuntu 24.04 LTS (best effort).
- Docker Engine + Compose plugin, systemd, nftables, iproute2, e2fsprogs.
- Domain publik yang A/AAAA record-nya mengarah ke IP host, port **80** dan **443** terbuka dari internet.

```bash
sudo apt-get update && sudo apt-get install -y nftables iproute2 e2fsprogs git
# Docker: ikuti https://docs.docker.com/engine/install/ (paket docker-ce + docker-compose-plugin)
```

## 2. Ambil kode dan cek mesin

```bash
git clone <repo> sky-runner && cd sky-runner
sudo ./scripts/preflight.sh
```

Semua item harus `PASS` atau `WARN`. Arti WARN yang umum:

| WARN | Arti |
|---|---|
| kernel di luar daftar validasi Firecracker | Ubuntu 24.04 (6.8). Biasanya berjalan; laporkan bila ada masalah boot VM |
| berjalan di VM dengan nested virtualization | Didukung, tetapi lebih lambat (§6.4) |
| RAM < 16 GiB / disk < 100 GiB | Kapasitas kecil: hanya sedikit VM paralel |

Untuk host yang hanya menjalankan control plane (multi-host), pakai `./scripts/preflight.sh --role controller`.

## 3. DNS dan TLS

1. Buat record `A` (dan `AAAA` bila ada IPv6) untuk domain, misalnya `runner.contoh.com`, ke IP publik host.
2. Pastikan port 80 dan 443 tidak diblok firewall/security group. Caddy memakai port 80 untuk challenge ACME HTTP-01 dan redirect, port 443 untuk webhook.
3. Kalau domain lewat Cloudflare dengan proxy (awan oranye), set SSL/TLS mode ke **Full (strict)**, atau matikan proxy untuk record ini. Mode Flexible membuat redirect loop.

Sertifikat diambil otomatis saat `docker compose up` pertama. Cek dengan `docker compose logs caddy`.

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

## 5. Jalankan control plane

```bash
cp .env.example .env
nano .env        # SKY_DOMAIN, ACME_EMAIL, GITHUB_APP_ID
docker compose up -d
docker compose ps                # semua service healthy
docker compose logs -f controller
```

Cek konfigurasi dari sisi controller:

```bash
docker compose exec controller /sky-runner doctor
```

`doctor` menandai FAIL "host agent" sampai langkah 5b selesai; itu wajar.

Dashboard: `https://<SKY_DOMAIN>/dashboard` (user `admin`, password: `sudo cat secrets/dashboard_password`). Dashboard hanya-baca. Untuk mematikannya, kosongkan file itu (`sudo truncate -s 0 secrets/dashboard_password`) lalu `docker compose up -d controller`; `/dashboard` akan menjawab 404.

Uji webhook: di halaman App → **Advanced → Recent Deliveries**, kirim ulang event `ping`. Respon harus `200`. Respon `401` berarti webhook secret di GitHub berbeda dengan `secrets/webhook_secret`.

## 5b. Pasang host agent

Base image VM (kernel + rootfs) dibuat sekali. Build pertama mengompilasi kernel, jadi butuh waktu (bergantung CPU, umumnya belasan sampai puluhan menit) dan beberapa GB ruang untuk cache build Docker:

```bash
docker compose --profile build run --rm image-builder
ls -lh /var/lib/sky-runner/images        # vmlinux, rootfs.ext4, software-list.txt
```

Rebuild (misalnya setelah mengubah `image/packages.txt` atau menaikkan versi runner): `docker compose --profile build build image-builder` lalu jalankan perintah di atas lagi. Rollback base image: salin `*.prev` menimpa file aktif; VM baru memakai versi itu.

Lalu pasang agent sebagai systemd service. Skrip ini menjalankan preflight, mengunduh Firecracker + jailer (versi dipin, checksum diverifikasi), membangun `sky-agent` lewat `docker build` (tanpa Docker socket di container), memasang unit systemd, dan mendaftarkan host ke controller dengan token sekali pakai:

```bash
sudo ./scripts/install-agent.sh --join "$(docker compose exec controller /sky-runner host join-token)"
journalctl -u sky-agent -f
```

Konfigurasi agent ada di `/etc/sky-runner/agent.env` (contoh: [`deploy/agent.env.example`](../deploy/agent.env.example)): cadangan CPU/RAM/disk untuk host, subnet VM, DNS guest, dan allowlist/denylist egress. Setelah mengubahnya: `sudo systemctl restart sky-agent`.

Upgrade: `git pull && sudo ./scripts/install-agent.sh`. Rollback ke binary sebelumnya: `sudo ./scripts/install-agent.sh --rollback`. Semua VM yang sedang berjalan dihentikan saat agent restart.

Host tambahan (multi-host): clone repo di host itu, jalankan `preflight.sh --role agent`, lalu `install-agent.sh --join <token> --controller https://<domain-controller>`. Token dibuat di host controller.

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
| Caddy gagal ambil sertifikat | DNS belum mengarah, port 80/443 tertutup, proxy Cloudflare | Cek `dig +short <domain>`, firewall, §3 |
| Recent Deliveries `401` | Webhook secret berbeda | Samakan isi `secrets/webhook_secret` dengan pengaturan App |
| Job tetap `queued` di GitHub | Label salah ketik, kuota habis, fork ditolak, belum ada host agent | `docker compose logs controller | grep job`; alasan penolakan tercatat di field `reason` |
| `generate-jitconfig gagal` 403 | Izin App kurang, atau App belum di-install di repo/org itu | Cek §4.2, lalu terima permintaan izin baru di halaman instalasi |
| `generate-jitconfig gagal` 404 | Repo/org tidak bisa dijangkau App | Pastikan repo termasuk dalam instalasi |
| `sky-agent` gagal start: `base image belum ada` | image-builder belum dijalankan | §5b |
| `sky-agent`: `pindah ke cgroup leaf` | Unit tanpa `Delegate=yes` atau cgroup v1 | Pasang ulang unit dari `deploy/`; host harus cgroup v2 |
| VM boot tetapi job tidak pernah jalan, log agent `serve_jit` timeout | Guest tidak bisa mengambil JIT lewat vsock, atau kernel guest tanpa vsock | Lihat `/var/lib/sky-runner/logs/<id>.log` (konsol guest) |
| Job jalan tetapi tidak bisa mengunduh apa pun | Trafik VM dijatuhkan chain FORWARD Docker, atau uplink salah | `sudo iptables -L DOCKER-USER -n` harus berisi aturan `srh+`; cek `SKY_UPLINK` |
