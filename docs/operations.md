# Operasional sky-runner

Panduan menjalankan sky-runner setelah terpasang: pemantauan, backup, upgrade, rollback, kapasitas, rotasi secret, dan runbook gangguan. Instalasi awal ada di [install.md](install.md).

Semua perintah `sky ...` di bawah memakai alias:

```bash
alias sky='docker compose exec controller /sky-runner'
```

Semua kredensial infrastruktur ada di `.env` (`POSTGRES_PASSWORD`, `GRAFANA_ADMIN_PASSWORD`, opsional `SKY_MASTER_KEY`); tidak ada file secret. Kredensial GitHub App **tidak** ada di `.env`: tersimpan terenkripsi di database.

## 1. Pemantauan

### 1.1 Cek cepat

```bash
sky status        # antrean, VM per status, host, kapasitas vCPU, job 24 jam
sky doctor        # konfigurasi, labels, database, migrasi, host aktif, GitHub App
docker compose ps # semua service harus healthy
```

Dashboard web ada di alamat `SKY_PUBLIC_URL` (akun super admin dibuat di browser saat pertama dibuka): overview, host (tambah lewat modal perintah sekali jalan, kosongkan, cabut), job, kuota tenant, dan pengaturan GitHub App. Sesi berlaku 7 hari dan bisa dicabut dengan Keluar; reset password mencabut semua sesi akun itu. Semua yang ada di dashboard juga tersedia sebagai API JSON di `/api/v1` (cookie sesi hasil login) dan lewat CLI `sky`.

Akun admin lewat CLI:

```bash
sky users                                         # daftar akun beserta perannya
printf "%s\n" "Password-Baru-1!" | docker compose exec -T controller /sky-runner users set-password <email>
docker compose exec -T controller /sky-runner users set-super <email>   # pindahkan super admin
```

Akun pertama adalah super admin: admin lain tidak bisa menurunkan, menonaktifkan, atau menghapusnya dari konsol. Admin bisa menaikkan pengguna yang sudah pernah masuk dengan password menjadi admin, dan menurunkan admin lain menjadi pengguna, di halaman Pengguna.

### 1.2 Prometheus dan Grafana

```bash
docker compose --profile monitoring up -d
ssh -L 3000:127.0.0.1:3000 <host-controller>   # dari laptop, lalu buka http://localhost:3000
```

Login Grafana memakai `GRAFANA_ADMIN_USER` / `GRAFANA_ADMIN_PASSWORD` dari `.env`. Dashboard "sky-runner" terpasang otomatis. Data Prometheus disimpan 15 hari di volume `prometheus_data`.

Metric yang paling penting, dengan ambang awal yang masuk akal (sesuaikan dengan beban kamu):

| Metric | Arti | Perlu dilihat bila |
|---|---|---|
| `sky_runner_queue_oldest_seconds` | umur request VM tertua yang menunggu | > 300 detik |
| `sky_runner_hosts{status="unhealthy"}` | host tanpa heartbeat | > 0 |
| `sky_runner_vm_errors_1h` | VM gagal/timeout 1 jam terakhir | naik terus, atau > 10% dari job |
| `sky_runner_vm_boot_seconds_avg_1h` | waktu VM dibuat sampai runner siap | naik jauh dari biasanya |
| `sky_runner_used_vcpu / sky_runner_capacity_vcpu` | utilisasi kapasitas | > 0.85 lama |
| `sky_runner_tenant_minutes_today` | menit VM per tenant hari ini (UTC) | mendekati kuota tenant |

Contoh aturan alert (tambahkan sendiri ke `deploy/monitoring/prometheus.yml` bila memakai Alertmanager; sky-runner belum menyertakan Alertmanager):

```yaml
groups:
  - name: sky-runner
    rules:
      - alert: SkyRunnerQueueStuck
        expr: sky_runner_queue_oldest_seconds > 300
        for: 5m
      - alert: SkyRunnerHostUnhealthy
        expr: sky_runner_hosts{status="unhealthy"} > 0
        for: 2m
```

### 1.3 Log

| Sumber | Perintah |
|---|---|
| Controller | `docker compose logs -f controller` (JSON; secret tidak pernah ditulis) |
| Reverse proxy | log proxy milikmu (nginx: `/var/log/nginx/`, Dokploy: log Traefik di UI) |
| Host agent | `journalctl -u sky-agent -f` di host agent |
| Konsol VM | `/var/lib/sky-runner/logs/<vm-id>.log` di host agent, maksimal 16 MiB per VM, dihapus otomatis setelah 7 hari |
| Riwayat satu job | `sky logs <job-id>` (id job dari `sky jobs`) |
| Output job | di halaman Actions GitHub, seperti biasa |

