# sky-runner

[English](README.md) | **Bahasa Indonesia**

Self-hosted **ephemeral GitHub Actions runner**: setiap job berjalan di microVM Firecracker baru yang dihapus begitu job selesai. Kamu cukup menulis:

```yaml
jobs:
  build:
    runs-on: sky-runner-medium
```

Tanpa `config.sh`, tanpa registration token manual, tanpa runner yang hidup terus. Job sky-runner tidak memakai menit runner GitHub-hosted.

**Siapa mengerjakan apa.** Ada satu GitHub App per control plane (milik operator). Pengguna cukup *memasang App itu* dan menulis `runs-on`; mereka tidak membuat GitHub App dan tidak menjalankan server. Operator menjalankan control plane, mengisi GitHub App di dashboard sekali, dan menambah host agent sebanyak yang dibutuhkan ([docs/install.md §0](docs/install.md#0-garis-besar)).

> **Status: rilis [v0.13.0](https://github.com/UnknowUser0/sky-runner/releases/tag/v0.13.0) (pra-produksi).** Job Go dan UI pada [CI proyek ini](https://github.com/UnknowUser0/sky-runner/actions/workflows/ci.yml) berjalan di sky-runner sejak 21 Desember 2026. **Uji end-to-end resmi**, termasuk uji isolasi antar-VM ([test/e2e](test/e2e/README.md)), **belum tercatat**, dan image ARM64 belum pernah dijalankan di mesin ARM. Lihat [Roadmap](#roadmap).

## Cara kerja

```mermaid
flowchart LR
  GH[GitHub] -- webhook workflow_job --> CD[reverse proxy TLS<br/>milikmu / Dokploy]
  CD --> CT[controller Go]
  CT <--> PG[(PostgreSQL)]
  CT <-. cache .-> RD[(Redis)]
  CT -- JIT runner config --> GH
  AG[host agent<br/>systemd] -- claim job --> CD
  AG -- jailer --> VM1[microVM job A]
  AG -- jailer --> VM2[microVM job B]
  VM1 -- runner ephemeral --> GH
```

1. GitHub mengirim webhook `workflow_job` (queued) ke sky-runner. Signature HMAC diverifikasi, delivery duplikat diabaikan.
2. Controller memvalidasi label `sky-runner*` dan kuota tenant, lalu memasukkan permintaan ke antrean Postgres.
3. Host agent meminta pekerjaan sesuai kapasitas bebasnya; controller memutuskan host mana yang boleh mengambilnya (kapasitas dihitung controller, host paling lengang lebih dulu) dan agent membuat microVM lewat Firecracker jailer. Satu host menjalankan banyak VM sekaligus selama sumber dayanya cukup, dan host bisa ditambah tanpa batas.
4. Controller meminta JIT runner config ke GitHub, agent mengirimkannya ke VM lewat vsock.
5. Runner di VM mengambil satu job, lalu VM dihancurkan beserta disk, jaringan, dan cgroup-nya.

Detail: [docs/architecture.md](docs/architecture.md). Model keamanan: [docs/security-model.md](docs/security-model.md).

## Prasyarat dan batasan

| | |
|---|---|
| Mesin | **Bare metal**, atau VM dengan **nested virtualization aktif** dan `/dev/kvm` tersedia. WSL2 bisa untuk uji coba ([docs/install.md §6.6](docs/install.md#66-wsl2)) |
| **Tidak didukung** | Container sistem: LXC, LXD, Proxmox CT, OpenVZ, Docker. Tidak ada `/dev/kvm` yang layak dan isolasinya lemah. Preflight akan menolak |
| OS host | Debian 12 (kernel 6.1, divalidasi Firecracker) atau Ubuntu 24.04 LTS (kernel 6.8, best effort) |
| Arsitektur | x86_64 (menjalankan image x64, dan ARM64 lewat emulasi) atau aarch64 (image ARM64 saja) |
| Software | Control plane: mesin x86_64 dengan Docker Engine dan Compose 2.23.1 atau lebih baru (image rilis hanya `linux/amd64`), atau Dokploy. Host agent: systemd, nftables, iproute2, e2fsprogs (dipasang skrip, tanpa Docker) |
| Jaringan | Domain publik dengan reverse proxy ber-TLS milikmu (nginx, Caddy, Traefik, Dokploy) ke controller `:8080` |
| Sumber daya | Minimal 4 GiB RAM dan 20 GiB disk; disarankan ≥ 16 GiB RAM dan ≥ 100 GiB disk |

Non-goals v1: runner macOS/iOS dan Windows, GPU, dan CI selain GitHub Actions, Gitea Actions, dan GitLab CI. Image guest jauh lebih kecil dari `ubuntu-latest`; lihat [docs/limitations.md](docs/limitations.md).

## Quickstart

Image controller, `sky-agent`, dan base image VM dibangun CI dan diambil dari rilis, jadi tidak ada kompilasi di server. Base image diunduh langsung oleh setiap host agent, sekali per versi, dan hanya image yang dipilih untuk host itu di konsol. Agent dan base image punya nomor versi sendiri, jadi memperbarui control plane saja tidak mengubah host.

Di server hanya `SKY_PUBLIC_URL` (dan `POSTGRES_PASSWORD`) yang diisi. Sisanya dilakukan di browser.

```bash
# 1. Mesin control plane (tanpa KVM):
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
cp .env.example .env && nano .env        # SKY_PUBLIC_URL=https://runner.contoh.com (POSTGRES_PASSWORD boleh kosong, diisi skrip)
sudo ./scripts/install-controller.sh     # Docker, control plane di 127.0.0.1:8080 (POSTGRES_PASSWORD diisi acak bila kosong)

# 2. Arahkan reverse proxy ber-TLS milikmu (https://runner.contoh.com) ke 127.0.0.1:8080.
```

Skrip itu untuk Debian dan Ubuntu. Di distro lain, atau bila Docker kamu kelola sendiri, pakai Docker Compose langsung. Cukup dua file ([docs/install.md §5a](docs/install.md#5a-docker-compose-tanpa-skrip)):

```bash
mkdir -p ~/sky-runner && cd ~/sky-runner    # docker butuh sudo kecuali user-mu ada di grup docker
curl -fsSLo docker-compose.yml https://raw.githubusercontent.com/UnknowUser0/sky-runner/v0.13.0/docker-compose.yml
curl -fsSLo .env https://raw.githubusercontent.com/UnknowUser0/sky-runner/v0.13.0/.env.example && chmod 600 .env
nano .env                                # isi SKY_PUBLIC_URL dan POSTGRES_PASSWORD (mis. openssl rand -hex 24)
docker compose config -q && docker compose pull && docker compose up -d --wait
curl -fsS http://127.0.0.1:8080/healthz  # ok
```

3. **Buka `https://runner.contoh.com`** (atau `http://localhost:8080` untuk mencoba). Database masih kosong, jadi kamu diarahkan ke halaman **Buat akun super admin**, lalu masuk ke dashboard.
4. **Menu Pengaturan, Aplikasi**: untuk GitHub, buat GitHub App di GitHub dengan menyalin Webhook URL, Callback URL, dan Webhook secret yang sudah tersedia, lalu isi App ID dan tempel private key. Tersimpan terenkripsi di database ([docs/install.md §4](docs/install.md#4-menghubungkan-github-app-dari-dashboard)).
5. **Mesin → Host → Tambah host**: modal menampilkan satu perintah untuk mesin agent (ber-KVM, tanpa Docker) dan menunggu sampai agent online. Setelah itu pilih image yang boleh dijalankan; tanpa image, host tidak menerima job:

```bash
curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --controller https://runner.contoh.com --join srj_...
```

6. **Pengguna** memasang GitHub App itu di akun/organisasinya (tautan instalasi ada di dashboard) dan menulis `runs-on: sky-runner-medium`.

Mau lebih banyak kapasitas? Ulangi langkah 5 di mesin ber-KVM lain (satu perintah per host). Tidak ada konfigurasi tambahan di controller; lihat [docs/install.md §5d](docs/install.md#5d-menambah-host-sebanyak-banyaknya).

Memakai **Dokploy**: deploy `docker-compose.yml` repo ini sebagai service Compose, isi `SKY_PUBLIC_URL` dan `POSTGRES_PASSWORD` di Environment, lalu tambahkan domain ke service `controller` port 8080. Langkahnya di [docs/install.md §5c](docs/install.md#5c-control-plane-di-dokploy). Semua variabel `.env` dijelaskan di [§5e](docs/install.md#5e-referensi-variabel-env).

Panduan lengkap (peran, GitHub App, reverse proxy, Compose tanpa skrip, Dokploy, variabel `.env`, banyak host, nested virtualization per platform, troubleshooting): [docs/install.md](docs/install.md).

## Label

Label `runs-on`, ukuran VM, dan OS-nya (Ubuntu 26.04 atau Debian 13) diatur di konsol (Mesin → Label): tambah, ubah, atau hapus tanpa rebuild. [`config/labels.yaml`](config/labels.yaml) hanya mengisi daftar awal.

| Label | vCPU | RAM | Disk scratch |
|---|---|---|---|
| `sky-runner-small` | 2 | 4 GiB | 20 GiB |
| `sky-runner-medium` | 4 | 8 GiB | 40 GiB |
| `sky-runner-large` | 8 | 16 GiB | 80 GiB |

Contoh workflow:

```yaml
name: ci
on: [push]
jobs:
  test:
    runs-on: sky-runner-medium
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@v7
      - run: docker build -t app .   # Docker berjalan di dalam VM, bukan di host
      - run: docker run --rm app make test
```

## Operasional sehari-hari

Perintah admin dijalankan di container controller (pakai koneksi database dan secret yang sama, tanpa API admin terpisah):

```bash
alias sky='docker compose exec controller /sky-runner'
sky status                     # antrean, VM, host, kapasitas
sky jobs --limit 20            # job terbaru beserta VM dan host-nya
sky logs 123456789             # riwayat VM untuk satu job
sky hosts                      # host agent, VM, dan vCPU terpakai
sky hosts drain <nama>         # berhenti menerima job baru (VM berjalan dibiarkan selesai); undrain membukanya lagi
sky hosts revoke <nama>        # cabut host sepenuhnya
sky tenants                    # kuota dan pemakaian per instalasi GitHub App
sky tenants set 4242 --max-parallel 8 --max-minutes-per-day 1200   # menimpa limit global untuk tenant ini
sky doctor                     # cek secret, labels, database, host, GitHub App
```

- **Dashboard web** (Svelte, di-embed di controller): alamat `SKY_PUBLIC_URL`. Saat database masih kosong, halaman pertama adalah pembuatan akun super admin. Menu Pengaturan, Aplikasi (tab GitHub, GitLab, dan Gitea) menampilkan Webhook URL, Callback URL, dan Webhook secret untuk disalin, lalu App ID dan private key diisi di sana (disimpan terenkripsi di database). Semuanya juga tersedia sebagai API JSON di `/api/v1`. Ringkasan antrean dan host, daftar job dan siklus VM-nya, tambah host (modal berisi perintah pemasangan sekali jalan yang menunggu sampai agent online), cabut host, ubah limit tenant. Konsol punya dua workspace: **admin** (ringkasan dengan grafik beban yang bisa digeser, host, job, tenant, limit global yang bisa dinonaktifkan satu per satu, pengguna, pengaturan GitHub App) dan **user** (diundang admin lewat email, membuat password, mengaitkan GitHub, memilih repo atau organisasi, melihat label yang bisa dipakai, riwayat job, dan pemakaian). Login memakai email; password minimal 8 karakter dengan huruf kecil, kapital, angka, dan simbol. Halaman notifikasi untuk admin (host mati, versi baru, pengguna baru) dan pengguna (job gagal atau ditolak, kuota hampir habis, runner gagal). Tema siang dan malam, tanpa aset eksternal.
- **Sandbox (opsional, mati secara bawaan):** pengguna membuat VM Linux yang tidur sendiri saat tidak dipakai, dengan terminal di browser, membagikan port HTTP lewat Cloudflare, dan masuk lewat SSH dengan `sky-sbx`. Admin mengatur jatahnya di Mesin → Sandbox.
- **Pembaruan:** control plane mengecek rilis terbaru di GitHub tiap menit (tiap lima menit bila GitHub App belum dipasang di akun mana pun). Bila ada versi baru, konsol yang terbuka langsung menandai menu Pengaturan; halaman Pembaruan memuat detail versi, catatan perubahan, dan cara memperbarui. Tidak ada yang dipasang otomatis.
- **Metrics:** `/metrics` format Prometheus di port 9100 controller, hanya di jaringan internal Compose (tidak dipublikasikan dan tidak lewat reverse proxy).
- **Prometheus + Grafana (opsional):** `docker compose --profile monitoring up -d`. Grafana hanya mendengarkan di `127.0.0.1:3000`; buka lewat `ssh -L 3000:127.0.0.1:3000 <host>`, user `admin`, password dari `GRAFANA_ADMIN_PASSWORD` di `.env`. Dashboard "sky-runner" sudah terpasang.

## Keamanan singkat

- Satu job = satu microVM baru; batas isolasi adalah hypervisor, bukan container.
- Tidak ada service yang me-mount `docker.sock`. Docker di workflow memakai dockerd milik VM.
- VM tidak bisa menjangkau host, VM lain, jaringan privat, atau metadata cloud (`169.254.169.254`).
- Secret GitHub App hanya dipegang controller dan disimpan terenkripsi di database. Kuncinya ada di `.env`.
- Job dari fork PR di repo publik ditolak secara default.

Laporkan kerentanan lewat [SECURITY.md](SECURITY.md), bukan issue publik.

## Pengembangan

```bash
go test ./...                     # unit test + cek statis docker-compose.yml
go test -race ./internal/...
# integration test dengan Postgres nyata (database kosong):
SKY_TEST_DATABASE_URL='postgres://user:pass@127.0.0.1:5432/skytest?sslmode=disable' go test -p 1 ./...
shellcheck scripts/*.sh
```

Satu pipeline (`.github/workflows/ci.yml`), alur trunk-based tanpa branch `develop`: feature branch → PR → `ci-ok` hijau → squash merge ke `main`; tag `v*` → CI dijalankan ulang → build controller dan `sky-agent`, plus base image VM hanya bila `image/VERSION` baru → rilis GitHub lengkap dengan checksum dan attestation. PR yang hanya mengubah dokumen melewati CI. `main` hanya bisa diubah lewat PR dengan `ci-ok` hijau, dan CI untuk PR dari luar menunggu persetujuan pemelihara. Panduan kontribusi: [CONTRIBUTING.md](CONTRIBUTING.md).

## Roadmap

| Tahap | Isi | Status |
|---|---|---|
| 1 | Desain, security model, ADR | selesai |
| 2 | Skeleton repo, preflight, Compose, skema Postgres, README awal | selesai |
| 3 | Controller: webhook, antrean, scheduler, JIT config, kuota | selesai |
| 4 | Host agent + lifecycle microVM | selesai |
| 5 | Guest image + base image (dibangun CI rilis) | selesai |
| 6 | CLI, konsol web, observability | selesai |
| 7 | Hardening, uji isolasi, dokumentasi final, release checklist | selesai; uji e2e resmi belum tercatat |
| 8 | Layanan bersama: GitHub App milik operator, install cukup `.env` ringkas (compose tanpa path host), penempatan VM oleh controller, drain host | selesai (v0.3.1); belum ada host milik tenant |
| 9 | Image ARM64 dan Debian, beberapa disk per host, sandbox, `sky-sbx` | selesai (v0.4.7 sampai v0.9.0); ARM64 belum diuji di mesin ARM |

## FAQ

**Kenapa tidak bisa di LXC/Proxmox CT?** Firecracker butuh `/dev/kvm`. Di container sistem, `/dev/kvm` biasanya tidak ada atau hanya di-passthrough dari host, dan container itu sendiri berbagi kernel dengan host. Isolasi multi-tenant jadi bergantung pada container, padahal tujuan sky-runner adalah isolasi hypervisor.

**Bisa di VM cloud?** Bisa bila provider mendukung nested virtualization dan `/dev/kvm` muncul di dalam VM. Ada penalti performa (boot dan I/O lebih lambat). Panduan per platform ada di [docs/install.md](docs/install.md#6-nested-virtualization).

**Kenapa host agent tidak di Docker Compose?** Agent harus root, menulis cgroup host, membuat netns dan aturan nftables. Di container, hasilnya praktis tetap privileged dan lebih sulit diaudit. Lihat [ADR-0003](docs/adr/0003-agent-systemd-not-container.md).

**Apakah job yang ditolak kuota dibatalkan di GitHub?** Tidak. sky-runner tidak menyediakan runner untuknya, jadi job tetap `queued` di GitHub sampai GitHub membatalkannya. Alasannya terlihat di log controller dan `sky-runner jobs`.

## Dokumentasi

- [Arsitektur](docs/architecture.md)
- [Security model](docs/security-model.md)
- ADR: [Firecracker](docs/adr/0001-firecracker-vs-cloud-hypervisor.md), [antrean Postgres](docs/adr/0002-postgres-queue.md), [agent systemd](docs/adr/0003-agent-systemd-not-container.md), [lisensi](docs/adr/0004-license-apache-2.md), [tanpa reverse proxy bawaan](docs/adr/0005-no-bundled-reverse-proxy.md), [GitHub App operator dan penempatan VM](docs/adr/0006-operator-owned-app-and-placement.md)
- [Instalasi](docs/install.md)
- [Batasan dan perbedaan dengan ubuntu-latest](docs/limitations.md)
- [Uji e2e](test/e2e/README.md)
- [Operasional: monitoring, backup, upgrade, rollback, kapasitas, runbook](docs/operations.md)
- [Kebijakan keamanan](SECURITY.md), [panduan kontribusi](CONTRIBUTING.md), dan [cara menerjemahkan konsol](docs/translating.md)

## Lisensi

Apache-2.0, lihat [LICENSE](LICENSE), [NOTICE](NOTICE), dan [ADR-0004](docs/adr/0004-license-apache-2.md).
