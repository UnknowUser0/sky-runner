# Arsitektur sky-runner

Status: **sesuai kode** (v0.14.0). Bagian bertanda **(perlu dicek ulang)** adalah fakta eksternal yang belum bisa dipastikan dari dokumentasi resmi atau belum diperiksa khusus lewat uji e2e.

## 1. Ringkasan

`sky-runner` menjalankan job GitHub Actions di microVM Firecracker sekali pakai. User cukup menulis `runs-on: sky-runner-medium`. Tidak ada `config.sh`, tidak ada registration token manual, tidak ada runner yang hidup terus.

Prinsip desain:

1. **Satu job = satu microVM baru.** Tidak ada reuse VM atau disk writable.
2. **Batas isolasi = hypervisor (KVM + Firecracker + jailer)**, bukan container.
3. **Komponen seminimal mungkin.** Go untuk semua service, PostgreSQL untuk state dan antrean. TLS diserahkan ke reverse proxy yang sudah dipakai operator (ADR-0005). Redis hanya cache konsol yang boleh hilang atau dimatikan. Tanpa Kafka atau Kubernetes.
4. **Secret GitHub App hanya hidup di controller.** Host agent dan VM tidak pernah memegangnya.
5. **Satu GitHub App milik operator layanan, satu control plane, banyak host.** Pengguna cukup memasang App itu di akun/organisasinya; mereka tidak membuat App sendiri. Kapasitas ditambah dengan menambah host agent (tanpa batas yang dikodekan), dan controller yang memutuskan host mana yang menjalankan job (§6).

## 1a. Peran

| Peran | Mengerjakan | Tidak perlu |
|---|---|---|
| Pengguna (pemilik repo/org) | Memasang GitHub App operator, menulis `runs-on: sky-runner-<ukuran>` | Membuat GitHub App, menjalankan server |
| Operator layanan (satu orang/tim) | Menjalankan control plane (controller, Postgres, Redis) di balik reverse proxy ber-TLS, membuat akun super admin dan mengisi GitHub App di dashboard (sekali), menambah host | |
| Pemilik host | Menjalankan satu perintah dari konsol di mesin ber-KVM | Akses ke secret GitHub App atau database |

Host dipakai bersama semua tenant. Isolasi antar-tenant adalah microVM (security-model), bukan pemisahan host. Host milik tenant tertentu (bawa mesin sendiri khusus untuk akunnya) belum ada (docs/limitations.md).

## 2. Komponen

```mermaid
flowchart LR
  GH[GitHub] -- webhook workflow_job --> C[reverse proxy TLS<br/>milik operator]
  C --> CT[controller<br/>Go]
  CT <--> PG[(PostgreSQL)]
  CT <-. cache konsol .-> RD[(Redis)]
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
| controller | Compose (atau Dokploy), satu binary Go | Webhook handler (HMAC + idempotency, batas body 1 MiB), validasi label, kuota, antrean, endpoint claim untuk agent, JIT config, reconciler, API agent, rate limit per IP, API JSON `/api/v1` + dashboard web Svelte yang di-embed (akun super admin dibuat di browser saat database kosong, sesi cookie acak yang disimpan hash-nya di Postgres, pengaturan GitHub App terenkripsi di Postgres, modal tambah host), skrip pemasang agent (`/install/agent.sh` dan file pendampingnya), unduhan `sky-agent` (`/agent/v1/artifacts`), versi base image (`/agent/v1/base-image`). `/metrics` di listener terpisah `:9100` yang tidak dipublikasikan |
| PostgreSQL | Compose | State tenant, job, host, VM, delivery webhook, event audit; antrean `SKIP LOCKED` |
| Redis | Compose, opsional | Cache jawaban API konsol selama beberapa detik (lihat *Daftar dan cache konsol*). Tidak menyimpan state: boleh hilang, mati, atau tidak dipasang |
| host agent | **systemd di host** (lihat ADR-0003) | Lifecycle microVM lewat jailer, netns + tap + nftables, disk scratch per job, timeout, heartbeat, pembersihan sisa |
| guest image | Artefak di `/var/lib/sky-runner/images` | Kernel + rootfs Ubuntu 26.04 atau Debian 13 berisi `actions/runner`, Docker Engine, tools umum, init `sky-guest` |
| base image | `image/Dockerfile`, dibangun **CI rilis** (bukan service Compose) | Membangun kernel + rootfs lewat multi-stage Docker build, tanpa Docker socket. Hasilnya aset GitHub Release yang diunduh langsung oleh setiap host agent, sekali per versi. Tidak ada image-builder di `docker-compose.yml` |
| CLI `sky-runner` | Binary yang sama dengan controller (subcommand), dijalankan dengan `docker compose exec controller` | `status`, `jobs`, `hosts` (juga `drain`, `undrain`, `revoke`), `tenants [set]`, `users`, `doctor`, `logs <job>`, `host join-token`. Membaca Postgres langsung; tidak ada API admin di jaringan |
| Prometheus + Grafana | Compose profile `monitoring` | Opsional |

Kenapa controller satu binary: deploy dan upgrade cukup satu image, tidak ada service mesh antar-komponen. Scheduler, reconciler, dan webhook handler berbagi transaksi Postgres yang sama, jadi konsistensinya mudah dijaga.

## 3. Konsep data

| Entitas | Kunci | Keterangan |
|---|---|---|
| `tenants` | `installation_id` GitHub, atau nomor dari sequence untuk Gitea dan GitLab | Satu instalasi GitHub App, atau satu baris di tabel `forges` (akun GitLab/Gitea yang dikaitkan pengguna, atau koneksi access token admin), = satu tenant. Menyimpan kuota dan scope (repo/org) |
| `webhook_deliveries` | `X-GitHub-Delivery` (GUID) | Idempotency. Disimpan 7 hari lalu dihapus reconciler |
| `jobs` | `workflow_job.id` | Satu baris per job GitHub yang memakai label `sky-runner*` |
| `vm_requests` | id internal | **Permintaan kapasitas**: satu per job `queued` yang lolos validasi. Inilah antrean yang di-claim agent |
| `vms` | id internal (dipakai juga sebagai nama runner) | Satu microVM. Terhubung ke `vm_requests`, dan ke `jobs` setelah runner mengambil job |
| `hosts` | id internal | Host agent terdaftar: kapasitas vCPU/RAM/disk (setelah cadangan host), heartbeat terakhir, versi, status `active` / `unhealthy` / `draining` / `revoked` |
| `host_usage` | host + menit | Pemakaian seluruh mesin per menit (CPU, RAM, disk, I/O disk, jaringan) untuk grafik di halaman host. Dikirim agent v0.12.0 lewat `info.usage` di heartbeat; dihapus setelah 8 hari |
| `sandboxes` | `sb-` + id acak | VM milik satu pengguna (§10.5) |
| `cli_tokens` | hash token | Perangkat yang masuk lewat `sky-sbx`, 30 hari |
| `host_join_tokens` | hash token | Token sekali pakai untuk mendaftarkan host baru |
| `labels` | nama label | Tabel `labels` (migrasi 0007), diatur admin di konsol; diisi awal dari `config/labels.yaml` (lihat §8) |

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
  pending --> claimed: agent claim
  claimed --> fulfilled: VM mulai booting
  claimed --> pending: lease habis / VM gagal sebelum boot (maks. 3 percobaan)
  claimed --> expired: percobaan ke-3 gagal
  pending --> expired: tidak ter-claim dalam 24 jam
  pending --> cancelled: webhook completed sebelum diproses, atau job fork ditolak
  fulfilled --> pending: VM berhenti tetapi job belum pernah mulai (reconciler)
  fulfilled --> [*]
  expired --> [*]
  cancelled --> [*]
```

