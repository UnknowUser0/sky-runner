# Rancangan: VM sandbox

Status: disetujui 23 Desember 2026.

Keterangan sumber: **[Anda]** = keputusan pemilik proyek, **[usul]** = pilihan perancang yang boleh dikoreksi.

## Tujuan

Pengguna yang punya akun bisa membuat VM Linux sekali pakai di host sky-runner, memakainya lewat terminal di browser, dan membagikan aplikasi HTTP di dalamnya lewat tautan. Contohnya fitur utama [instantbox](https://github.com/instantbox/instantbox), tetapi memakai microVM Firecracker, bukan container.

Sandbox memakai kapasitas yang sedang menganggur. Job CI tetap pekerjaan utama host.

### Termasuk

- Semua pengguna berakun boleh membuat sandbox selama kapasitas tersedia. **[Anda]**
- Admin mengatur berapa bagian dari total kapasitas yang boleh dipakai sandbox. Bagian yang menganggur tetap bisa dipakai runner. **[Anda]**
- Port di dalam sandbox bisa dipublikasikan ke internet, hanya sebagai HTTP, lewat terowongan Cloudflare. **[Anda]**
- SSH ke sandbox dan penerusan port langsung ke komputer pengguna, lewat `sky-sandbox-cli` yang dipasang pengguna. **[Anda]**
- Terminal di browser, batas waktu, perpanjangan, dan penghapusan otomatis. **[usul, dari instantbox]**

### Tidak termasuk

- Distro selain Ubuntu 24.04. Tiap distro butuh rootfs yang dibangun dan diperbarui sendiri.
- Berbagi terminal dengan orang lain, unggah berkas lewat konsol, snapshot, dan sandbox permanen.
- SSH tanpa CLI, dan mempublikasikan TCP selain HTTP ke internet. Lewat CLI, port TCP apa pun boleh diteruskan karena hanya terbuka di komputer pengguna sendiri.
- Perintah CLI untuk membuat atau menghapus sandbox, menyalin berkas, dan integrasi editor. Semuanya bisa ditambah belakangan di atas jalur SSH yang sama.

### Yang tidak boleh terjadi

- Job CI dihentikan demi sandbox.
- Sandbox terus hidup tanpa ada yang mengingatnya.
- Pengguna lain, termasuk admin, membuka terminal sandbox milik orang.
- Host harus membuka port masuk.

## Yang dilihat pengguna

Halaman **Sandbox** di workspace pengguna:

```
Sandbox                                        [Buat sandbox]
uji-nginx   Ubuntu 24.04   2 vCPU, 4 GiB, 20 GiB   sisa 42 mnt
            [Buka terminal]  [Perpanjang]  [Hapus]
            Port 3000   https://acak-kata.trycloudflare.com  [Salin] [Tutup]
```

**Membuat.** Isi nama, ukuran, dan lama.

| Ukuran | vCPU | RAM | Disk |
|---|---|---|---|
| Kecil | 1 | 2 GiB | 10 GiB |
| Sedang (bawaan) | 2 | 4 GiB | 20 GiB |
| Besar | 4 | 8 GiB | 40 GiB |

Lama: 1 (bawaan), 4, 12, atau 24 jam. Boleh diperpanjang selama total sejak dibuat tidak lebih dari 24 jam. **[usul]**

Kalau belum bisa dibuat, tombol tidak sekadar mati. Pesannya menyebut sebab: jatah sandbox penuh, host sedang penuh oleh job, batas per pengguna tercapai, atau belum ada host yang mendukung.

**Terminal.** Satu sesi shell per sandbox sebagai user `runner`, dengan `sudo` tanpa password dan Docker. Menutup tab tidak mematikan shell. Membukanya lagi menampilkan 256 KiB keluaran terakhir. Dua tab milik pengguna yang sama melihat sesi yang sama.

**Port.** Pengguna mengetik nomor port, menunggu beberapa detik, lalu mendapat alamat HTTPS acak. Maksimal 3 port per sandbox. Dialognya menyebut bahwa siapa saja yang memegang tautan bisa membukanya. Kalau aplikasinya belum berjalan, pengunjung melihat halaman galat dari Cloudflare.

**SSH dan port ke komputer sendiri.** Pengguna memasang `sky-sandbox-cli` sekali, lalu:

```
sky-sandbox-cli login https://konsol-anda.com   buka browser, cocokkan kode, setujui
sky-sandbox-cli list                            sandbox milik saya
sky-sandbox-cli ssh uji-nginx                   masuk lewat SSH
sky-sandbox-cli forward uji-nginx 3000          localhost:3000 di komputer saya
sky-sandbox-cli forward uji-nginx 8080:80       localhost:8080 ke port 80 di sandbox
```

- `forward` menerima beberapa port sekaligus dan berjalan sampai ditekan Ctrl+C. Port hanya terbuka di `127.0.0.1`, jadi komputer lain di jaringan yang sama tidak bisa memakainya. Jika port lokal sudah terpakai, perintah berhenti dengan pesan yang menyebut port itu.
- Tiap perintah `ssh` adalah shell baru, terpisah dari sesi terminal di browser.
- Halaman Sandbox menampilkan perintah siap salin dan tautan unduhan untuk Windows, macOS, dan Linux.
- Halaman akun menampilkan perangkat CLI yang pernah masuk, dengan tombol **Cabut**.

**Peringatan akhir waktu.** Notifikasi konsol 10 menit sebelum habis. Setelah habis, VM dan isinya dihapus permanen.

## Yang dilihat admin

Halaman **Sandbox** di menu Mesin:

```
Jatah sandbox           dari total semua host
vCPU   [ 10 ]  / 30     terpakai sandbox 4
RAM    [  8 ]  / 40 GiB terpakai sandbox 4
Disk   [ 60 ]  / 200 GiB terpakai sandbox 20
Sandbox per pengguna [ 1 ]      Lama maksimal [ 24 ] jam
```

- Nilai awal semua jatah 0, artinya fitur mati dan menunya tidak tampil bagi pengguna. **[usul]**
- Di bawahnya ada daftar semua sandbox (pemilik, host, ukuran, sisa waktu, port terbuka) dengan tombol **Hapus**. Admin tidak bisa membuka terminalnya.
- Menurunkan jatah tidak menghapus sandbox yang sedang berjalan; hanya menahan yang baru.
- Daftar memakai pagination server seperti halaman lain.

## Aturan kapasitas

1. Jatah adalah batas atas, bukan ruang yang dikunci.
2. Sandbox baru dibuat hanya jika **semua** ini benar:
   - pemakaian sandbox ditambah ukuran baru tidak melewati jatah vCPU, RAM, dan disk;
   - pengguna belum mencapai batas jumlahnya;
   - ada satu host aktif yang muat, memakai hitungan yang sama dengan penjadwal CI;
   - di host itu tidak ada job yang sedang menunggu dan muat. Job yang tertahan limit tenant-nya sendiri tidak dihitung.
3. Tidak ada antrean sandbox. Kalau tidak muat, permintaan ditolak dengan alasannya.
4. Sandbox yang sudah berjalan tidak dihentikan oleh job. Karena itu jatah adalah alat admin untuk menjamin ruang CI.
5. Host dengan ruang terlonggar dipilih lebih dulu.
6. Pemeriksaan dan pencatatan terjadi dalam satu transaksi dengan mengunci baris host dan kunci jatah, jadi dua permintaan bersamaan tidak bisa melewati jatah.

## Pendekatan yang dipertimbangkan

### Port HTTP

| | Untung | Rugi |
|---|---|---|
| Subdomain lewat server konsol | Kendali penuh | Perlu domain dan sertifikat wildcard |
| Port acak di host | Tanpa domain | Host harus punya IP publik; tanpa HTTPS |
| **Terowongan Cloudflare (dipilih) [Anda]** | Tanpa domain, HTTPS langsung, host tetap tertutup | Bergantung pada pihak ketiga |

Memakai *quick tunnel*, yaitu terowongan tanpa akun. Batasannya menurut [dokumentasi Cloudflare](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/trycloudflare/):

- ditujukan untuk uji coba dan pengembangan, bukan produksi;
- maksimal 200 permintaan bersamaan, selebihnya mendapat 429;
- Server-Sent Events tidak didukung.

Ini cocok untuk sandbox berumur jam. Kalau kelak perlu alamat tetap, gantinya terowongan bernama memakai akun dan domain sendiri, tanpa mengubah bagian lain.

### Penyimpanan data

| | Untung | Rugi |
|---|---|---|
| Menambah jenis baru di tabel `vms` | Hitungan kapasitas otomatis benar | `vms` wajib terikat tenant dan job; puluhan query harus dilonggarkan, termasuk yang menjaga detail repo privat |
| **Tabel `sandboxes` sendiri (dipilih) [usul]** | Alur CI tidak tersentuh | Query kapasitas harus menjumlahkan dua tabel |

### Jalur terminal dan SSH

| | Untung | Rugi |
|---|---|---|
| Satu koneksi per sandbox untuk semuanya | Sedikit koneksi | Perlu protokol multiplex dan pengaturan aliran buatan sendiri; satu unduhan besar bisa menahan terminal |
| **Satu koneksi per sesi, dibuka agent saat diminta (dipilih) [usul]** | Tiap sesi terpisah; vsock Firecracker sudah mendukung banyak koneksi dari host | Agent perlu satu koneksi kendali yang selalu terbuka |

### SSH

| | Untung | Rugi |
|---|---|---|
| Membuka port SSH di host atau controller | Tanpa CLI | Port masuk baru yang terbuka ke internet, bertentangan dengan syarat host tertutup |
| Protokol shell dan port buatan sendiri | Tidak perlu `sshd` | Menulis ulang yang sudah dikerjakan SSH |
| **SSH asli di dalam jalur WebSocket (dipilih) [Anda: lewat CLI; usul: caranya]** | Terenkripsi dari komputer pengguna sampai VM; penerusan port sudah termasuk; tetap lewat HTTPS 443 | Komputer pengguna perlu perintah `ssh`, yang tersedia di Windows 10 ke atas, macOS, dan umumnya Linux |

## Cara kerjanya

```
browser          --WebSocket-->  controller  <--WebSocket keluar--  agent  --vsock-->  sky-guest (VM)
sky-sandbox-cli  --WebSocket-->  controller  <--WebSocket keluar--  agent  --vsock-->  sshd (VM)
pengunjung       --HTTPS------>  Cloudflare  <--koneksi keluar-----------------------  cloudflared (VM)
```

Membuka satu sesi (terminal atau SSH):

1. Controller memeriksa pemilik, lalu mengirim nomor sesi sekali pakai ke agent lewat koneksi kendali.
2. Agent membuka WebSocket baru ke controller dengan nomor itu, dan membuka koneksi vsock ke port tujuan di VM (`CONNECT <port>`, [dokumentasi Firecracker](https://github.com/firecracker-microvm/firecracker/blob/main/docs/vsock.md)).
3. Controller dan agent hanya meneruskan byte. Sesi yang tidak tersambung dalam 10 detik dibatalkan dengan pesan.

Agent hanya boleh menyambung ke tiga port vsock tetap (terminal, kendali, dan SSH), dan hanya ke VM sandbox.

### Controller

- Migrasi `0015`: tabel `sandboxes` (`id` berawalan `sb-`, `user_id`, `host_id`, `name`, ukuran, `image`, `status`, `ports` JSON, `created_at`, `expires_at`, `destroyed_at`, `failure_reason`) dan index untuk baris yang hidup.
- Status: `provisioning`, `booting`, `running`, `stopping`, `destroyed`, `failed`.
- Tabel `cli_tokens` (hash token, pengguna, nama perangkat, kunci publik SSH, terakhir dipakai, kedaluwarsa) di migrasi yang sama.
- Setelan `sandbox` di tabel `settings`: tiga jatah, jumlah per pengguna, lama maksimal.
- API pengguna `/api/v1/me/sandboxes`: daftar, buat, perpanjang, hapus, buka port, tutup port, dan WebSocket terminal. API admin `/api/v1/sandboxes`: daftar, hapus, setelan.
- API CLI terpisah di `/api/cli/v1` dan hanya menerima token CLI, bukan cookie: mulai login, ambil hasil login, daftar sandbox, dan WebSocket SSH. Token CLI tidak berlaku di API lain.
- Membuat sandbox langsung memesan tempat di host yang dipilih. Agent host itu mengambilnya lewat `claim` yang sudah ada, dalam sekitar satu detik. Jika tidak diambil dalam 60 detik, sandbox ditandai gagal dan tempatnya dilepas.
- Reconciler menghentikan sandbox yang lewat waktu, dan yang pemiliknya dinonaktifkan atau dihapus.

**Tempat yang wajib ikut menghitung sandbox:** `hostFreeSQL` (penempatan CI), daftar dan detail host, kapasitas publik, grafik beban, heartbeat (sekarang meminta agent menghapus VM yang tidak dikenal), penandaan host mati, pencabutan host, dan jawaban `sky-agent stats`. Halaman publik tidak menampilkan sandbox, hanya angkanya dalam kapasitas terpakai.

### Agent (v0.6.0)

- Memakai ulang `Start`, jaringan, disk, cgroup, dan `Destroy`. ID `sb-` ikut sah.
- Satu WebSocket kendali per host ke controller, disambung ulang dengan jeda bertambah bila terputus. Isinya hanya permintaan membuka sesi.
- Satu WebSocket per sesi. Agent tidak menafsirkan isinya.

### Guest (base image v0.6.0)

- Boot arg `sky.sandbox=1` membuat `sky-guest` menjalankan mode sandbox: jaringan dan Docker seperti biasa, lalu shell, bukan runner GitHub.
- Port vsock kendali memakai pesan berbingkai: keluaran, masukan, ukuran layar, buka port, tutup port, keadaan port, dan izinkan kunci SSH. Panjang pesan dibatasi 64 KiB di kedua sisi.
- Shell terminal dan 256 KiB keluaran terakhirnya disimpan `sky-guest`, jadi tetap ada saat semua tab ditutup.
- `openssh-server` ditambahkan ke image. `sshd` tidak mendengarkan di jaringan; `sky-guest` menjalankannya per koneksi vsock. Hanya user `runner`, hanya kunci publik, tanpa password dan tanpa root. Kunci host dibuat baru tiap VM.
- `cloudflared` ditanam di image dengan versi dan checksum terkunci. Satu proses per port, tanpa hak root, dengan `HOME` kosong karena quick tunnel tidak jalan bila ada berkas konfigurasi. `sky-guest` membaca alamatnya lalu mengirimkannya ke controller.

### CLI (`cmd/sky-sandbox-cli`)

- Satu berkas tanpa instalasi untuk Windows, macOS, dan Linux, masing-masing amd64 dan arm64. Diunggah ke rilis GitHub bersama checksum dan attestation, dengan versi yang sama dengan controller.
- Memakai `ssh` dan `ssh-keygen` milik komputer pengguna. CLI menyediakan jalurnya sebagai `ProxyCommand`, jadi tidak ada implementasi SSH baru.
- Saat login, CLI membuat pasangan kunci khusus. Kunci privat tidak pernah meninggalkan komputer pengguna.
- Saat menyambung, controller memasang kunci publik perangkat itu ke VM dan mengembalikan kunci host VM. CLI menguncinya, jadi tidak ada pertanyaan "are you sure" dan server palsu ditolak.
- Token dan kunci disimpan di folder konfigurasi pengguna, hanya bisa dibaca pemiliknya.

### Dependensi baru

- Go: `github.com/coder/websocket` di controller, agent, dan CLI. Standard library tidak punya WebSocket.
- UI: `@xterm/xterm` dan addon ukuran layar, dimuat hanya saat terminal dibuka.
- Image: `openssh-server` dan `cloudflared` (Apache-2.0, sekitar 40 MB sebelum kompresi).

## Keamanan

Sandbox memberi terminal dengan internet kepada setiap pemilik akun. Kalau pendaftaran dibuka, itu berarti siapa saja.

- **Isolasi:** sama dengan job CI, yaitu microVM, jailer, dan larangan ke jaringan privat, host, serta metadata cloud.
- **Penyalahgunaan:** SMTP port 25 diblokir dan bandwidth dibatasi 100 Mbit/s per sandbox. **[usul]** Penambangan kripto dibatasi oleh vCPU, waktu, dan jumlah per pengguna, tetapi tidak bisa dicegah penuh.
- **Hanya HTTP:** konsol hanya menawarkan HTTP. Pengguna dengan `sudo` tetap bisa menjalankan alat terowongannya sendiri, sama seperti job CI sekarang. Mencegahnya berarti memblokir internet.
- **Terminal:** wajib sesi login pemilik dan `Origin` konsol. Sesi diperiksa ulang tiap 30 detik, jadi logout atau penonaktifan akun memutus terminal.
- **Login CLI:** berlaku 10 menit dan sekali pakai. Halaman persetujuan menampilkan kode dan nama perangkat, serta meminta pengguna menolak bila bukan mereka yang memulai. Percobaannya dibatasi per IP.
- **Token CLI:** berlaku 30 hari, disimpan sebagai hash, dan hanya bisa mengakses sandbox milik pengguna itu. **[usul]** Mencabut token, menonaktifkan akun, atau mengganti password memutus sesi yang terbuka paling lambat 30 detik kemudian.
- **SSH:** isinya terenkripsi sampai VM. Controller yang memasang kunci, jadi pemilik server tetap harus dipercaya, sama seperti pada terminal.
- **Batas sesi:** 16 sesi bersamaan per sandbox, dengan batas 100 Mbit/s yang sama. **[usul]** Lalu lintas terminal, SSH, dan penerusan port melewati server controller, jadi ikut memakai bandwidth-nya. Port lewat Cloudflare tidak.
- **Isi terminal** tidak pernah ditulis ke log atau database. Yang dicatat hanya siapa membuat, menghapus, membuka port, dan menyambung lewat SSH.
- **Alamat port** berada di domain Cloudflare, terpisah dari konsol, jadi halaman di sandbox tidak bisa memakai sesi konsol.
- **Data tidak tepercaya:** alamat yang dikirim VM harus cocok dengan `https://<kata>.trycloudflare.com` sebelum ditampilkan sebagai tautan.

## Kegagalan

| Kejadian | Akibat |
|---|---|
| Controller di-restart | VM dan shell terminal tetap hidup, tab terminal menyambung sendiri. Sesi SSH dan `forward` terputus; `forward` menyambung ulang sendiri, `ssh` harus dijalankan lagi |
| Komputer pengguna tidak punya `ssh` | CLI berhenti dengan petunjuk memasangnya |
| CLI terlalu lama untuk server | Ditolak dengan pesan versi yang dibutuhkan |
| Agent di-restart atau di-upgrade paksa | Sandbox di host itu hilang, sama seperti job; pemilik diberi tahu |
| Upgrade agent dari konsol | Menunggu sandbox selesai, paling lama 24 jam. Host yang menunggu upgrade menolak sandbox baru dan perpanjangan; admin bisa menghapusnya |
| Cloudflare tidak bisa dihubungi | Port gagal dibuka dengan pesan jelas; terminal tetap jalan |
| Agent atau image lama | Host itu tidak dipilih; halaman admin menyebut berapa host yang belum mendukung |

## Batasan yang diterima

- Reverse proxy harus meneruskan WebSocket. Caddy, Traefik, dan Dokploy melakukannya sendiri; contoh nginx di `docs/install.md` perlu dua baris tambahan. Ping tiap 30 detik menjaga koneksi diam tetap terbuka.
- CLI belum ditandatangani secara digital, jadi Windows SmartScreen atau macOS Gatekeeper bisa menampilkan peringatan saat pertama dibuka.
- Koneksi terminal dan SSH disimpan di memori controller, jadi seperti cache konsol, ini untuk satu controller.
- Sandbox memakai arsitektur asli host. Image emulasi ARM64 di host x86 tidak dipakai untuk sandbox.

## Pengujian

- Database nyata: jatah, dua permintaan bersamaan, job yang menunggu menahan sandbox, sandbox mengurangi ruang CI, heartbeat tidak menghapus sandbox, kepemilikan (pengguna lain dan admin mendapat 404 di terminal dan SSH), token CLI dicabut dan kedaluwarsa, token CLI ditolak di API lain.
- Bingkai pesan: potongan, ukuran berlebih, alamat palsu dari VM.
- Agent palsu ujung ke ujung: buat, sambung, ketik, putus, sambung ulang, habis waktu.
- CLI dengan `ssh` asli terhadap `sshd` nyata di Linux, tanpa VM: login, perintah jarak jauh, dua port sekaligus, port lokal bentrok, kunci host salah ditolak. Di CI, CLI juga dibangun untuk keenam platform.
- UI di browser pada 360, 760, dan 1366 px, kedua bahasa, dengan data contoh.
- Host KVM nyata: boot, terminal, SSH, penerusan port, `docker run`, buka port HTTP, habis waktu, dan `scripts/check-host-clean.sh` bersih. Bagian ini belum bisa dijamin sebelum dicoba.

## Urutan kerja

1. Data, jatah, dan penempatan, termasuk semua hitungan kapasitas.
2. Agent dan guest mode sandbox, dengan terminal.
3. Halaman pengguna dan admin.
4. Port HTTP lewat Cloudflare.
5. `sky-sandbox-cli`: login, SSH, dan penerusan port.
6. Dokumentasi, uji di host nyata, rilis v0.6.0 (controller, CLI, agent, dan base image naik bersama).
