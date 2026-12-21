# Arsitektur sky-runner

Status: **disetujui untuk implementasi** (tahap 1 selesai 2026-12-21). Dokumen ini menjadi acuan tahap 2 sampai 7. Bagian bertanda **(perlu dicek ulang)** adalah fakta eksternal yang belum bisa saya pastikan dari dokumentasi resmi.

## 1. Ringkasan

`sky-runner` menjalankan job GitHub Actions di microVM Firecracker sekali pakai. User cukup menulis `runs-on: sky-runner-medium`. Tidak ada `config.sh`, tidak ada registration token manual, tidak ada runner yang hidup terus.

Prinsip desain:

1. **Satu job = satu microVM baru.** Tidak ada reuse VM atau disk writable.
2. **Batas isolasi = hypervisor (KVM + Firecracker + jailer)**, bukan container.
3. **Komponen seminimal mungkin.** Go untuk semua service, PostgreSQL untuk state dan antrean. TLS diserahkan ke reverse proxy yang sudah dipakai operator (ADR-0005). Tanpa Redis, Kafka, atau Kubernetes.
4. **Secret GitHub App hanya hidup di controller.** Host agent dan VM tidak pernah memegangnya.

## 2. Komponen

```mermaid
flowchart LR
  GH[GitHub] -- webhook workflow_job --> C[reverse proxy TLS<br/>milik operator]
  C --> CT[controller<br/>Go]
  CT <--> PG[(PostgreSQL)]
  CT -- REST API GitHub<br/>installation token --> GH
  AG[host agent<br/>Go, systemd] -- HTTPS long-poll<br/>claim / heartbeat / laporan --> C
  AG -- jailer --> FC1[firecracker<br/>microVM job A]
  AG -- jailer --> FC2[firecracker<br/>microVM job B]
  FC1 -- runner --> GH
  FC2 -- runner --> GH
  CLI[sky-runner CLI] --> PG
```

| Komponen | Lokasi | Tanggung jawab |
|---|---|---|
| reverse proxy | **Di luar sky-runner** (nginx, Caddy, Traefik, Dokploy) | TLS dan domain, meneruskan ke controller `:8080`, batas body. Lihat ADR-0005 |
| controller | Compose (atau Dokploy), satu binary Go | Webhook handler (HMAC + idempotency, batas body 1 MiB), validasi label, kuota, antrean, endpoint claim untuk agent, JIT config, reconciler, API agent, rate limit per IP, konsol web (`/`, login password admin, sesi cookie HMAC, modal tambah host), skrip pemasang agent (`/install/agent.sh` dan file pendampingnya), unduhan `sky-agent` (`/agent/v1/artifacts`), versi base image (`/agent/v1/base-image`). `/metrics` di listener terpisah `:9100` yang tidak dipublikasikan |
| PostgreSQL | Compose | State tenant, job, host, VM, delivery webhook, event audit; antrean `SKIP LOCKED` |
| host agent | **systemd di host** (lihat ADR-0003) | Lifecycle microVM lewat jailer, netns + tap + nftables, disk scratch per job, timeout, heartbeat, pembersihan sisa |
| guest image | Artefak di `/var/lib/sky-runner/images` | Kernel + rootfs Ubuntu 24.04 berisi `actions/runner`, Docker Engine, tools umum, init `sky-guest` |
| image-builder | `image/Dockerfile`, dibangun CI rilis (atau lokal lewat profile `build`) | Membangun kernel + rootfs lewat multi-stage Docker build, tanpa Docker socket. Hasilnya aset GitHub Release yang diunduh langsung oleh setiap host agent, sekali per versi |
| CLI `sky-runner` | Binary yang sama dengan controller (subcommand), dijalankan dengan `docker compose exec controller` | `status`, `jobs`, `hosts [revoke]`, `tenants [set]`, `doctor`, `logs <job>`, `host join-token`. Membaca Postgres langsung; tidak ada API admin di jaringan |
| Prometheus + Grafana | Compose profile `monitoring` | Opsional |

Kenapa controller satu binary: deploy dan upgrade cukup satu image, tidak ada service mesh antar-komponen. Scheduler, reconciler, dan webhook handler berbagi transaksi Postgres yang sama, jadi konsistensinya mudah dijaga.