Job yang ditolak (label, kuota, tenant ditangguhkan, fork) tidak punya `vm_request` sama sekali: yang ada hanya baris `jobs` berstatus `rejected` beserta alasannya. Request repo publik dibuat dengan `admitted = false` dan baru bisa di-claim setelah reconciler memeriksa fork (§12).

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

Model **pull dengan penempatan oleh controller**. Agent tidak pernah menentukan sendiri apa yang boleh ia jalankan: ia meminta (`POST /agent/v1/claim`, long-poll) dan `Store.Claim` memutuskan, dalam satu transaksi Postgres dengan `SELECT ... FOR UPDATE SKIP LOCKED`.

Aturan yang dipakai `Claim`, berurutan:

1. **Host `draining` tidak mendapat pekerjaan baru.** Status ini diatur admin (`sky-runner hosts drain <host>`) untuk mengosongkan host sebelum diperbarui atau dicabut; VM yang berjalan dibiarkan selesai.
2. **Kapasitas dihitung controller.** Kapasitas bebas = yang lebih kecil antara laporan agent dan (total host terdaftar − jumlah vCPU/RAM/disk semua VM milik host itu yang belum `destroyed`). VM `failed`/`stopping` tetap dihitung sampai agent melaporkan `destroyed`, karena sumber dayanya baru lepas saat itu. Agent yang salah hitung (atau berbohong) tidak bisa membuat host kelebihan beban. Baris host dikunci (`FOR UPDATE`) selama claim, jadi dua claim dari host yang sama tidak melihat kapasitas lama.
3. **Banyak VM per host.** Tidak ada batas "satu VM per OS". Selama vCPU **dan** RAM **dan** disk masih cukup, claim berikutnya dari host yang sama tetap berhasil, sampai `SKY_MAX_VMS` di agent (default 64). Contoh: host 32 vCPU dengan cadangan 1 menjalankan 15 VM `small` sekaligus.
4. **Host paling lengang dulu.** Request yang masih muda (< 3 detik) ditahan bagi host lain yang hidup (heartbeat < 30 detik), berstatus `active`, muat untuk request itu, dan punya proporsi vCPU bebas **lebih besar** daripada host yang sedang meminta. Hasilnya host yang masih menganggur menerima job lebih dulu dan beban menyebar. Setelah 3 detik siapa pun yang muat boleh mengambil, jadi host lengang yang lambat polling atau tidak menjawab tidak pernah membuat antrean macet. Proporsi yang sama berarti siapa cepat dia dapat.
5. **Kuota tenant.** Baris tenant dikunci; `max_parallel` dan status `suspended` dihormati walau dua host claim bersamaan.

```sql
-- sketsa; kode lengkap di internal/store/store.go (Claim)
SELECT r.id, ... FROM vm_requests r
WHERE r.status = 'pending' AND r.admitted
  AND r.vcpu <= $free_vcpu AND r.memory_mib <= $free_mem AND r.disk_gib <= $free_disk
ORDER BY r.created_at
LIMIT 10
FOR UPDATE SKIP LOCKED;
```

