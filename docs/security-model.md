# Security model sky-runner

Status: direview di tahap 7 (2026-12-21) terhadap kode yang ada. Klaimnya dicocokkan lagi dengan kode v0.9.0 pada 2026-12-24. Review berikutnya wajib setelah uji isolasi resmi di host KVM (`scripts/verify-isolation.sh`), yang belum tercatat.

## 1. Asumsi dan penyerang

**Penyerang utama:** siapa pun yang bisa membuat workflow berjalan di sky-runner. Ia menguasai penuh isi VM: root di guest, kernel module (kalau kernel mengizinkan), jaringan guest, Docker di guest. Ia tahu cara kerja sky-runner karena kodenya open-source.

Contoh nyata: anggota tim yang nakal, akun yang dibobol, dependency yang disusupi (supply chain), atau penulis PR dari fork pada repo publik.

**Penyerang sekunder:**

- Pihak di internet yang mengirim request palsu ke endpoint webhook.
- Penyerang di jaringan antara agent dan controller (multi-host).

**Di luar model v1** (dicatat sebagai risiko tersisa): admin host yang jahat, GitHub yang disusupi, serangan side-channel mikroarsitektur kelas berat (dimitigasi sebagian, lihat §8).

## 2. Aset

| Aset | Kenapa penting |
|---|---|
| Private key GitHub App | Bisa membuat token untuk semua instalasi: mendaftarkan runner palsu, mengubah setting repo (izin Administration) |
| Webhook secret | Bisa memalsukan job, memicu pemborosan kapasitas |
| Installation access token | Berlaku 1 jam untuk satu tenant |
| JIT config | Bisa mendaftarkan satu runner di scope tenant dan mencuri satu job beserta secret-nya |
| Kode dan secret job tenant lain | Target utama penyerang lintas tenant |
| Host (kernel, Docker, Postgres, controller) | Menguasai host = menguasai semua tenant |
| Jaringan internal dan cloud metadata | Pivot ke infrastruktur lain, credential cloud |
| Kapasitas (CPU, RAM, disk, bandwidth) | DoS terhadap tenant lain, tagihan |

## 3. Trust boundary

```mermaid
flowchart TB
  subgraph Internet
    GH[GitHub]
    X[Penyerang internet]
  end
  subgraph Host["Host bare metal (trusted)"]
    CD[reverse proxy TLS<br/>milik operator]
    subgraph Compose
      CT[controller<br/>memegang private key]
      PG[(Postgres)]
    end
    AG[host agent<br/>root]
    subgraph J1["Jailer A: uid 60001, netns, cgroup, chroot, seccomp"]
      FC1[firecracker] --> G1[[Guest A - UNTRUSTED]]
    end
    subgraph J2["Jailer B: uid 60002 ..."]
      FC2[firecracker] --> G2[[Guest B - UNTRUSTED]]
    end
  end
  X -. HTTPS .-> CD
  GH -- webhook --> CD
  AG -- HTTPS + token host --> CD
  G1 -. egress publik saja .-> Internet
```

| Boundary | Yang melintas | Kontrol |
|---|---|---|
| B1: Internet → reverse proxy → controller | Webhook, API agent, konsol web, skrip pemasang agent | TLS di reverse proxy milik operator (controller sendiri hanya HTTP, dipublikasikan ke 127.0.0.1 atau jaringan Docker), batas body (proxy + `MaxBytesReader`), rate limit per IP di controller (`X-Forwarded-For` hanya dipercaya dari CIDR `SKY_TRUSTED_PROXIES`, default loopback + jaringan privat), HMAC (webhook), token host (agent), konsol web: password admin, cookie sesi HttpOnly + Secure + SameSite=Strict + HMAC, cek Origin untuk POST (CSRF, terhadap Host atau `SKY_PUBLIC_URL`), CSP `self` tanpa aset eksternal, rate limit login. `/metrics` di listener `:9100` yang tidak dipublikasikan. `/install/*` publik dan berisi skrip yang sama dengan di repo, tanpa token. CLI admin tidak lewat jaringan: hanya `docker compose exec` di host controller |
| B2: agent ↔ controller | Claim, JIT config, laporan | TLS, token host (dari join token sekali pakai, disimpan hash di DB) |
| B3: guest → hypervisor | Semua yang dilakukan job | KVM + Firecracker (device model minimal) + seccomp Firecracker |
| B4: proses firecracker → host | Kalau firecracker berhasil di-escape | Jailer: chroot, uid/gid unik non-root, mount ns, netns, cgroup v2, rlimit |
| B5: guest → jaringan | Paket keluar | netns per VM, nftables default-deny ke privat/host/metadata/VM lain |