## 3. Konsep data

| Entitas | Kunci | Keterangan |
|---|---|---|
| `tenants` | `installation_id` GitHub | Satu instalasi GitHub App = satu tenant. Menyimpan kuota dan scope (repo/org) |
| `webhook_deliveries` | `X-GitHub-Delivery` (GUID) | Idempotency. Disimpan 7 hari lalu dihapus reconciler |
| `jobs` | `workflow_job.id` | Satu baris per job GitHub yang memakai label `sky-runner*` |
| `vm_requests` | id internal | **Permintaan kapasitas**: satu per job `queued` yang lolos validasi. Inilah antrean yang di-claim agent |
| `vms` | id internal (dipakai juga sebagai nama runner) | Satu microVM. Terhubung ke `vm_requests`, dan ke `jobs` setelah runner mengambil job |
| `hosts` | id internal | Host agent terdaftar: kapasitas vCPU/RAM/disk, heartbeat terakhir, versi |
| `host_join_tokens` | hash token | Token sekali pakai untuk mendaftarkan host baru |
| `labels` | nama label | Bukan tabel: label dibaca dari file konfigurasi (lihat §8) |

Kenapa ada `vm_requests` terpisah dari `jobs`: GitHub **tidak** mengikat runner JIT ke job tertentu. Runner yang terdaftar dengan label `sky-runner-medium` akan mengambil job `queued` mana pun di scope yang sama dengan label cocok. Jadi job yang memicu VM belum tentu job yang dijalankan VM itu. Pemetaan job ↔ VM yang benar baru diketahui dari webhook `workflow_job` action `in_progress`, field `runner_name`. Ini perilaku umum semua autoscaler runner (ARC, philips-labs, myshoes), bukan bug.

## 4. Alur job end-to-end

```mermaid
sequenceDiagram
  autonumber
  participant GH as GitHub
  participant CD as reverse proxy
  participant CT as controller
  participant PG as PostgreSQL
  participant AG as host agent
  participant VM as microVM (guest)

  GH->>CD: POST /webhook (workflow_job, action=queued)
  CD->>CT: forward (body ≤ 1 MiB)
  CT->>CT: verifikasi X-Hub-Signature-256 (HMAC-SHA256, constant-time)
  CT->>PG: INSERT webhook_deliveries (GUID) ON CONFLICT DO NOTHING
  alt delivery duplikat
    CT-->>GH: 200 (diabaikan)
  else baru
    CT->>CT: label sky-runner*? label dikenal? kuota tenant? kebijakan fork?
    CT->>PG: INSERT jobs + vm_requests(status=pending) dalam satu transaksi
    CT-->>GH: 202
  end

  loop long-poll tiap host
    AG->>CT: POST /agent/v1/claim (kapasitas bebas)
    CT->>PG: SELECT ... FOR UPDATE SKIP LOCKED (request yang muat)
    CT-->>AG: vm_request + ukuran (vCPU, RAM, disk, timeout)
  end

  AG->>AG: netns + veth + nftables, scratch disk, jailer + firecracker
  AG->>CT: POST /agent/v1/vms/{id}/jitconfig
  CT->>GH: POST .../actions/runners/generate-jitconfig (name=vm id, labels=[label])
  GH-->>CT: 201 {runner.id, encoded_jit_config}
  CT-->>AG: encoded_jit_config (tidak disimpan di DB, tidak di-log)
  VM->>AG: vsock connect port 7000 (sekali saja)
  AG-->>VM: encoded_jit_config, lalu listener ditutup
  VM->>GH: ./run.sh --jitconfig ... (ephemeral, satu job)
  GH->>CT: workflow_job in_progress (runner_name = vm id)
  CT->>PG: tautkan job ↔ vm, status running
  VM->>GH: hasil job
  GH->>CT: workflow_job completed
  CT->>PG: job selesai, vm → stopping
  AG->>CT: heartbeat menerima perintah destroy (atau VM poweroff sendiri)
  AG->>AG: kill firecracker, hapus chroot, scratch disk, tap, netns, cgroup
  AG->>CT: laporan destroyed (+ durasi, exit)
```