Catatan:

- Kenapa pull: tidak butuh koneksi controller → host (host di balik NAT tetap bisa), tidak ada daftar kapasitas yang bisa basi di controller, dan agent yang mati otomatis berhenti menerima kerja. Penempatan terbaik didapat tanpa controller menghubungi siapa pun: ia hanya menolak host yang kurang cocok untuk sementara.
- Menambah host tidak butuh perubahan di controller: host baru mendaftar dengan join token dan langsung ikut claim. Biaya per host adalah satu long-poll terbuka dan satu query claim per detik (bila host mencapai ratusan, ganti dengan `LISTEN/NOTIFY`).
- Saat VM masih berjalan, agent memakai long-poll 5 detik (bukan 25) supaya kapasitas yang baru lepas cepat terpakai.
- Fairness antar-tenant: FIFO global + batas `max_parallel` per tenant. Kandidat dibatasi 10 per claim, dan request yang tidak muat dilewati (request kecil di belakang tidak terhalang request besar yang belum muat, tetapi request besar bisa menunggu lama saat host nyaris penuh). FIFO global bisa membuat tenant besar menunda tenant kecil; bila ada keluhan, ganti `ORDER BY` dengan round-robin per tenant.
- Repo publik dengan fork dilarang: request ditahan (`admitted = false`) sampai reconciler mengecek workflow run ke API GitHub (security-model §7).
- VM yang gagal sebelum boot membuat request diantrekan ulang, maksimal 3 percobaan.
- Claim punya **lease 90 detik**. Kalau agent tidak melaporkan VM `booting` sebelum lease habis, reconciler mengembalikan request ke `pending`.
- Overcommit: v1 **tidak** overcommit vCPU/RAM/disk. Kapasitas host = total dikurangi cadangan host (default 1 vCPU, 1 GiB RAM, 5 GiB disk), dapat dikonfigurasi di agent.

## 7. Kuota

Limit punya nilai **global** (tabel `settings`, kunci `limits`, diubah admin di halaman Limit) dan bisa ditimpa **per tenant** (`tenants.limits`, JSON). Tiap limit bisa dimatikan sendiri-sendiri (`enabled: false` = tanpa batas); di tenant ada tiga mode: ikuti global, atur sendiri, atau matikan. Nilai efektif = global ditimpa override tenant (`store.Effective`).

| Limit | Default global | Dicek kapan |
|---|---|---|
| `max_parallel` | 4 VM, aktif | Saat claim (VM aktif milik tenant). Melebihi batas **tidak menolak**: request tetap `pending` dan menunggu sampai ada VM tenant yang selesai |
| `max_jobs_per_day` | 200, aktif | Saat webhook `queued` |
| `max_minutes_per_day` | 600, aktif | Saat webhook `queued` (menit terpakai hari ini, zona UTC) |
| `max_job_timeout_minutes` | 360, aktif | Disimpan di `vm_requests` saat `queued` dan dipaksakan agent (kill VM). Dimatikan = 4320 menit (batas GitHub) |
| `max_vcpu`, `max_memory_mib`, `max_disk_gib` | 8 / 16384 / 100, **mati** | Saat webhook `queued`: label yang ukurannya melebihi batas ditolak |

Selain itu tenant punya `repo_mode` (`all` atau `selected`) dan tabel `tenant_repos`: pada mode `selected`, job dari repo yang tidak dipilih ditolak saat `queued`. Pemilik akun mengaturnya sendiri di workspace user.

Batas penting yang harus jujur didokumentasikan: sky-runner **tidak bisa menolak job di sisi GitHub**. Job yang ditolak tetap berstatus `queued` di GitHub sampai GitHub sendiri membatalkannya (24 jam untuk self-hosted). Alasan penolakan terlihat di `sky-runner jobs` dan log controller. Opsi membatalkan workflow run lewat API (butuh izin Actions write) dicatat sebagai fitur opsional, default mati, karena memperluas izin App.

Karena runner JIT bisa mengambil job selain yang memicunya (§3), menit dihitung dari VM yang benar-benar berjalan (`vms.started_at..stopped_at`) per tenant. Runner hanya terdaftar di scope tenant itu, jadi tidak mungkin mengambil job tenant lain.

## 8. Label dan ukuran

Label disimpan di tabel `labels` dan diatur admin di konsol (tambah, ubah, hapus tanpa rebuild atau restart). Saat tabel masih kosong, controller mengisinya dari `config/labels.yaml` bawaan image:

```yaml
labels:
  sky-runner-small:  { vcpu: 2, memory_mib: 4096,  disk_gib: 20 }
  sky-runner-medium: { vcpu: 4, memory_mib: 8192,  disk_gib: 40 }
  sky-runner-large:  { vcpu: 8, memory_mib: 16384, disk_gib: 80 }
```

Aturan validasi:

- Hanya label dengan prefix `sky-runner` yang diproses. Job lain diabaikan (200, tidak dicatat sebagai job).
- Job dengan beberapa label (`runs-on: [self-hosted, sky-runner-medium]`) diterima selama tepat satu label `sky-runner*` dan sisanya hanya `self-hosted`, `linux`, dan arsitektur image label itu (`x64` atau `arm64`). Label lain → `rejected: unsupported label`.
- Label `sky-runner*` yang tidak ada di konfigurasi → `rejected: unknown label`.
- Runner JIT didaftarkan dengan label itu saja. **(perlu dicek ulang)**: apakah runner JIT otomatis mendapat label default `self-hosted`, `linux`, `x64` atau hanya label yang dikirim. Ini menentukan apakah `runs-on: [self-hosted, sky-runner-medium]` tetap cocok.
- Perubahan label di konsol langsung berlaku untuk job berikutnya. Request yang sudah `pending` memakai ukuran saat dibuat.