## 4. Kontrol utama

### 4.1 Isolasi eksekusi

- Satu job = satu microVM baru. Tidak ada reuse VM, tidak ada disk writable bersama. Rootfs base dipasang read-only di level block device; perubahan masuk ke scratch disk milik VM itu dan dihapus saat destroy.
- Firecracker selalu lewat **jailer**. Setiap VM memakai uid/gid berbeda dari pool, sehingga escape dari satu proses firecracker tidak otomatis memberi akses ke file VM lain.
- cgroup v2 per VM: `cpu.max`, `memory.max`, `memory.swap.max=0`, dan `pids.max`. I/O disk **belum** dibatasi. Ukuran scratch disk dibatasi oleh ukuran file (sparse dengan batas tetap).
- Timeout maksimum job dipaksakan agent dengan SIGKILL, tidak bergantung pada GitHub.

### 4.2 Docker

- **Tidak ada `/var/run/docker.sock` di-mount ke service mana pun**, termasuk service sky-runner sendiri. Ini diuji otomatis (`scripts/verify-isolation.sh` + test yang memeriksa `docker-compose.yml`).
- Docker yang dipakai workflow adalah dockerd **di dalam guest**, milik VM itu. Job boleh menjadi root di guest; itu sudah diperhitungkan karena batasnya adalah hypervisor.
- Base image (kernel + rootfs) dibangun CI rilis lewat `docker buildx build` multi-stage, bukan lewat socket, dan tidak ada service pembangun di Compose. Host agent hanya mengunduh hasilnya (§8, "Base image dipalsukan").

### 4.3 Secret

- Password database ada di `.env` (environment container), bukan file. Itu terlihat lewat `docker inspect` oleh siapa pun yang punya akses Docker di host control plane, yang memang sudah root-equivalent. Private key App dan webhook secret disimpan di Postgres terenkripsi AES-256-GCM dengan kunci turunan `SKY_MASTER_KEY` (default: password database); dump database tanpa `.env` tidak bisa membukanya. Back up `.env` terpisah dari dump. Yang ada di `.env` selain itu (`SKY_PUBLIC_URL`, versi) bukan rahasia.
- Hanya controller yang memegang private key App dan webhook secret. Agent tidak pernah menerima installation token. Karena App dikelola operator, pengguna dan pemilik host tidak pernah memegang secret ini; mereka hanya memasang App atau menjalankan agent dengan token host.
- Logger controller memakai `log/slog` dengan tipe `Secret` yang `LogValue()`-nya `[REDACTED]`. Body webhook dan JIT config tidak pernah di-log.
- Redis hanya menyimpan jawaban baca konsol selama detik sampai satu menit, tanpa ditulis ke disk. Isinya bisa memuat nama repo privat dan isi notifikasi, tetapi tidak pernah sesi, password, token, atau kredensial GitHub. Kuncinya di-hash dan memuat ID pengguna, jadi jawaban satu pengguna tidak sampai ke pengguna lain. Service bawaan tanpa password karena hanya ada di jaringan internal `backend`; jangan memberinya port. Redis di luar jaringan itu harus memakai password dan `rediss://`.
- JIT config tidak disimpan di Postgres. Ia hanya lewat memori controller → TLS → memori agent → vsock → guest.

### 4.4 Webhook

- HMAC-SHA256 atas body mentah, dibandingkan constant-time. Tanpa signature valid: `401`, tidak menyentuh DB.
- Idempotency berdasarkan `X-GitHub-Delivery`.
- Body maksimum 1 MiB (payload `workflow_job` jauh lebih kecil; batas resmi GitHub 25 MB terlalu longgar untuk endpoint publik).
- Rate limit per IP di controller (fixed window di memori: webhook 1200/menit, register dan manifest artefak 10/menit, login 10/menit). IP klien diambil dari `X-Forwarded-For` hanya bila koneksi datang dari proxy tepercaya, dibaca dari kanan, jadi entri yang dipalsukan klien diabaikan.

### 4.5 Sandbox