Catatan alur:

- **JIT diminta setelah VM siap boot, bukan saat webhook masuk.** Jendela hidup credential runner jadi sependek mungkin, dan kalau boot gagal tidak ada runner yatim di GitHub.
- **Nama runner = id VM** (`sr-<host>-<ulid>`). Ini yang membuat webhook `in_progress` bisa dipetakan ke VM.
- **VM berakhir lewat dua jalur**: guest melakukan `poweroff` setelah `run.sh` keluar (jalur normal, tidak menunggu webhook), atau controller memerintahkan destroy (webhook `completed`/cancel, timeout, kuota). Jalur mana pun yang lebih dulu, agent membersihkan semuanya.
- **Agent hanya melakukan koneksi keluar** ke controller. Host tidak membuka port masuk untuk agent, jadi multi-host di balik NAT tetap bisa.

## 5. State machine

### 5.1 vm_request

```mermaid
stateDiagram-v2
  [*] --> pending: webhook queued lolos validasi
  [*] --> rejected: label/kuota/fork ditolak
  pending --> claimed: agent claim
  claimed --> fulfilled: VM dibuat
  claimed --> pending: agent mati sebelum VM dibuat (lease habis)
  pending --> expired: tidak ter-claim dalam 24 jam
  pending --> cancelled: webhook completed/cancelled sebelum diproses
  fulfilled --> [*]
  rejected --> [*]
  expired --> [*]
  cancelled --> [*]
```

### 5.2 vms

```mermaid
stateDiagram-v2
  [*] --> provisioning: agent mulai
  provisioning --> booting: firecracker InstanceStart OK
  provisioning --> failed: error setup
  booting --> ready: jitconfig terkirim lewat vsock
  booting --> failed: boot timeout
  ready --> running: webhook in_progress (runner_name cocok)
  ready --> stopping: idle timeout (tidak ada job diambil)
  running --> stopping: guest poweroff / webhook completed / job timeout
  failed --> stopping
  stopping --> destroyed: semua sumber daya host bersih
  destroyed --> [*]
```

`stopping → destroyed` hanya terjadi setelah agent memverifikasi tidak ada proses, tap, netns, cgroup, chroot, dan file scratch yang tersisa. Kalau runner masih terdaftar di GitHub (misal VM mati sebelum mengambil job), controller memanggil `DELETE .../actions/runners/{runner_id}`.

### 5.3 jobs

`queued → running → completed (success|failure|cancelled|skipped)`, plus `rejected` (tidak pernah di-provision, alasan tersimpan) dan `orphaned` (kita kehilangan jejaknya, diperbaiki reconciler dengan query ke API GitHub).

## 6. Scheduler

Model **pull**: agent meminta pekerjaan sesuai kapasitas bebasnya, controller memilih dengan `SELECT ... FOR UPDATE SKIP LOCKED`.

```sql
-- sketsa; versi final di migrasi tahap 2
SELECT r.id FROM vm_requests r
JOIN tenants t ON t.installation_id = r.installation_id
WHERE r.status = 'pending'
  AND r.vcpu <= $free_vcpu AND r.mem_mib <= $free_mem
ORDER BY r.created_at
LIMIT 1
FOR UPDATE OF r SKIP LOCKED;
```

- Kenapa pull: tidak butuh koneksi controller → host, tidak butuh state kapasitas yang bisa basi di controller, dan agent yang mati otomatis berhenti menerima kerja.
- Fairness antar-tenant v1: FIFO + batas `max_parallel` per tenant. Saat claim, baris tenant di-lock (`FOR UPDATE`) supaya dua host yang claim bersamaan tidak sama-sama melewati batas.
- Repo publik dengan fork dilarang: request ditahan (`admitted = false`) sampai reconciler mengecek workflow run ke API GitHub (security-model §7).
- VM yang gagal sebelum boot membuat request diantrekan ulang, maksimal 3 percobaan. `// ponytail: FIFO global bisa membuat tenant besar menunda tenant kecil -> ganti ORDER BY dengan round-robin per tenant (window function) bila ada keluhan.`
- Claim punya **lease 90 detik**. Kalau agent tidak melaporkan VM `provisioning` sebelum lease habis, reconciler mengembalikan request ke `pending`.
- Overcommit: v1 **tidak** overcommit vCPU/RAM. Kapasitas host = total dikurangi cadangan host (default 2 vCPU, 2 GiB), dapat dikonfigurasi.