## 2. Backup dan restore

Redis tidak perlu di-backup: isinya hanya cache beberapa detik. Yang perlu di-backup:

1. **Database Postgres** (volume `pgdata`): tenant, kuota, host, riwayat job.
2. **File `.env`**. Simpan terenkripsi dan **terpisah** dari backup database: `POSTGRES_PASSWORD` (atau `SKY_MASTER_KEY` bila diisi) adalah kunci yang membuka private key GitHub App di database. Tanpa kunci itu dump database tidak bisa dibuka; kehilangannya berarti mengisi ulang App ID dan private key di dashboard (buat key baru di halaman App).
3. Tidak perlu backup: `/var/lib/sky-runner/images` (diunduh ulang agent dari rilis), `jailer/` dan `logs/` (sementara). Sertifikat TLS milik reverse proxy-mu; backup mengikuti proxy itu.

Backup database harian, misalnya lewat cron di host controller:

```bash
# /etc/cron.d/sky-runner-backup
15 2 * * * root cd /opt/sky-runner && docker compose exec -T postgres pg_dump -U skyrunner -Fc skyrunner > /var/backups/sky-runner-$(date +\%F).dump && find /var/backups -name 'sky-runner-*.dump' -mtime +14 -delete
```

Sesuaikan `/opt/sky-runner` dengan lokasi repo, dan user/nama database dengan `.env`. Uji restore secara berkala:

```bash
docker compose stop controller
docker compose exec -T postgres dropdb -U skyrunner skyrunner
docker compose exec -T postgres createdb -U skyrunner skyrunner
docker compose exec -T postgres pg_restore -U skyrunner -d skyrunner < /var/backups/sky-runner-YYYY-MM-DD.dump
docker compose start controller
sky doctor
```

Data yang hilang di antara backup dan restore tidak fatal: job yang sedang berjalan selesai di GitHub, VM yatim dihancurkan agent lewat heartbeat, dan job yang masih `queued` di GitHub tidak mendapat runner sampai di-rerun.

## 3. Upgrade

Konsol web memberi tahu bila ada rilis baru (notifikasi di bilah atas, dan halaman Pengaturan → Pembaruan), lengkap dengan catatan perubahan dan perintah upgrade. Metric `sky_runner_update_available` bernilai 1 saat itu. Baca catatan rilis dulu. Urutannya: backup database, controller, lalu agent satu host per waktu **hanya bila konsol menandai host itu "Agent lama"**. Base image berganti sendiri bila versinya naik.

Tiga komponen punya versi sendiri, dan controller membawa daftar versi yang cocok dengannya:

| Komponen | Sumber versi | Naik saat |
|---|---|---|
| Control plane | tag `vX.Y.Z` | setiap rilis |
| Agent | `cmd/sky-agent/VERSION` | isi `sky-agent` berubah, termasuk versi Go atau dependensinya |
| Base image | `image/VERSION` (= tag rilis `image-vX.Y.Z`) | `image/` atau `sky-guest` berubah, atau paket Ubuntu/Debian perlu diperbarui |

Controller baru harus tetap bisa melayani agent versi sebelumnya. Bila protokolnya terpaksa berubah, catatan rilis wajib menyebut bahwa agent harus di-upgrade.

### 3.1 Control plane

```bash
docker compose exec -T postgres pg_dump -U skyrunner -Fc skyrunner > /var/backups/sky-runner-pre-upgrade.dump
git fetch --tags && git checkout v<versi-baru>
# ubah SKY_VERSION di .env ke versi baru (tanpa "v")
sudo ./scripts/install-controller.sh    # pull image controller versi itu
```