- Isolasinya sama dengan job: satu microVM per sandbox, jailer, uid sendiri, dan nftables yang sama. Tidak ada JIT config atau token GitHub di dalamnya. TCP port 25 keluar diblokir.
- Terminal, port, dan SSH hanya untuk pemiliknya; admin bisa melihat daftar dan menghapus, tidak bisa membuka isinya dari konsol. Kepemilikan diperiksa saat menyambung dan diulang tiap 30 detik. WebSocket dari situs lain ditolak lewat `Origin`.
- Isi sesi diteruskan tanpa dibaca atau dicatat. SSH terenkripsi dari komputer pengguna sampai VM, dengan kunci host yang dilaporkan controller.
- Token `sky-sbx` disimpan sebagai hash, berlaku 30 hari, bisa dicabut di halaman Akun, dan ditolak di `/api/v1`. Kode persetujuan sekali pakai, berlaku 10 menit.
- Cadangan (bila R2/S3 diatur): kunci bucket hanya di controller. Host mendapat alamat bertanda tangan yang berlaku satu jam untuk satu potongan, hanya selama ia memegang sandbox itu: unggah saat tidur, unduh saat memulihkan. Alamatnya tidak ditulis ke log. Isi disk terbaca oleh siapa pun yang bisa membaca bucket, jadi batasi kuncinya ke bucket itu.

## 5. Pengiriman JIT config ke guest

Pilihan yang dievaluasi:

| Opsi | Masalah |
|---|---|
| Environment variable global / kernel cmdline | Terlihat di `/proc/cmdline`, log boot, dan `ps` di host (cmdline proses firecracker) |
| MMDS (metadata service Firecracker) | Bisa dibaca terus selama VM hidup lewat HTTP 169.254.169.254 di dalam guest; harus dibersihkan manual |
| Config drive read-only | File tetap ada selama VM hidup; perlu satu block device tambahan per VM |
| **vsock sekali pakai** (dipilih) | Agent mendengarkan `<uds_path>_7000` di dalam chroot VM itu sendiri, mengirim config ke koneksi pertama, lalu menutup listener |

Socket vsock berada di chroot jailer milik VM itu, jadi VM lain tidak bisa menyambungnya. Proses `sky-guest` mengambilnya sebelum workflow apa pun berjalan, lalu menyerahkannya ke `run.sh` lewat argumen. Job di VM itu secara teori masih bisa membaca config dari memori proses runner; itu diterima karena config hanya berlaku untuk VM yang sama dan runner sudah memakainya.

## 6. Jaringan

Default-deny untuk semua tujuan non-publik:

- Diblok: `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, `169.254.0.0/16` (termasuk metadata cloud `169.254.169.254`), `127.0.0.0/8`, `0.0.0.0/8`, `224.0.0.0/4`, `240.0.0.0/4`, semua alamat host, subnet VM lain.
- Diizinkan: egress ke internet publik (dibutuhkan untuk GitHub, registry, package manager). Allowlist/denylist tambahan bisa dikonfigurasi.
- Input dari VM ke host: drop seluruhnya. Guest tidak butuh layanan host.
- Spoofing: aturan memastikan paket dari veth VM memakai alamat sumber milik VM itu.
- IPv6 guest dimatikan di v1.

Risiko tersisa yang jujur: egress publik terbuka berarti job bisa mengirim data keluar (exfiltrasi) atau dipakai untuk penyalahgunaan (spam, scan, crypto mining). Itu sama dengan runner GitHub-hosted. Mitigasi: kuota menit, batas bandwidth VM job (belum ada; sandbox sudah dibatasi 100 Mbit/s per arah), dan log koneksi per VM (opsional).

## 7. Kebijakan fork PR (repo publik)

Default: **tolak** job yang dipicu PR dari fork untuk repo publik.

Masalahnya lebih halus dari kelihatannya, dan ini harus dipahami operator:

1. Payload `workflow_job` tidak langsung menyatakan "ini dari fork". Controller membaca workflow run (`GET /repos/{owner}/{repo}/actions/runs/{run_id}`) dan membandingkan `head_repository` dengan `repository` untuk event `pull_request*`. **(perlu dicek ulang: field persis dan event mana saja yang relevan, termasuk `pull_request_target` dan `workflow_run`)**
2. Menolak provisioning untuk job fork **tidak cukup**. Runner JIT mengambil job mana pun yang cocok labelnya (architecture §3). Kalau job fork dan job tepercaya antre bersamaan, runner yang dibuat untuk job tepercaya bisa mengambil job fork.
3. Karena itu ada lapis kedua di dalam guest: hook `ACTIONS_RUNNER_HOOK_JOB_STARTED` yang membaca `GITHUB_EVENT_PATH` dan menggagalkan job sebelum langkah pertama kalau berasal dari fork. **(perlu dicek ulang: perilaku hook job-started pada runner versi yang dipin)**
4. Lapis ketiga, disarankan di dokumentasi: aktifkan "Require approval for all external contributors" di setting Actions repo publik, dan untuk org gunakan runner group yang dibatasi ke repo tertentu.

Untuk Gitea, controller membaca nomor pull request dari workflow run lalu membandingkan repo asalnya. Event pull request yang asalnya tidak bisa dipastikan (misalnya `pull_request_target`) dianggap dari fork. Hook `job-started` tidak dipakai di sana karena environment-nya bisa diatur workflow. Gantinya, controller menghentikan VM yang ternyata mengambil job yang sudah ditolak; job itu bisa sempat berjalan beberapa detik. Pipeline fork GitLab berjalan di project fork, jadi tidak pernah masuk ke project yang terhubung (ADR-0007).

Token Gitea dan GitLab disimpan terenkripsi, terikat ke alamat server dan pemiliknya, dan tidak pernah dikirim ke agent atau VM. VM hanya menerima kredensial satu runner sekali pakai.

Pengguna juga bisa mengaitkan akun GitLab dan Gitea-nya sendiri (ADR-0008). Token OAuth dan refresh token-nya disimpan terenkripsi dengan cara yang sama, berbeda dengan token GitHub pengguna yang tidak disimpan. Scope-nya luas (`api` di GitLab; akses penuh di Gitea sebelum 1.23), jadi controller yang disusupi berarti repo semua akun terkait ikut terbuka. Webhook secret berbeda per repo. Akun tidak pernah digabung lewat kesamaan email, dan admin tetap masuk dengan password.

Kenapa fork berbahaya meski isolasi microVM kuat: job tetap menerima `GITHUB_TOKEN` dan cache, bisa meracuni cache Actions, menghabiskan kuota, dan memakai egress host untuk penyalahgunaan yang tercatat atas IP operator.

## 8. Ancaman dan mitigasi

| Ancaman | Mitigasi | Risiko tersisa |
|---|---|---|
| Webhook palsu | HMAC, body limit, rate limit | Kalau webhook secret bocor, penyerang bisa memicu VM sampai batas kuota |
| Replay webhook | Idempotency GUID | Replay dengan GUID baru butuh secret |
| Escape guest → firecracker | Device model minimal Firecracker, seccomp bawaan Firecracker | Bug KVM/Firecracker 0-day. Mitigasi: update cepat (operations runbook) |
| Escape firecracker → host | Jailer: chroot, uid unik, mount ns, netns, cgroup. PID namespace belum dipakai (architecture §10.1) | Bug kernel host. Jailer sendiri berjalan sebagai root sebelum drop privilege |
| VM A menyerang VM B lewat jaringan | netns per VM, drop antar-subnet VM | Tidak ada |
| VM menyerang host/LAN/metadata | nftables default-deny | Salah konfigurasi allowlist oleh operator |
| Data tersisa antar-job | Scratch disk baru per job, rootfs read-only, file dihapus | Data di file sparse yang dihapus bisa tersisa di blok disk host; hanya terbaca oleh root host. Enkripsi disk host disarankan |
| DoS kapasitas oleh satu tenant | Kuota paralel/harian/menit, cgroup, timeout | Bandwidth VM job dan I/O disk semua VM belum dibatasi |
| Job membanjiri serial console untuk memenuhi disk host | Log konsol per VM dibatasi 16 MiB di agent, dihapus setelah 7 hari (tmpfiles) | Tidak ada |
| Tebak password admin web | PBKDF2-HMAC-SHA256 600.000 iterasi, perbandingan waktu-konstan (termasuk untuk username yang tidak ada), rate limit login dan setup 10/menit per IP, password minimal 8 karakter (huruf kecil, kapital, angka, simbol) | Kalau password bocor, penyerang bisa melihat repo/tenant/host, membuat join token, mencabut host, dan mengubah kuota (bukan membaca secret GitHub). Ganti password = semua sesi batal |
| Pengunjung pertama mengklaim akun super admin | Halaman setup hanya ada selama tabel `users` kosong (transaksi dengan kunci advisory, jadi dua setup bersamaan tidak sama-sama berhasil); setelah itu endpoint selalu 409 | **Siapa pun yang mencapai control plane lebih dulu menjadi super admin.** Buat akun segera setelah deploy, atau batasi akses ke proxy dulu (docs/install.md §5) |
| Admin lain menurunkan, menonaktifkan, atau menghapus super admin | Kolom `users.super_admin` (paling banyak satu, selalu berperan admin) diperiksa di transaksi store untuk setiap ubah peran, nonaktifkan, dan hapus, sehingga API menolak dengan 403 walau UI dilewati. Promosi hanya untuk akun aktif yang pernah masuk. Admin yang punya password ditolak masuk lewat GitHub, GitLab, atau Gitea; penurunan mencabut sesi admin orang itu; selalu tersisa minimal satu admin aktif | Admin tanpa password masuk lewat akun platformnya, jadi akun platform yang dibobol membuka control plane (konsol memperingatkan saat promosi). Admin biasa tetap bisa menurunkan admin biasa lain. Super admin hanya bisa dipindahkan dari mesin control plane (`sky-runner users set-super`) |
| Sesi dicuri/dipakai ulang | Token acak 256-bit, hanya hash SHA-256 yang disimpan, cookie HttpOnly + SameSite=Strict + Secure di balik https, logout dan reset password mencabut sesi di server, kedaluwarsa 7 hari | Token yang bocor valid sampai logout atau kedaluwarsa |
| Webhook sebelum App dikonfigurasi | Secret kosong ditolak 503 (HMAC dengan kunci kosong tidak boleh dianggap valid) | Tidak ada |
| CSRF terhadap konsol | Cookie SameSite=Strict, POST ditolak bila `Origin`/`Sec-Fetch-Site` lintas situs, form-action `self` | Tidak ada |
| Base image dipalsukan | Agent hanya mengunduh lewat HTTPS dari URL yang ditetapkan control plane dan memverifikasi setiap file terhadap `SHA256SUMS` rilis; rilis dibangun CI dengan attestation asal-usul (`gh attestation verify`) | `SHA256SUMS` diambil dari lokasi yang sama dengan file, jadi agent mempercayai GitHub dan TLS (sama seperti unduhan Firecracker). Verifikasi attestation di agent sendiri belum ada |
| Cek pembaruan dimanipulasi | Controller hanya membaca `GET /repos/<repo>/releases/latest` (tanpa token, tanpa data tenant), tidak mengunduh atau memasang apa pun; catatan rilis di-escape seluruhnya (tanpa tautan/HTML dari sumber); tautan rilis dipaksa ke github.com | Pemberitahuan palsu hanya bisa mengajak admin upgrade; perintah upgrade tetap dijalankan admin sendiri dari tag git. Pengecekan ini tidak bisa dimatikan |
| Artefak agent dipalsukan atau dicuri | Unduhan hanya lewat HTTPS dengan join token yang masih berlaku atau token host; installer memverifikasi sha256 dari manifest controller; nama file allowlist | Artefak tidak berisi secret, jadi pencurian berdampak kecil. Bila controller disusupi, ia bisa menyajikan agent palsu; ini sama dengan risiko "controller disusupi" |
| Log atau nama repo privat terlihat pengguna lain | Detail repo privat dibuang di query SQL, bukan di UI. Log privat hanya untuk pemilik akun, atau anggota organisasi yang izinnya atas repo itu dicek ke GitHub saat dibuka; repo publik dicek ulang karena bisa dijadikan privat. Jawaban "tidak boleh" sama dengan "tidak ada" (404). Job dari sebelum migrasi 0013 dianggap privat | Halaman runner aktif dan kapasitas publik di internet (120 permintaan/menit per IP): nama akun GitHub pemilik repo privat, waktu runnernya, total kapasitas, serta jumlah, keadaan, dan beban tiap host (tanpa nama, alamat, atau ID) terlihat siapa saja. Nama repo publik yang baru dijadikan privat masih bisa terlihat sampai job itu selesai |
| Pendaftaran terbuka disalahgunakan | Mati secara bawaan, hanya admin yang bisa membuka (dengan konfirmasi). Akun baru selalu berperan pengguna, limit global berlaku per instalasi, dan log dibatasi 30 permintaan/menit per pengguna | Orang asing menjalankan kode di host Anda, dengan isolasi microVM. Satu orang bisa punya banyak akun GitHub |
| Join token di perintah pemasangan bocor | Token sekali pakai, berlaku 1 jam, hanya ditampilkan sekali di konsol (disimpan sebagai hash). Modal menunjukkan begitu token dipakai, jadi pendaftaran oleh pihak lain langsung terlihat | Token ada di argumen `bash` selama pemasangan (terlihat di `ps` mesin agent) dan di riwayat shell. Penyerang yang memakainya lebih dulu bisa mendaftarkan host palsu yang menerima JIT config job; cabut host asing di konsol. Mesin agent sebaiknya hanya bisa diakses admin |
| Skrip pemasang (`curl ... \| sudo bash`) diubah di jalan | Skrip diambil dari control plane sendiri lewat HTTPS (installer menolak `http://` kecuali `--allow-http` untuk uji lokal); isi skrip dibungkus fungsi sehingga unduhan yang terputus tidak dijalankan setengah | Kepercayaan sama dengan TLS dan reverse proxy milik operator. Yang ingin memeriksa dulu bisa mengunduh, membaca, lalu menjalankan file itu, atau memakai `scripts/install-agent.sh` dari tag rilis |
| Penyalahgunaan setelah host dicabut | `sky hosts revoke` menolak token host, menandai VM-nya gagal, dan mengantrekan ulang request yang belum mulai | VM yang sudah berjalan di host itu tetap hidup sampai agent dihentikan; hentikan service di host tersebut |
| Side-channel CPU (Spectre-class) | Disarankan: kernel host dengan mitigasi aktif, SMT dimatikan untuk multi-tenant tidak tepercaya (lihat [prod-host-setup Firecracker](https://github.com/firecracker-microvm/firecracker/blob/main/docs/prod-host-setup.md)) | Mitigasi penuh mengurangi performa; keputusan operator |
| Token host agent dicuri | Token unik per host, bisa dicabut (`sky-runner hosts revoke`), hanya bisa claim/lapor | Pencuri bisa menerima JIT config untuk VM yang di-claim atas nama host itu |
| Agent melaporkan kapasitas palsu untuk menyedot job | Controller memakai yang lebih kecil antara laporan agent dan hitungannya sendiri (total terdaftar − VM aktif), dan hanya host `active` yang mendapat pekerjaan (architecture §6) | Host terdaftar yang jahat tetap bisa mengambil job selama kapasitas terdaftarnya muat; mitigasi: cabut host |
| Host bersama untuk banyak tenant | Setiap job satu microVM baru; tidak ada VM, disk, atau cache yang dipakai ulang antar-tenant; runner JIT hanya terdaftar di scope tenant-nya | Isolasi antar-tenant = hypervisor (lihat Side-channel CPU). Host milik tenant tertentu belum ada |
| Controller disusupi | Container non-root, read-only rootfs, tanpa capability, kredensial GitHub App terenkripsi di database | Controller = semua tenant, dan sejak agent v0.5.0 juga root di setiap host agent: tombol Upgrade agent membuat agent menjalankan installer dari controller sebagai root. Siapa pun yang memegang akun admin konsol hanya bisa memicu versi yang dibawa controller, bukan memilih isinya. Ini titik paling sensitif |
| Sandbox dipakai untuk phishing, spam, atau scan | Mati secara bawaan, jatah diatur admin, port 25 diblokir, VM mati saat tidak dipakai, dan admin bisa menghapus sandbox mana pun | Egress publik terbuka seperti pada job, atas nama IP host. Alamat trycloudflare.com bisa dibuka siapa pun |
| Korban ditipu menyetujui login CLI orang lain | Halaman persetujuan menampilkan nama perangkat dan kode, dengan peringatan; kode sekali pakai dan berlaku 10 menit | Pengguna yang tetap menyetujui memberi akses SSH ke semua sandbox-nya sampai izinnya dicabut |
| Fork PR | §7 | Lihat §7 |
| Izin App terlalu luas | Hanya izin di architecture §9.1 | **Administration: write** di level repo memang luas (bisa mengubah setting repo). GitHub tidak menyediakan izin lebih sempit untuk JIT level repo. Instalasi di org lebih disarankan (izin "Self-hosted runners" saja) |

## 9. Keputusan yang sengaja tidak diambil di v1

- Tidak ada GPU / PCI passthrough (memperbesar permukaan serangan).
- Tidak ada snapshot/restore VM untuk mempercepat boot (memori snapshot berbagi entropi dan state RNG antar-VM; butuh penanganan khusus).
- Tidak ada cache bersama antar-job di host (akan menjadi jalur kebocoran antar-tenant). Cache memakai `actions/cache` milik GitHub.