## 9. Integrasi GitHub

### 9.1 GitHub App

Izin minimum (diverifikasi dari [REST API self-hosted runners](https://docs.github.com/en/rest/actions/self-hosted-runners) kecuali ditandai):

| Izin | Level | Untuk |
|---|---|---|
| Administration: write | Repository | `POST /repos/{owner}/{repo}/actions/runners/generate-jitconfig`, `DELETE /repos/{owner}/{repo}/actions/runners/{runner_id}` |
| Self-hosted runners: write | Organization | `POST /orgs/{org}/actions/runners/generate-jitconfig`, `DELETE /orgs/{org}/actions/runners/{runner_id}` |
| Actions: read | Repository | Berlangganan event `workflow_job` dan membaca workflow run untuk cek fork, dan membaca langkah serta log job untuk konsol (log tidak disimpan) **(perlu dicek ulang: izin persis yang diperlukan untuk event `workflow_job`)** |
| Metadata: read | Repository | Wajib untuk semua App |

Event webhook: **Workflow job** saja.

Instalasi di **org** memakai endpoint org (runner group default `id=1`, bisa dikonfigurasi per tenant). Instalasi di **akun user** memakai endpoint repo per repo, karena akun personal tidak punya runner level akun.

Token: controller membuat JWT App (RS256, `exp` ≤ 10 menit) dari private key, lalu menukar dengan installation access token (berlaku 1 jam, di-cache di memori sampai 5 menit sebelum kedaluwarsa). Header `X-GitHub-Api-Version` diisi dari konfigurasi; saat ini `2026-03-10`, ditetapkan di `internal/config/config.go` dan dicek tiap rilis.

### 9.2 Webhook

- Header yang dipakai: `X-GitHub-Event`, `X-GitHub-Delivery` (GUID unik), `X-Hub-Signature-256` (`sha256=` + HMAC-SHA256 hex dari body mentah, kunci = webhook secret).
- Urutan: batasi body (1 MiB, `http.MaxBytesReader` di controller, ditambah batas di reverse proxy) → hitung HMAC dari body mentah → `hmac.Equal` → baru parse JSON.
- Idempotency: `INSERT INTO webhook_deliveries (guid) ... ON CONFLICT DO NOTHING` dalam transaksi yang sama dengan efeknya. Redelivery dari GitHub tidak menggandakan VM.
- Respon cepat (< 1 detik): webhook hanya menulis ke DB. Semua kerja berat (JIT, VM) asinkron. GitHub menganggap delivery gagal kalau respon lambat.
- Field `workflow_job` yang dipakai: `id`, `run_id`, `labels`, `status`, `conclusion`, `runner_name`, `started_at`, `completed_at`, plus `repository` dan `installation.id` di level payload.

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
- **Restart agent**: VM tidak diambil alih. Saat service berhenti, agent menidurkan sandbox lebih dulu (`KillMode=mixed`), lalu systemd menghentikan sisa cgroup service termasuk VM job. Saat start, agent menghapus semua sisa VM (netns, chroot, cgroup) kecuali disk sandbox, dan controller menandai VM yang hilang lewat heartbeat.
- **`--new-pid-ns` belum dipakai**: dengan opsi itu jailer melakukan fork, sehingga agent tidak lagi bisa menunggu proses VM secara langsung. Kandidat hardening setelah uji KVM nyata (perlu cara menunggu proses VM lewat pidfd atau file pid jailer).

### 10.2 Disk: copy-on-write tanpa fitur filesystem khusus

Firecracker hanya menerima block device berbasis file raw. Pilihan v1:

- **Rootfs base** ext4 dipasang **read-only** (`is_read_only: true`) dan dibagi semua VM.
- **Scratch disk** ext4 baru per job (sparse, dihapus saat destroy).
- Di dalam guest, init `sky-guest` memasang `overlayfs` (lower = rootfs, upper = scratch) lalu `switch_root`. `/var/lib/docker` dan `_work` runner berada di scratch. Program runner ada di `/opt/actions-runner`; folder kerja job tetap `/home/runner/actions-runner/_work` karena isi `actions/cache` disimpan relatif terhadapnya.

Kenapa bukan reflink atau device-mapper snapshot: keduanya bergantung pada filesystem host (XFS/btrfs) atau butuh `dm` + loop device di host. Overlay di dalam guest bekerja di ext4 biasa dan data base image tidak bisa diubah oleh guest karena block device-nya read-only di level hypervisor.

**Beberapa disk per host** (agent v0.7.0, migrasi 0016). Agent melaporkan filesystem yang ter-mount; admin memilih yang boleh dipakai. Data tiap VM berada utuh di satu disk. Base image hanya ada di disk utama (sejak agent v0.10.0): VM di disk lain mendapat hard link sendiri di `<state>/image-pins/<id>`, yang di-bind mount hanya-baca ke chroot-nya dan ikut terbawa jailer. Hard link itu menjaga image asal sandbox yang tidur. Akibatnya semua VM membaca sistemnya dari disk utama. Controller yang memilih disk (paling lega) di bawah kunci baris host dan mencatatnya di `vms.disk` atau `sandboxes.disk`; yang dibandingkan adalah sisa per disk, bukan jumlahnya. Agent lama tidak melaporkan disk dan tetap dihitung seperti satu disk.

### 10.3 Jaringan

Per VM: netns sendiri + veth + tap. NAT dan filter di host memakai satu tabel nftables `inet sky_runner` milik agent (tidak menyentuh aturan lain):

- `forward`: dari veth VM **hanya** ke interface uplink. Drop tujuan RFC1918, 100.64.0.0/10, 169.254.0.0/16 (termasuk 169.254.169.254), 127.0.0.0/8, ULA/link-local IPv6, alamat host sendiri, dan subnet VM lain. Allowlist/denylist tambahan dari konfigurasi.
- `input`: drop semua yang masuk dari veth VM ke host.
- `postrouting`: masquerade ke uplink.
- DNS: guest memakai resolver publik dari konfigurasi (default `1.1.1.1`, `8.8.8.8`), karena resolver host (`127.0.0.53`) sengaja tidak terjangkau.
- IPv6 untuk guest: **mati di v1** (lebih sedikit permukaan yang harus difilter).

### 10.4 Guest

- **Kernel**: Linux 6.1 LTS (guest kernel yang divalidasi Firecracker), dibangun dari sumber dengan config guest CI Firecracker pada tag yang sama dengan binary host, ditambah fragment `image/kernel/sky-runner.config` untuk Docker (nft masquerade, xt compat, cgroup).
- **Rootfs**: Ubuntu 26.04 (`linux-*`) dan Debian 13 (`debian-*`), masing-masing dari tag bertanggal, dengan paket dari `image/packages.txt` (termasuk `docker.io` dan `docker-buildx`) ditambah Compose, yang nama paketnya berbeda per distro. Kernelnya sama, `actions/runner` versi dipin + checksum, user `runner` (uid 1001, grup docker, sudo tanpa password). `/etc/sky-runner/software-list.txt` dibuat saat build.
- **Init `sky-guest`** (`cmd/sky-guest`, Go statis, PID 1):
  1. Tahap 1: mount scratch `/dev/vdb`, mount ulang rootfs `/dev/vda` read-only sebagai lower, overlayfs ke `/newroot`, bind `/scratch/docker` ke `/var/lib/docker` (overlay2 tidak bisa di atas overlayfs), `pivot_root`.
  2. Tahap 2: mount sistem, `lo` up, `resolv.conf` dari `/proc/net/pnp` (DNS boot arg), jalankan `dockerd`, ambil JIT config lewat vsock port 7000, jalankan `run.sh --jitconfig` sebagai user `runner` dengan `ACTIONS_RUNNER_HOOK_JOB_STARTED`.
  3. Runner keluar → `reboot` → Firecracker keluar (boot arg `reboot=k`) → agent membersihkan.
  4. Sebagai PID 1, `sky-guest` memungut semua proses yatim (reaper).
- **Hook `job-started`** (`image/job-started.sh`): menggagalkan job dari fork kecuali tenant `allow_fork_jobs` (diteruskan lewat boot arg `sky.allow_fork=1`).
- Perlu dicek ulang di uji e2e: perilaku exit code hook job-started pada runner yang dipin, dan apakah xattr/file capability (misalnya `ping`) bertahan lewat `mkfs.ext4 -d`.

### 10.5 Sandbox

VM milik pengguna, bukan job. Datanya di tabel `sandboxes` (migrasi 0015); view `machines` menggabungkannya dengan `vms`, sehingga semua hitungan kapasitas memakai angka yang sama.

- **Jatah**: batas vCPU, RAM, dan disk untuk semua sandbox bersama-sama (0 = mati). Ini batas atas, bukan cadangan: penempatan job tidak melihatnya. Sandbox ditempatkan langsung saat dibuat atau ditolak; tidak ada antrean.
- **Ukuran dan durasi**: disimpan bersama jatah di setelan `sandbox`; ukuran yang tidak pernah diubah memakai bawaan di `internal/store/sandbox.go`. Pilihan nonaktif dan sandbox yang tidak pernah tidur (`idle_minutes` NULL) hanya untuk admin; perannya dibaca dari database saat sandbox dibuat.
- **Tidur** (migrasi 0018): `active_at` diperbarui selama ada terminal atau SSH. Setelah `idle_minutes`, controller menandai `suspending` dan heartbeat menyuruh agent menidurkannya. Guest menghentikan programnya dan menulis semuanya ke disk (`halt` di port 7002), lalu VM, jaringan, dan slotnya dilepas; `scratch.ext4` dan hard link base image-nya tetap di chroot. Status `sleeping` dihitung 0 vCPU dan 0 RAM di view `machines`.
- **Bangun**: konsol atau `sky-sbx` mengisi `wake_requested_at` dan memperbaruinya selama pengguna menunggu. Claim host yang sama menyalakannya bila host dan jatah cukup, mendahului job. Yang gagal kembali tidur dengan sebabnya. Agent melaporkan disk yang tersimpan di heartbeat (`asleep`), jadi host yang mati tidak menghilangkan sandbox.
- **Cadangan** (migrasi 0021, opsional): heartbeat menyuruh host mencadangkan sandbox tidur yang `claimed_at`-nya lebih baru dari `backup_at`. Agent memotong `scratch.ext4` per 64 MiB, melewati yang kosong, dan mengunggah yang berubah ke `sandboxes/<id>/<sha256>` (gzip) lewat alamat S3 bertanda tangan dari controller (`internal/s3`). Controller baru mencatat daftar potongannya setelah semuanya ada di bucket, lalu membuang yang tidak dipakai.
  Potongan dikerjakan bersamaan sebanyak setengah jumlah core, paling banyak 4, dan masing-masing menampung hasil kompresinya di RAM (paling banyak 64 MiB). cgroup VM berbobot CPU 10 kali agent, jadi VM didahulukan saat CPU penuh.
- **Pindah host**: bila host-nya dicabut atau 5 menit tanpa heartbeat, claim host lain boleh mengambil sandbox yang dibangunkan. Cadangan yang sesuai dengan isi terakhir dipakai langsung; yang lebih lama hanya setelah pemiliknya setuju (`POST /me/sandboxes/{id}/restore`). `home_host_id` mengingat host asal: disk di sana tidak dihapus sampai sandbox menyala di host baru, dan dipakai lagi bila host asal kembali lebih dulu.
- **OS** (`internal/images`, `OSes`): dipilih saat membuat sandbox dan tidak bisa diganti. Hanya host yang punya image OS itu yang dipakai.
- **Syarat host**: agent v0.8.0 (Debian: v0.9.0) dan base image v0.8.0 dengan arsitektur yang sama. Image emulasi tidak dipakai.
- **Jalur**: agent membuka WebSocket perintah ke `/agent/v1/control`. Saat pengguna membuka terminal, controller meminta agent membuka satu WebSocket lagi (`/agent/v1/sessions/{id}`) dan menyambungkannya ke port vsock di VM: 7001 terminal, 7002 kendali, 7022 SSH (`internal/relay`). Host tetap tanpa port masuk.
- **Di dalam VM**: boot arg `sky.sandbox=1` membuat `sky-guest` menjalankan shell yang bertahan antar-koneksi, `sshd` lewat vsock, dan `cloudflared` untuk tiap port yang dibagikan, alih-alih runner.
- **Batas**: 16 sesi dan 100 Mbit/s per sandbox di relay, 3 port HTTP. Dihapus setelah tidur `sleep_days` (bawaan 7 hari).
- **`sky-sbx`**: memakai program `ssh` di komputer pengguna, dengan dirinya sendiri sebagai `ProxyCommand`. `ssh sbx_ID@sky-sbx` memakai blok `Host sky-sbx` yang ditulis `login`; di dalam VM, `sbx_ID` adalah nama lain untuk user `runner`. Login disetujui di browser; token CLI hanya berlaku di `/api/cli/v1`.

## 11. Base image (dibangun CI, tanpa Docker socket)

`image/Dockerfile` dibangun oleh pipeline rilis (`.github/workflows/ci.yml`, job `base-image`, hanya untuk tag `v*`) bila rilis untuk versi di `image/VERSION` belum ada; hasilnya menjadi rilis tersendiri `image-vX.Y.Z` (rilis `v0.4.6` dan sebelumnya masih memuatnya langsung). Tidak ada service Compose untuk ini dan control plane tidak menyimpan image. Hasilnya aset GitHub Release (nama file per image: `internal/images`) yang diunduh langsung oleh setiap host agent, sekali per versi. Build manual untuk base image kustom:

```bash
docker buildx build -f image/Dockerfile --target artifacts --platform linux/amd64,linux/arm64 --output type=local,dest=out .
```

| Stage | Isi |
|---|---|
| `guest-init` | build `sky-guest` statis |
| `kernel` | unduh Linux 6.1.y + checksum, config Firecracker + fragment, `make vmlinux` (x64) atau `Image` (ARM, kompilasi silang) |
| `rootfs` | Ubuntu 26.04 (`OS=ubuntu`) atau Debian 13 (`OS=debian`) + paket + runner + `sky-guest` + hook + software-list |
| `ext4` | `mkfs.ext4 -d` (tanpa mount, tanpa privileged), `e2fsck`, `resize2fs -M`, mode 0444 |
| `emulator` | hanya untuk ARM: rootfs x64 kecil berisi QEMU, kernel ARM, dan `sky-guest` |
| `artifacts` | `scratch` berisi `vmlinux`, `rootfs.ext4`, `software-list.txt` untuk diekspor |

Semua kerja terjadi di dalam `docker build` (BuildKit), jadi tidak ada container yang me-mount `docker.sock`. Di host, `sky-agent` yang memasang artefak: ia memverifikasi `SHA256SUMS`, menulis ke `images/` secara atomik, dan menyimpan versi sebelumnya sebagai `*.prev` (`internal/agent/baseimage.go`). Versi yang diminta datang dari controller (default `image/VERSION` yang ditanam di controller).

**Image per host.** Tiap image punya direktori sendiri (`images/linux-x64/`, `images/debian-arm64/`, dan seterusnya; `linux-*` adalah Ubuntu). Admin memilih image untuk tiap host di konsol (`hosts.images`; host baru mulai tanpa image). Tiap 15 detik agent melapor lewat `POST /agent/v1/images` dan menerima daftar pilihan itu (`internal/agent/imagekeeper.go`): yang dipilih diunduh, yang dilepas diberi berkas `.remove-at` dan dihapus satu jam kemudian. Memilihnya lagi menghapus berkas itu. Label menentukan image job (`labels.image`), dan claim hanya memberi job ke host yang dipilih untuk image itu **dan** sudah melaporkannya terpasang.

| Host | `linux-x64`, `debian-x64` | `linux-arm64`, `debian-arm64` |
|---|---|---|
| x86_64 | langsung (KVM) | emulasi |
| aarch64 | tidak bisa | langsung (KVM) |

**ARM di host x86.** Firecracker tidak bisa menjalankan guest beda arsitektur. Karena itu microVM x86 biasa dipakai sebagai pembungkus: rootfs-nya hanya berisi QEMU, yang menerjemahkan CPU ARM dan menjalankan rootfs ARM (`guest.ext4`) yang sama dengan di host ARM (`cmd/sky-guest/emulate.go`). QEMU tidak pernah berjalan di host, jadi batas isolasi job tetap KVM + jailer.

## 12. Reconciler

Loop di controller, tiap 30 detik (`internal/reconcile`). Tiap langkah independen; kegagalan satu langkah dicatat dan yang lain tetap jalan:

- `expire_leases`: request `claimed` dengan lease habis kembali `pending` (atau `expired` setelah 3 percobaan); VM `provisioning`-nya `failed`.
- `unhealthy_hosts`: host `active` tanpa heartbeat > 90 detik menjadi `unhealthy`; VM aktifnya `failed`, request yang baru di-claim host itu kembali `pending`.
- `stop_stale_vms`: VM `booting` > 5 menit, VM `ready` melewati idle timeout (10 menit, tidak ada job diambil), dan VM `running` melewati `timeout_minutes` request menjadi `stopping`. Agent mengeksekusinya lewat heartbeat.
- `requeue_orphaned`: request `fulfilled` yang job-nya masih `queued` di GitHub tetapi tidak punya VM aktif (VM gagal/idle/host mati) kembali `pending`, maksimal 3 percobaan.
- `housekeeping`: request `pending` > 24 jam menjadi `expired`, job `queued`/`running` tanpa kabar > 3 hari menjadi `orphaned`, delivery webhook > 7 hari dihapus.
- `admission`: untuk request repo publik, baca workflow run ke API GitHub; fork ditolak, selain itu dilepas ke antrean (§6).
- `runner_cleanup`: setiap VM yang `destroyed`/`failed` dan pernah punya runner di GitHub: panggil `DELETE .../actions/runners/{id}` (404 dianggap sudah hilang), lalu tandai `runner_cleaned`. Mencakup VM yang mati sebelum mengambil job dan host yang mati.

Di sisi host, agent saat start membersihkan sisa sumber daya `sr-*` (proses, netns, chroot, file scratch, cgroup). Selama berjalan, heartbeat tiap 10 detik membawa daftar VM yang hidup di host; controller membalas daftar VM yang harus dihancurkan (yang `stopping`/`failed`/tidak dikenal), dan menandai `destroyed` VM yang ia kira hidup tetapi tidak dilaporkan agent.

## 13. Struktur repo

```
sky-runner/
├── cmd/
│   ├── sky-runner/        # controller + CLI (serve, migrate, healthcheck, status, jobs, hosts [drain|undrain|revoke], tenants, users, doctor, logs, host join-token)
│   ├── sky-agent/         # host agent dan perintah kelolanya (status, logs, disk, upgrade, …); hanya build Linux
│   ├── sky-sbx/           # SSH dan penerusan port ke sandbox, untuk komputer pengguna (Windows, macOS, Linux)
│   └── sky-guest/         # init di dalam guest (statis)
├── internal/
│   ├── config/            # env controller
│   ├── db/                # pgx, migrasi tersemat (embed) di db/migrations/
│   ├── github/            # JWT App, installation token, JIT, hapus runner, workflow run
│   ├── webhook/           # HMAC, idempotency, parsing workflow_job
│   ├── labels/            # validasi label dan daftar awal dari config/labels.yaml
│   ├── store/             # semua query Postgres: webhook, kuota, claim/penempatan, laporan VM, reconciler, baca admin
│   ├── reconcile/         # loop perbaikan state (§12)
│   ├── agentapi/          # API controller <-> agent, unduhan agent, skrip pemasang
│   ├── agent/             # loop claim/heartbeat + lifecycle VM, unduh base image (agent)
│   ├── relay/             # WebSocket controller <-> agent untuk sesi sandbox
│   ├── vm/                # Firecracker + jailer, netns/tap, nftables, cgroup (agent)
│   ├── httpx/             # rate limit per IP, proxy tepercaya
│   ├── images/            # katalog image VM dan berkas rilisnya
│   ├── hoststats/         # bentuk data statistik host (agent -> controller)
│   ├── mailer/            # email undangan (SMTP)
│   ├── update/            # cek rilis terbaru untuk konsol
│   ├── forge/             # adapter Gitea dan GitLab: webhook, runner sekali pakai, cek fork
│   ├── ghconf/            # kredensial GitHub App di database (terenkripsi)
│   ├── secretbox/         # AES-256-GCM untuk nilai rahasia di Postgres
│   ├── cache/             # cache jawaban konsol: Redis, atau memori proses bila Redis tidak ada
│   └── web/               # API JSON /api/v1, auth (PBKDF2), /metrics, UI Svelte di-embed (dist/)
├── image/                 # Dockerfile base image (dibangun CI), kernel config, packages.txt, job-started.sh
├── config/labels.yaml
├── deploy/
│   ├── sky-agent.service, agent.env.example   # juga disajikan controller di /install/
│   └── monitoring/        # profile monitoring (Prometheus, Grafana)
├── scripts/
│   ├── preflight.sh
│   ├── install-agent.sh      # juga disajikan controller di /install/agent.sh (go:embed, install.go)
│   ├── install-controller.sh
│   ├── sky-sbx.sh, sky-sbx.ps1, package-sky-sbx.sh   # pemasang dan paket sky-sbx
│   ├── check-versions.sh     # CI: agent/image berubah = VERSION harus naik
│   ├── check-host-clean.sh
│   └── verify-isolation.sh
├── ui/                    # dashboard (Svelte 5 + Vite, dibangun dengan Bun; hasil build ke internal/web/dist; bahasa di src/locales, halaman dokumentasi di src/docs, panduan docs/translating.md)
├── test/static/           # cek statis file deploy (docker.sock, privileged, tanpa path host, hanya SKY_PUBLIC_URL + POSTGRES_PASSWORD wajib)
├── test/e2e/              # butuh KVM, dijalankan manual
├── docs/ (architecture, security-model, install, operations, limitations, adr/, releases/)
├── docker-compose.yml       # controller (image GHCR, berisi UI) + Postgres + Redis + monitoring opsional; tanpa path host, tanpa Caddy/image-builder
├── Dockerfile               # image controller (berisi juga sky-agent)
├── .env.example             # hanya SKY_PUBLIC_URL + POSTGRES_PASSWORD yang wajib
├── README.md, README.id.md, CONTRIBUTING.md, SECURITY.md, LICENSE
└── go.mod
```

### Daftar dan cache konsol

Semua daftar yang bisa memanjang (job, host, tenant, pengguna, undangan, notifikasi, runner aktif, repo) dipotong di server, 10 baris per halaman: `?page=`, `?q=`, dan penyaringnya dikerjakan SQL, dan jawabannya berbentuk `{items, total, all, page, per_page}`. Peta blok dan ringkasan armada dihitung server, jadi browser tidak pernah mengambil seluruh daftar. Daftar repo berasal dari GitHub: diambil sekali, disimpan semenit, lalu dipotong di controller.

Jawaban baca disimpan di Redis (`SKY_REDIS_URL`) paling lama 5 detik (statistik dan peringatan kuota 30 detik, repo GitHub 1 menit). Tiap jawaban terikat pada topik SSE yang memengaruhinya. Saat controller mendeteksi topik berubah, versi topik itu naik *sebelum* browser diberi tahu, jadi jawaban lama tidak dipakai lagi. Setiap perubahan dari konsol membatalkan semuanya. Permintaan yang sama pada saat bersamaan dihitung sekali. Sesi login, daftar pengguna, dan undangan tidak lewat cache.

Bila Redis tidak diisi atau tidak menjawab dalam 250 ms, cache pindah ke memori proses dan Redis dicoba lagi tiap 5 detik. Versi topik ada di memori controller, jadi rancangan ini untuk satu controller.

Dependency Go (di luar standard library): `github.com/jackc/pgx/v5` (Postgres), `github.com/redis/go-redis/v9` (cache), `golang.org/x/sync` (menggabungkan permintaan serentak), `golang.org/x/sys` (netns, ioctl tap, vsock), `gopkg.in/yaml.v3` (labels.yaml). JWT RS256 ditulis dengan `crypto/rsa` standard library (cukup ~40 baris, tidak perlu library JWT). nftables dipanggil lewat `nft -f` dengan input dari template, bukan library netlink, supaya aturan mudah dibaca dan di-review. Migrasi memakai runner kecil buatan sendiri di atas `embed` + tabel `schema_migrations`, karena kita hanya butuh "maju".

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
| 8 | Satu GitHub App milik operator, satu control plane, banyak host; penempatan VM oleh controller | [ADR-0006](adr/0006-operator-owned-app-and-placement.md), §6 |
| 9 | Base image dibangun CI rilis dan diunduh agent; tidak ada image-builder di Compose | §11 |
| 10 | Konfigurasi infrastruktur hanya di `.env`; GitHub App diisi di dashboard dan disimpan terenkripsi di Postgres; compose tanpa path host (Dokploy) | [ADR-0006](adr/0006-operator-owned-app-and-placement.md) |
| 11 | Gitea dan GitLab lewat satu adapter per platform di controller | [ADR-0007](adr/0007-gitea-gitlab-adapters.md) |
| 12 | Pengguna masuk dengan GitLab dan Gitea lewat aplikasi OAuth milik operator; satu akun bisa dikaitkan ke tiga platform | [ADR-0008](adr/0008-gitlab-gitea-login.md) |

## 15. Host yang didukung

- **Debian 12** (kernel 6.1): host kernel yang **divalidasi resmi** oleh Firecracker.
- **Ubuntu 24.04 LTS** (kernel GA 6.8): **tidak termasuk** daftar host kernel yang divalidasi Firecracker (5.10, 6.1, 6.18 menurut [kernel-policy](https://github.com/firecracker-microvm/firecracker/blob/main/docs/kernel-policy.md)). Firecracker menyebut versi lain "might work". Rencana: Ubuntu 24.04 didukung dengan status "best effort", preflight memberi WARN (bukan FAIL) untuk kernel di luar daftar.
- Image Linux x64 dan ARM64. Runner macOS/iOS dan Windows: non-goal v1 (`docs/limitations.md`).