## 7. Kuota

Per tenant (installation):

| Kuota | Default | Dicek kapan |
|---|---|---|
| `max_parallel` | 4 VM | Saat claim (VM aktif milik tenant) |
| `max_jobs_per_day` | 200 | Saat webhook `queued` |
| `max_minutes_per_day` | 600 | Saat webhook `queued` (menit terpakai hari ini, zona UTC) |
| `max_job_timeout` | 360 menit | Dipaksakan agent (kill VM) |

Batas penting yang harus jujur didokumentasikan: sky-runner **tidak bisa menolak job di sisi GitHub**. Job yang ditolak tetap berstatus `queued` di GitHub sampai GitHub sendiri membatalkannya (24 jam untuk self-hosted). Alasan penolakan terlihat di `sky-runner jobs` dan log controller. Opsi membatalkan workflow run lewat API (butuh izin Actions write) dicatat sebagai fitur opsional, default mati, karena memperluas izin App.

Karena runner JIT bisa mengambil job selain yang memicunya (§3), menit dihitung dari VM yang benar-benar berjalan (`vms.started_at..stopped_at`) per tenant. Runner hanya terdaftar di scope tenant itu, jadi tidak mungkin mengambil job tenant lain.

## 8. Label dan ukuran

Label dibaca dari `config/labels.yaml` (di-mount read-only ke controller), bukan hardcode, supaya bisa ditambah, diubah, dan dihapus tanpa rebuild:

```yaml
labels:
  sky-runner-small:  { vcpu: 2, memory_mib: 4096,  disk_gib: 20 }
  sky-runner-medium: { vcpu: 4, memory_mib: 8192,  disk_gib: 40 }
  sky-runner-large:  { vcpu: 8, memory_mib: 16384, disk_gib: 80 }
```

Aturan validasi:

- Hanya label dengan prefix `sky-runner` yang diproses. Job lain diabaikan (200, tidak dicatat sebagai job).
- Job dengan beberapa label (`runs-on: [self-hosted, sky-runner-medium]`) diterima selama tepat satu label `sky-runner*` dan sisanya hanya `self-hosted`, `linux`, `x64`. Label lain → `rejected: unsupported label`.
- Label `sky-runner*` yang tidak ada di konfigurasi → `rejected: unknown label`.
- Runner JIT didaftarkan dengan label itu saja. **(perlu dicek ulang)**: apakah runner JIT otomatis mendapat label default `self-hosted`, `linux`, `x64` atau hanya label yang dikirim. Ini menentukan apakah `runs-on: [self-hosted, sky-runner-medium]` tetap cocok.
- Reload konfigurasi: kirim `SIGHUP` ke controller atau restart container. Request yang sudah `pending` memakai ukuran saat dibuat.

## 9. Integrasi GitHub

### 9.1 GitHub App