Dipasang dengan Docker Compose tanpa skrip ([install.md §5a](install.md#5a-docker-compose-tanpa-skrip)): backup database, unduh ulang `docker-compose.yml` dari tag baru (jangan timpa `.env`), ubah `SKY_VERSION` di `.env`, lalu `docker compose pull && docker compose up -d --wait --remove-orphans`.

Dokploy: backup database dulu (`docker exec <container-postgres> pg_dump ...`), ubah `SKY_VERSION` di tab Environment, lalu Deploy.

Migrasi database berjalan otomatis saat controller start dan **hanya maju**. Controller memakai advisory lock, jadi aman bila ter-restart di tengah migrasi.

### 3.2 Host agent

Lewati bila versi agent tidak berubah (halaman Host tidak menandainya; installer juga tidak me-restart agent yang sudah sama).

**Dari konsol:** buka host yang bertanda "Agent lama", lalu tekan **Upgrade agent**. Host berhenti menerima job baru, menunggu VM-nya selesai, lalu agent menjalankan installer dari control plane sendiri (unit sementara `sky-agent-upgrade`) dan kembali menerima job. Selama masih menunggu VM, permintaan bisa dibatalkan. Bila gagal, agent lama tetap berjalan dan alasannya tampil di halaman host; log lengkapnya di `journalctl -u sky-agent-upgrade`. Lakukan satu host per waktu. Bila versi baru tidak mau jalan, host tampil terputus dan harus di-rollback di mesinnya (§4); tidak ada rollback otomatis.

**Di mesinnya:** `sudo sky-agent upgrade` memasang versi yang sama, tetapi langsung: VM yang sedang berjalan ikut berhenti (perintah meminta konfirmasi, `--yes` melewatinya).

Agent sebelum v0.5.0 belum mengenal keduanya, jadi perlu satu kali upgrade manual:

```bash
# kosongkan host dulu: berhenti menerima job baru, tunggu `sky hosts` menunjukkan 0 VM
sky hosts drain <nama-host>
curl -fsSL <SKY_PUBLIC_URL>/install/agent.sh | sudo bash   # skrip versi controller
journalctl -u sky-agent -n 50
sudo ./scripts/check-host-clean.sh   # setelah semua VM selesai
sky hosts undrain <nama-host>        # dari control plane
```

### 3.3 Base image (kernel + rootfs)

Versi base image berasal dari `image/VERSION` yang ditanam di controller, jadi rilis controller tanpa perubahan image tidak memicu unduhan. Setiap host agent mengecek versi itu tiap 15 detik, mengunduh versi baru sekali, dan menukarnya tanpa mengganggu VM yang sedang berjalan. Jalankan satu workflow uji ([test/e2e](../test/e2e/README.md)) setelahnya, termasuk `scripts/verify-isolation.sh`. Versi terpasang di host agent: `cat /var/lib/sky-runner/images/linux-x64/.version`.

Base image kustom: lihat bagian akhir [install.md §5](install.md#5-jalankan-control-plane-docker-compose-tanpa-kvm).

## 4. Rollback

| Komponen | Cara rollback |
|---|---|
| Controller | set `SKY_VERSION` lama di `.env` (Dokploy: tab Environment), lalu `docker compose pull controller && docker compose up -d controller` (Dokploy: Deploy). **Bila rilis baru membawa migrasi database**, binary lama mungkin tidak cocok dengan skema baru: restore dump pre-upgrade (bagian 2) sebelum menjalankan versi lama. Catatan rilis menyebut bila ada migrasi. |
| Host agent | `curl -fsSL <SKY_PUBLIC_URL>/install/agent.sh \| sudo bash -s -- --rollback` (memakai binary `.prev` dari install sebelumnya). |
| Base image | Versi base image dibawa controller, jadi turunkan `SKY_VERSION` di `.env` ke versi lama lalu `docker compose up -d controller` (rilis lama harus masih ada di GitHub); agent mengunduh ulang versi itu dalam semenit. Darurat di satu host: `ln -f vmlinux.prev vmlinux && ln -f rootfs.ext4.prev rootfs.ext4` di `/var/lib/sky-runner/images/linux-x64` (hanya satu versi sebelumnya yang disimpan; akan ditimpa lagi bila versi di control plane berbeda). |
| Label | Diatur di konsol (Mesin → Label), berlaku untuk job berikutnya tanpa restart. `config/labels.yaml` hanya daftar awal. |

## 5. Kapasitas

Kapasitas satu host dihitung agent saat start dan tiap heartbeat (10 detik):

- vCPU untuk VM = jumlah CPU host − `SKY_RESERVED_VCPU` (default 1);
- RAM untuk VM = RAM host, dibulatkan ke GiB terdekat, − `SKY_RESERVED_MEMORY_MIB` (default 1024 MiB);
- disk untuk VM = ruang kosong di `SKY_STATE_DIR` + yang sudah ditulis VM berjalan − `SKY_RESERVED_DISK_GIB` (default 5 GiB; host yang sudah terpasang tetap memakai angka di `/etc/sky-runner/agent.env` sampai Anda mengubahnya: 2 vCPU, 2048 MiB, dan 10 GiB sebelum agent v0.7.1, atau 20 GiB sebelum v0.5.1). Dengan beberapa disk, hitungan dan cadangan ini berlaku per disk, dan satu VM harus muat di satu disk;
- maksimal `SKY_MAX_VMS` VM (default 64).

Tidak ada overcommit: scheduler hanya memberi VM bila vCPU **dan** RAM **dan** disk masih cukup, dan angka yang dipakai adalah hitungan **controller** (total host terdaftar dikurangi VM yang belum `destroyed`), bukan sekadar klaim agent. Banyak VM boleh berjalan bersamaan di satu host selama sumber dayanya cukup. Contoh, host 32 vCPU / 128 GiB / 1 TB NVMe dengan default label:

| Label | vCPU / RAM / disk | Maksimal paralel di host itu |
|---|---|---|
| small | 2 / 4 GiB / 20 GiB | 15 (dibatasi vCPU: 31 / 2) |
| medium | 4 / 8 GiB / 40 GiB | 7 |
| large | 8 / 16 GiB / 80 GiB | 3 |

Scratch disk dibuat sparse, jadi pemakaian disk nyata biasanya jauh di bawah `disk_gib`, tetapi scheduler tetap menghitung ukuran penuh supaya job tidak kehabisan disk di tengah jalan.

**Penempatan antar-host.** Dengan beberapa host, job baru diberikan ke host yang paling lengang (proporsi vCPU bebas terbesar). Host yang lebih sibuk mengalah selama 3 detik pertama sebuah request, lalu host mana pun yang muat boleh mengambilnya; host tanpa heartbeat (> 30 detik) atau `draining` tidak ikut dipertimbangkan. Tidak ada yang perlu diatur: host baru langsung ikut.

**Mengosongkan host** (upgrade agent, pemeliharaan, atau sebelum `revoke`):

```bash
sky hosts drain <nama>      # berhenti menerima job baru; VM yang berjalan dibiarkan selesai
sky hosts                   # tunggu kolom VM = 0
# ... upgrade / pemeliharaan ...
sky hosts undrain <nama>    # terima job lagi
```

Status `draining` bertahan walau agent restart dan mengirim heartbeat; hanya `undrain` yang membukanya.

**Mengelola agent di mesinnya** (tanpa `systemctl` dan `journalctl`):

```bash
sudo sky-agent status               # kondisi service, hubungan ke controller, VM aktif
sudo sky-agent logs -f              # ikuti log (juga: -n 200, --since 1h)
sudo sky-agent stats                # kapasitas, VM aktif + job-nya, riwayat 24 jam dan sejak daftar (--json tersedia)
sudo sky-agent restart              # juga: start, stop, enable, disable
sudo sky-agent upgrade              # pasang versi agent yang dibawa control plane
sky-agent version
```

Installer memasang autocomplete bash (tombol Tab; berlaku di sesi shell baru). Tanpa installer: `source <(sky-agent completion)`.

`status` dan `stats` membaca kredensial host (hanya root) dan bertanya ke controller; `stats` memakai `POST /agent/v1/stats`.

**Melepas host dari mesinnya sendiri.** Di mesin host (sebagai root):

```bash
sudo sky-agent unregister            # matikan service, cabut host di controller, hapus kredensial lokal
sudo sky-agent unregister --purge    # sama, lalu hapus data (base image, log), /etc/sky-runner, unit systemd, dan binary
```

Perintah meminta konfirmasi (`--yes` melewatinya). Urutannya: service dihentikan dulu (VM yang berjalan dibersihkan agent), controller diberi tahu (host berstatus `revoked`, tokennya mati), baru kredensial lokal dihapus. Bila controller tidak terjangkau perintah berhenti dengan pesan galat dan kredensial tetap ada; `--force` membersihkan sisi lokal saja, lalu cabut host dari konsol secara manual. Untuk mendaftar lagi, pakai perintah dari Host, Tambah host.

Tanda kapasitas kurang: `sky_runner_queue_oldest_seconds` sering di atas beberapa menit saat jam sibuk. Pilihannya: tambah host ([install.md §5b](install.md#5b-pasang-host-agent-mesin-ber-kvm-tanpa-docker)), turunkan `max_parallel` tenant yang paling banyak memakai, atau kecilkan label.

Kuota per tenant:

```bash
sky tenants
sky tenants set <installation-id> --max-parallel 4 --max-jobs-per-day 500 --max-minutes-per-day 2000 --max-job-timeout 120
sky tenants set <installation-id> --suspended true      # hentikan sementara
```

Hari kuota dihitung dalam UTC (07.00 WIB).

Layanan bersama: tiap instalasi GitHub App menjadi satu tenant dengan kuota default (4 VM paralel, 200 job dan 600 menit per hari). Naikkan per tenant dengan `sky tenants set`, atau tambah host bila antrean sering menumpuk walau kuota longgar.

### Sandbox

Jatah sandbox ada di konsol, Mesin → Sandbox (tidak lewat CLI). Isi 0 untuk mematikannya; sandbox yang sudah menyala tetap jalan sampai tidur atau dihapus dari daftar di halaman yang sama, dan yang tidur tidak bisa dibangunkan. Restart dan upgrade agent menidurkan semua sandbox di host itu tanpa menghapus isinya. **Upgrade agent** dari konsol menunggu job selesai dulu.

Disk sandbox ada di `<state dir>/jailer/firecracker/sb-*/root/scratch.ext4`. Jangan hapus manual; hapus sandbox-nya dari konsol.

**Host sandbox mati.** Bila R2/S3 diatur (docs/install.md §4.3), membuka sandbox-nya memindahkannya ke host lain setelah 5 menit tanpa heartbeat. Host itu butuh agent v0.11.0, image OS yang sama, dan tempat yang cukup. Host yang tidak akan kembali boleh dicabut: sandbox yang punya cadangan tetap ada. Yang tanpa cadangan hilang, jadi jangan cabut host yang masih bisa diperbaiki. Menghapus host yang sudah dicabut ditolak selama masih ada cadangan sandbox yang terikat padanya. Sebab cadangan gagal ada di daftar sandbox di konsol.

Bila terminal terus "Menyambungkan…", periksa WebSocket di reverse proxy (docs/install.md §3) dan log agent dengan `journalctl -u sky-agent`.

## 6. Rotasi secret

Secret dibaca saat controller start, jadi setiap rotasi diakhiri restart controller.

| Secret | Langkah |
|---|---|
| Webhook secret | Belum ada tombol putar ulang: hapus baris `github.webhook_secret` dari tabel `settings` (`docker compose exec postgres psql -U skyrunner -c "DELETE FROM settings WHERE key = 'github.webhook_secret'"`), restart controller, buka menu GitHub App (nilai baru dibuat dan ditampilkan), lalu tempel di GitHub App → Webhook secret. Webhook di antara dua langkah itu ditolak 401/503; kirim ulang lewat **Advanced → Recent Deliveries**. |
| Private key GitHub App | Di GitHub App, **Generate a private key** baru, tempel di menu GitHub App di dashboard (dicek ke GitHub sebelum disimpan), lalu hapus key lama di halaman App dan file `.pem` yang diunduh. Tanpa restart. |
| Password database | `docker compose exec postgres psql -U skyrunner -c "ALTER USER skyrunner PASSWORD '<baru>'"`, isi `SKY_MASTER_KEY=<password lama>` di `.env` (supaya kredensial GitHub tetap terbaca), ganti `POSTGRES_PASSWORD`, lalu `docker compose up -d --force-recreate postgres controller`. |
| Kunci enkripsi (`SKY_MASTER_KEY`) | Mengganti nilainya membuat kredensial GitHub di database tidak terbuka. Ganti nilainya, restart controller, lalu isi ulang App ID dan private key di dashboard. |
| Password admin / Grafana | Admin: `sky users set-password <email>`. Grafana: ubah `GRAFANA_ADMIN_PASSWORD` di `.env` hanya berlaku untuk database Grafana baru; yang sudah tersimpan di volume diubah lewat UI Grafana. |
| Token host agent | `sky hosts drain <nama>` bila masih ada VM, `sky hosts revoke <nama>`, lalu di host itu jalankan `sudo sky-agent unregister` (atau hapus `/var/lib/sky-runner/agent/credentials.json`) dan daftar ulang dengan perintah dari konsol (Host → Tambah host). |

## 7. Runbook gangguan

### Job tetap "Queued" di GitHub

1. `sky jobs --limit 20`: apakah job itu ada?
   - **Tidak ada:** webhook tidak sampai. Cek GitHub App → Advanced → Recent Deliveries. `401` = webhook secret beda; `404`/`502`/timeout = DNS, TLS, atau reverse proxy tidak menjangkau controller (`curl http://127.0.0.1:8080/healthz` di host control plane). Label job harus diawali `sky-runner` dan ada di Mesin → Label.
   - **Status `rejected`:** kolom keterangan berisi alasannya (kuota, tenant ditangguhkan, label tidak dikenal, job dari fork).
   - **Status `queued` dengan VM:** lihat `sky logs <job-id>`.
2. `sky status` dan `sky hosts`: ada host `active` (bukan `draining`/`unhealthy`) dengan vCPU kosong? Bila tidak, lihat bagian kapasitas.
3. Kalau VM berstatus `failed` berulang, baca `failure_reason` di `sky logs` dan log konsol VM di host agent. Setelah 3 percobaan, request berhenti dicoba ulang; rerun job di GitHub.

### VM yatim (masih berjalan di host tetapi tidak dikenal controller)

Agent melaporkan daftar VM-nya di setiap heartbeat; controller membalas daftar VM yang harus dihancurkan, dan agent menghapusnya. Saat start, agent juga membersihkan sisa chroot, netns, dan aturan nftables dari run sebelumnya. Bila masih ada sisa:

```bash
sudo ./scripts/check-host-clean.sh       # menampilkan sisa proses, netns, tap, mount
sudo systemctl restart sky-agent         # agent membersihkan sisa saat start (menghentikan semua VM)
```

### Host "unhealthy"

Agent tidak mengirim heartbeat selama 90 detik. VM di host itu ditandai gagal dan request yang belum mulai dikembalikan ke antrean (host lain mengambilnya).

```bash
systemctl status sky-agent; journalctl -u sky-agent -n 100
```

Penyebab umum: agent crash, jaringan ke controller putus, TLS controller bermasalah, atau token host dicabut (`401` di log agent). Setelah agent kembali mengirim heartbeat, host otomatis aktif lagi.

### Menambah disk ke host

```bash
sudo sky-agent disk list            # disk yang dikenali agent
sudo sky-agent disk add /dev/sdb    # hanya disk kosong: format ext4, mount di /mnt/sky-…, catat di /etc/fstab
```

Lalu centang disk itu di konsol, halaman host. Disk yang sudah di-mount sendiri tidak perlu `disk add`. Agent menghapus isi `<titik mount>/sky-runner-vms`, jadi jangan simpan apa pun di direktori itu.

Bila disk terpilih tercabut, konsol menandainya **Tidak terpasang**, VM baru dialihkan ke disk lain, dan disk dipakai lagi begitu ter-mount.

### Disk host agent penuh

```bash
df -h /var/lib/sky-runner
du -sh /var/lib/sky-runner/{images,jailer,logs}
```

- `jailer/` besar: ada VM yatim atau VM yang tidak sempat dibersihkan; lihat runbook VM yatim.
- `logs/` besar: hapus log lama (`find /var/lib/sky-runner/logs -mtime +1 -delete`). Log per VM dibatasi 16 MiB.
- `images/<image>/` menyimpan versi aktif dan satu versi sebelumnya (`*.prev`); hapus `*.prev` bila ruang sangat sempit.
- Naikkan `SKY_RESERVED_DISK_GIB` supaya scheduler menyisakan lebih banyak ruang.

### Job menunggu padahal host terlihat kosong

Buka host itu di konsol dan bandingkan ukuran label dengan sisa **vCPU**, **RAM untuk VM**, dan **Disk untuk VM**. Ketiganya harus cukup. **Disk fisik** masih termasuk cadangan host, jadi bukan angka yang dipakai. Pada host dengan beberapa disk, bandingkan dengan sisa tiap disk di bagian **Disk**, bukan jumlahnya. Bila hanya kurang disk, tambah disk, atau kecilkan disk label atau `SKY_RESERVED_DISK_GIB` di `/etc/sky-runner/agent.env`, lalu `sudo sky-agent restart` (VM yang berjalan dihentikan).

### Rate limit API GitHub

Gejalanya di log controller: error `403`/`429` saat membuat JIT config atau menghapus runner. Setiap VM memakai beberapa panggilan API (JIT config, hapus runner, dan cek fork untuk repo publik), dengan token instalasi yang dicache.

- Rate limit dihitung per instalasi GitHub App; batas pastinya bergantung pada jenis akun dan jumlah repo (lihat dokumentasi GitHub tentang rate limit GitHub App; angkanya perlu dicek ulang di sana).
- VM yang gagal mendapat JIT config ditandai gagal, lalu reconciler mengantrekan ulang request-nya (maksimal 3 percobaan). Bila percobaan habis, job tetap `queued` di GitHub; rerun job setelah rate limit pulih.
- Bila sering terjadi, turunkan `max_parallel` tenant yang paling sibuk.

### Webhook ditolak 401 setelah restart

Webhook secret di GitHub App tidak sama dengan yang ditampilkan menu GitHub App di dashboard. Salin ulang nilainya ke GitHub, lalu kirim ulang delivery. `503` berarti App belum dihubungkan di controller.

### Dashboard menampilkan “Buat akun super admin” padahal sudah pernah

Controller tersambung ke database kosong (volume Postgres berbeda atau terhapus). Bila itu tidak disengaja, hentikan, pulihkan database dari backup, dan buka lagi; jangan buat akun baru lebih dulu agar tidak menimpa data yang bisa dipulihkan.

### Lupa password

`printf "%s\n" "Password-Baru-1!" | docker compose exec -T controller /sky-runner users set-password <email>`.

## 8. Checklist rilis

Untuk maintainer, sebelum memberi tag `vX.Y.Z`:

1. `go vet ./...`, `go test -race -p 1 ./...` dengan `SKY_TEST_DATABASE_URL` (Postgres versi yang sama dengan `docker-compose.yml`), `shellcheck`, `hadolint`, `docker compose --profile monitoring config -q`.
2. Uji e2e manual di host KVM nyata ([test/e2e](../test/e2e/README.md)): small, medium, large; job dengan `docker run`; job dibatalkan di tengah; agent di-restart saat job berjalan.
3. `scripts/verify-isolation.sh` lulus di dalam job, dan `scripts/check-host-clean.sh` bersih setelah semua VM selesai.
4. Cek ulang versi yang dipin: image Postgres, Redis (juga di `ci.yml`), Prometheus, Grafana, Go, Firecracker (dan checksum), kernel guest, Actions runner (dan checksum), image Ubuntu dan Debian (`image/Dockerfile`).
5. Cek `GITHUB_API_VERSION` masih didukung GitHub.
6. Catatan rilis menyebut: migrasi database (dan bahwa rollback butuh restore), perubahan konfigurasi atau `.env`, perubahan label default, perubahan kebijakan keamanan.
7. Naikkan default `SKY_VERSION` di `docker-compose.yml` (`${SKY_VERSION:-X.Y.Z}`), `.env.example`, `README.md`, dan `README.id.md`, serta contoh versi di `docs/install.md` (§5a, §5e) dan `ui/site/*/install.md` (cari dengan `grep -rn '<versi-lama>' README* docs/install.md ui/site`, lalu `bun site/build.js` di `ui/`), tulis `docs/releases/vX.Y.Z.md`, merge ke `main`, lalu push tag `vX.Y.Z`. Workflow `ci` membangun image controller (GHCR) dan `sky-agent`, lalu membuat GitHub Release. Base image (`vmlinux`, `rootfs.ext4.gz`, `SHA256SUMS`, attestation) hanya dibangun bila `image/VERSION` belum punya rilis, dan terbit sebagai rilis `image-vX.Y.Z`; build kernel di runner GitHub butuh waktu.
   Bila PR mengubah agent atau image, naikkan `cmd/sky-agent/VERSION` atau `image/VERSION` di PR yang sama; CI menolak bila lupa. Paket Ubuntu dan Debian di image hanya diperbarui saat `image/VERSION` naik, jadi naikkan juga secara berkala untuk patch keamanan.
8. Rilis yang sudah terbit tidak bisa diubah, dan tag `v*` serta `image-v*` tidak bisa dipindah atau dihapus (ruleset repo). Bila ada yang salah, terbitkan versi baru.
9. Setelah rilis jadi, cek `gh attestation verify` pada image dan satu aset, lalu uji `install-controller.sh` di mesin bersih.