Izin minimum (diverifikasi dari [REST API self-hosted runners](https://docs.github.com/en/rest/actions/self-hosted-runners) kecuali ditandai):

| Izin | Level | Untuk |
|---|---|---|
| Administration: write | Repository | `POST /repos/{owner}/{repo}/actions/runners/generate-jitconfig`, `DELETE /repos/{owner}/{repo}/actions/runners/{runner_id}` |
| Self-hosted runners: write | Organization | `POST /orgs/{org}/actions/runners/generate-jitconfig`, `DELETE /orgs/{org}/actions/runners/{runner_id}` |
| Actions: read | Repository | Berlangganan event `workflow_job` dan membaca workflow run untuk cek fork **(perlu dicek ulang: izin persis yang diperlukan untuk event `workflow_job`)** |
| Metadata: read | Repository | Wajib untuk semua App |

Event webhook: **Workflow job** saja.

Instalasi di **org** memakai endpoint org (runner group default `id=1`, bisa dikonfigurasi per tenant). Instalasi di **akun user** memakai endpoint repo per repo, karena akun personal tidak punya runner level akun.

Token: controller membuat JWT App (RS256, `exp` ≤ 10 menit) dari private key, lalu menukar dengan installation access token (berlaku 1 jam, di-cache di memori sampai 5 menit sebelum kedaluwarsa). Header `X-GitHub-Api-Version` diisi dari konfigurasi; dokumentasi saat ini menampilkan `2026-03-10` **(perlu dicek ulang saat implementasi)**.

### 9.2 Webhook

- Header yang dipakai: `X-GitHub-Event`, `X-GitHub-Delivery` (GUID unik), `X-Hub-Signature-256` (`sha256=` + HMAC-SHA256 hex dari body mentah, kunci = webhook secret).
- Urutan: batasi body (1 MiB, `http.MaxBytesReader` di controller, ditambah batas di reverse proxy) → hitung HMAC dari body mentah → `hmac.Equal` → baru parse JSON.
- Idempotency: `INSERT INTO webhook_deliveries (guid) ... ON CONFLICT DO NOTHING` dalam transaksi yang sama dengan efeknya. Redelivery dari GitHub tidak menggandakan VM.
- Respon cepat (< 1 detik): webhook hanya menulis ke DB. Semua kerja berat (JIT, VM) asinkron. GitHub menganggap delivery gagal kalau respon lambat.
- Field `workflow_job` yang dipakai: `id`, `run_id`, `labels`, `status`, `conclusion`, `runner_name`, `started_at`, `completed_at`, plus `repository` dan `installation.id` di level payload. **(perlu dicek ulang terhadap skema resmi saat implementasi tahap 3)**.

### 9.3 JIT runner

- Request: `name` (id VM), `runner_group_id`, `labels` (minimal 1), `work_folder` opsional. Respon `201` berisi `runner.id` dan `encoded_jit_config`.
- Di guest: `./run.sh --jitconfig "<encoded_jit_config>"`. Runner JIT bersifat ephemeral: mengambil satu job lalu deregister sendiri. Kalau proses runner mati sebelum mengambil job, registrasinya tetap ada di GitHub, jadi controller wajib menghapusnya.
- Versi runner dipin di image builder. Runner versi lama yang terlalu tua ditolak GitHub, jadi image perlu di-rebuild berkala (dicatat di operations).

## 10. Host agent dan microVM

### 10.1 Lifecycle satu VM

Implementasi: `internal/agent` (loop dan lifecycle, diuji dengan hypervisor tiruan) dan `internal/vm` (Firecracker + jailer).

1. **Slot**: setiap VM mendapat indeks unik yang menentukan uid/gid jailer (`SKY_UID_BASE + i`), CID vsock (`3 + i`), subnet `/30` dari `SKY_VM_SUBNET`, dan nama veth host `srh<i>`.
2. **Jaringan**: netns bernama id VM berisi bridge `br0` yang menyatukan `tap0` (dimiliki uid jailer) dan ujung veth `eth0`. Ujung veth lain (`srh<i>`) ada di host dengan IP gateway. Netns tidak punya routing; filter dan NAT terjadi di host (§10.3). Pasangan `(srh<i>, IP guest)` didaftarkan ke set nftables untuk mencegah spoofing.
3. **Disk**: kernel dan rootfs base di-*hard link* (mode 0444) ke chroot, plus scratch disk sparse + `mkfs.ext4` (§10.2).
4. **Jailer**: `jailer --id <id> --exec-file firecracker --uid --gid --chroot-base-dir <state>/jailer --netns /var/run/netns/<id> --cgroup-version 2 --parent-cgroup <service>/vms --cgroup cpu.max=… memory.max=… memory.swap.max=0 pids.max=256 --resource-limit no-file=1024 fsize=… -- --api-sock /api.sock`. Output konsol guest ke `<state>/logs/<id>.log`.
5. **Konfigurasi** lewat API socket: machine-config, boot-source, drive rootfs (read-only), drive scratch, network interface `tap0`, vsock, lalu `InstanceStart`. Lapor `booting`.
6. **JIT**: agent meminta JIT config ke controller, lalu mendengarkan `<chroot>/v.sock_7000` untuk tepat satu koneksi dari guest, mengirim config, menutup listener. Lapor `ready`.
7. **Selesai**: guest reboot (Firecracker keluar), controller meminta destroy lewat heartbeat, atau batas umur VM (`timeout_minutes` + 15 menit) habis.
8. **Destroy** (idempoten): kill proses, `cgroup.kill` + hapus cgroup, hapus elemen nftables, `ip netns del` (ikut menghapus tap, bridge, dan pasangan veth), hapus chroot beserta scratch disk, lepas slot. Lapor `destroyed`.

Catatan implementasi:
- **cgroup**: unit systemd memakai `Delegate=yes`. Agent memindahkan dirinya ke `<service>/agent` (aturan "no internal processes" cgroup v2) dan menaruh VM di `<service>/vms/<id>`.
- **Docker di host yang sama**: Docker memasang policy DROP di chain FORWARD iptables. Agent menambahkan pengecualian `srh+` di chain `DOCKER-USER`; filter sebenarnya tetap di tabel nftables `sky_runner` yang berjalan lebih dulu (prioritas `filter - 1`). **(perlu dicek ulang di host nyata)**
- **Restart agent**: VM tidak diambil alih. Saat service berhenti, systemd menghentikan seluruh cgroup service termasuk VM. Saat start, agent menghapus semua sisa `sr-*` (netns, chroot, cgroup) dan controller menandai VM yang hilang lewat heartbeat.
- **`--new-pid-ns` belum dipakai**: dengan opsi itu jailer melakukan fork, sehingga agent tidak lagi bisa menunggu proses VM secara langsung. Kandidat hardening setelah uji KVM nyata (perlu cara menunggu proses VM lewat pidfd atau file pid jailer).
- Perilaku jailer terhadap direktori chroot yang sudah dibuat agent sebelumnya: **perlu dicek ulang** pada uji e2e KVM.

### 10.2 Disk: copy-on-write tanpa fitur filesystem khusus

Firecracker hanya menerima block device berbasis file raw. Pilihan v1:

- **Rootfs base** ext4 dipasang **read-only** (`is_read_only: true`) dan dibagi semua VM.
- **Scratch disk** ext4 baru per job (sparse, dihapus saat destroy).
- Di dalam guest, init `sky-guest` memasang `overlayfs` (lower = rootfs, upper = scratch) lalu `switch_root`. `/var/lib/docker` dan `_work` runner berada di scratch.

Kenapa bukan reflink atau device-mapper snapshot: keduanya bergantung pada filesystem host (XFS/btrfs) atau butuh `dm` + loop device di host. Overlay di dalam guest bekerja di ext4 biasa dan data base image tidak bisa diubah oleh guest karena block device-nya read-only di level hypervisor.

### 10.3 Jaringan

Per VM: netns sendiri + veth + tap. NAT dan filter di host memakai satu tabel nftables `inet sky_runner` milik agent (tidak menyentuh aturan lain):

- `forward`: dari veth VM **hanya** ke interface uplink. Drop tujuan RFC1918, 100.64.0.0/10, 169.254.0.0/16 (termasuk 169.254.169.254), 127.0.0.0/8, ULA/link-local IPv6, alamat host sendiri, dan subnet VM lain. Allowlist/denylist tambahan dari konfigurasi.
- `input`: drop semua yang masuk dari veth VM ke host.
- `postrouting`: masquerade ke uplink.
- DNS: guest memakai resolver publik dari konfigurasi (default `1.1.1.1`, `8.8.8.8`), karena resolver host (`127.0.0.53`) sengaja tidak terjangkau.
- IPv6 untuk guest: **mati di v1** (lebih sedikit permukaan yang harus difilter).

### 10.4 Guest

- **Kernel**: Linux 6.1 LTS (guest kernel yang divalidasi Firecracker), dibangun dari sumber dengan config guest CI Firecracker pada tag yang sama dengan binary host, ditambah fragment `image/kernel/sky-runner.config` untuk Docker (nft masquerade, xt compat, cgroup).
- **Rootfs**: Ubuntu 24.04 (tag bertanggal), paket dari `image/packages.txt` (termasuk `docker.io`, `docker-buildx`, `docker-compose-v2`), `actions/runner` versi dipin + checksum, user `runner` (uid 1001, grup docker, sudo tanpa password). `/etc/sky-runner/software-list.txt` dibuat saat build.
- **Init `sky-guest`** (`cmd/sky-guest`, Go statis, PID 1):
  1. Tahap 1: mount scratch `/dev/vdb`, mount ulang rootfs `/dev/vda` read-only sebagai lower, overlayfs ke `/newroot`, bind `/scratch/docker` ke `/var/lib/docker` (overlay2 tidak bisa di atas overlayfs), `pivot_root`.
  2. Tahap 2: mount sistem, `lo` up, `resolv.conf` dari `/proc/net/pnp` (DNS boot arg), jalankan `dockerd`, ambil JIT config lewat vsock port 7000, jalankan `run.sh --jitconfig` sebagai user `runner` dengan `ACTIONS_RUNNER_HOOK_JOB_STARTED`.
  3. Runner keluar → `reboot` → Firecracker keluar (boot arg `reboot=k`) → agent membersihkan.
  4. Sebagai PID 1, `sky-guest` memungut semua proses yatim (reaper).
- **Hook `job-started`** (`image/job-started.sh`): menggagalkan job dari fork kecuali tenant `allow_fork_jobs` (diteruskan lewat boot arg `sky.allow_fork=1`).
- Perlu dicek ulang di uji e2e: mount ulang `/dev/vda` saat ia sudah menjadi root, perilaku exit code hook job-started pada runner yang dipin, dan apakah xattr/file capability (misalnya `ping`) bertahan lewat `mkfs.ext4 -d`.

## 11. Image builder (tanpa Docker socket)

`image/Dockerfile`, dijalankan lewat profile Compose `build`:

```bash
docker compose --profile build run --rm image-builder      # build (bila belum ada) + pasang
docker compose --profile build build image-builder          # rebuild setelah mengubah image/
```

| Stage | Isi |
|---|---|
| `guest-init` | build `sky-guest` statis |
| `kernel` | unduh Linux 6.1.y + checksum, config Firecracker + fragment, `make vmlinux` |
| `rootfs` | Ubuntu 24.04 + paket + runner + `sky-guest` + hook + software-list |
| `ext4` | `mkfs.ext4 -d` (tanpa mount, tanpa privileged), `e2fsck`, `resize2fs -M`, mode 0444 |
| `image-builder` | busybox yang menyalin artefak ke `${SKY_STATE_DIR}/images` secara atomik, menyimpan `*.prev` |

Semua kerja terjadi di dalam `docker build` (BuildKit), jadi tidak ada container yang me-mount `docker.sock`. Container `image-builder` berjalan tanpa jaringan dan hanya menyalin file.

## 12. Reconciler

Loop di controller, tiap 30 detik:

- Request `claimed` dengan lease habis → kembali `pending`.
- VM tanpa heartbeat host > 2 menit → host `unhealthy`, VM-nya `failed`; runner terkait dihapus dari GitHub.
- VM `ready` melewati idle timeout (default 10 menit) → `stopping`.
- VM `running` melewati `max_job_timeout` → `stopping`.
- Runner di GitHub dengan prefix nama `sr-` yang tidak punya VM aktif → dihapus (dibatasi 1 kali per 10 menit per tenant untuk hemat rate limit).
- Job `queued` lama yang tidak pernah terlihat `in_progress` → cek ke API GitHub, tandai sesuai kenyataan.

Di sisi host, agent saat start dan tiap 5 menit membandingkan sumber daya `sr-*` (proses, netns, chroot, file scratch, cgroup) dengan daftar VM aktif dari controller, lalu menghapus yang yatim.

## 13. Struktur repo (rencana)

```
sky-runner/
├── cmd/
│   ├── sky-runner/        # controller + CLI (subcommand: serve, status, jobs, hosts, tenants, doctor, logs, host)
│   ├── sky-agent/         # host agent (register, run)
│   └── sky-guest/         # init di dalam guest (statis)
├── internal/
│   ├── config/            # .env + labels.yaml
│   ├── db/                # pgx, query, migrasi tersemat (embed) di db/migrations/
│   ├── github/            # JWT App, installation token, JIT, delete runner
│   ├── webhook/           # HMAC, idempotency, parsing workflow_job
│   ├── queue/             # claim SKIP LOCKED, lease
│   ├── quota/
│   ├── reconcile/
│   ├── agentapi/          # API controller <-> agent
│   ├── agent/             # loop claim/heartbeat + lifecycle VM (agent)
│   ├── vm/                # Firecracker + jailer, netns/tap, nftables, cgroup (agent)
│   └── web/               # /metrics (format Prometheus) + konsol web (templates/, assets/)
├── image/                 # Dockerfile image-builder, kernel config, packages.txt
├── config/labels.yaml
├── deploy/
│   ├── sky-agent.service, agent.env.example   # juga disajikan controller di /install/
│   └── prometheus/, grafana/   # profile monitoring
├── scripts/
│   ├── preflight.sh
│   ├── init-secrets.sh
│   ├── install-agent.sh      # juga disajikan controller di /install/agent.sh (go:embed, install.go)
│   ├── install-controller.sh
│   └── verify-isolation.sh
├── test/static/           # cek statis file deploy (mis. tidak ada docker.sock)
├── test/e2e/              # butuh KVM, dijalankan manual
├── docs/ (architecture, security-model, install, operations, limitations, adr/)
├── docker-compose.yml       # controller (image GHCR) + Postgres, tanpa reverse proxy
├── docker-compose.build.yml # opsional: bangun image controller dari source
├── .env.example
├── README.md, CONTRIBUTING.md, SECURITY.md, LICENSE
└── go.mod
```

Dependency Go yang direncanakan (di luar standard library): `github.com/jackc/pgx/v5` (Postgres), `golang.org/x/sys/unix` (netns, ioctl tap), `github.com/mdlayher/vsock` (vsock di guest), `gopkg.in/yaml.v3` (labels.yaml). JWT RS256 ditulis dengan `crypto/rsa` standard library (cukup ~40 baris, tidak perlu library JWT). nftables dipanggil lewat `nft -f` dengan input dari template, bukan library netlink, supaya aturan mudah dibaca dan di-review. Migrasi memakai runner kecil buatan sendiri di atas `embed` + tabel `schema_migrations`, karena kita hanya butuh "maju".

## 14. Keputusan desain

| # | Keputusan | Dokumen |
|---|---|---|
| 1 | Firecracker sebagai hypervisor, Cloud Hypervisor tidak | [ADR-0001](adr/0001-firecracker-vs-cloud-hypervisor.md) |
| 2 | PostgreSQL `SKIP LOCKED` sebagai antrean, tanpa Redis | [ADR-0002](adr/0002-postgres-queue.md) |
| 3 | Agent sebagai systemd service di host, bukan container (dikonfirmasi) | [ADR-0003](adr/0003-agent-systemd-not-container.md) |
| 4 | Lisensi Apache-2.0 | [ADR-0004](adr/0004-license-apache-2.md) |
| 4b | Reverse proxy/TLS tidak dibawa sky-runner | [ADR-0005](adr/0005-no-bundled-reverse-proxy.md) |
| 5 | Agent pull (long-poll) ke controller, bukan controller push | §6 |
| 6 | Overlay di dalam guest untuk CoW rootfs | §10.2 |
| 7 | JIT config lewat vsock sekali pakai, bukan MMDS/env | security-model §5 |

## 15. Host yang didukung

- **Debian 12** (kernel 6.1): host kernel yang **divalidasi resmi** oleh Firecracker.
- **Ubuntu 24.04 LTS** (kernel GA 6.8): **tidak termasuk** daftar host kernel yang divalidasi Firecracker (5.10, 6.1, 6.18 menurut [kernel-policy](https://github.com/firecracker-microvm/firecracker/blob/main/docs/kernel-policy.md)). Firecracker menyebut versi lain "might work". Rencana: Ubuntu 24.04 didukung dengan status "best effort", preflight memberi WARN (bukan FAIL) untuk kernel di luar daftar.
- x86_64 saja. arm64, runner macOS/Windows, GitLab/Gitea: non-goal v1 (`docs/limitations.md`).
