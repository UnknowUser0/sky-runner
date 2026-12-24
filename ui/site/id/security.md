# Model keamanan

sky-runner menjalankan kode orang lain di mesin Anda. Halaman ini menjelaskan anggapannya, perlindungannya, dan risiko yang masih ada.

## Anggapannya

Siapa pun yang bisa menjalankan workflow dianggap penyerang yang menguasai penuh isi VM-nya: akses root, Docker, dan jaringan VM. Itu bisa anggota tim yang berniat buruk, akun yang dicuri, dependensi yang disusupi, atau pull request dari fork.

sky-runner tidak melindungi dari admin host yang jahat atau GitHub yang disusupi.

## Isolasi

- **Satu job, satu VM baru.** VM tidak dipakai ulang. Base image-nya hanya bisa dibaca, dan perubahan tiap VM masuk ke disk yang dihapus bersamanya.
- **Dua lapis di sekeliling tiap VM.** Firecracker berjalan dengan sedikit perangkat virtual, di dalam jail dengan ID pengguna, sistem berkas, dan jaringan sendiri.
- **Batas CPU, memori, dan proses** berlaku untuk tiap VM, begitu juga lama berjalannya.
- **Docker berjalan di dalam VM.** Tidak ada layanan yang mendapat akses ke Docker di host.

## Jaringan

VM bisa menjangkau internet publik lewat IPv4. VM tidak bisa menjangkau:

- host
- VM lain
- jaringan privat, kecuali diizinkan operator
- alamat metadata cloud, `169.254.169.254`

## Rahasia

- Private key dan webhook secret GitHub App tetap di control plane, terenkripsi di database. Host tidak pernah menerimanya.
- VM hanya menerima konfigurasi runner yang berlaku untuk satu job. Konfigurasi itu dikirim sekali lewat jalur khusus dan tidak pernah disimpan di database.
- Token sesi, token host, dan token pendaftaran hanya disimpan sebagai hash.

## Pull request dari fork

Ditolak secara bawaan. Pemeriksaan kedua di dalam VM menghentikan job dari fork bila tetap sampai ke runner. Untuk repo publik, aktifkan juga **Require approval for all external contributors** di pengaturan Actions GitHub.

## Risiko yang masih ada

- **Bug yang belum diketahui di KVM, Firecracker, atau kernel host** bisa menembus isolasi. Pasang pembaruan secepatnya.
- **Job bisa mengirim data keluar.** Job butuh internet untuk mengunduh paket, jadi internet itu juga bisa disalahgunakan dari alamat IP Anda.
- **Bandwidth jaringan job dan kecepatan disk semua VM belum dibatasi.** Satu VM yang sibuk bisa memperlambat yang lain.
- **Data yang dihapus bisa tertinggal di disk fisik** sampai tertimpa. Hanya root di host yang bisa membacanya. Enkripsi disk host Anda.
- **Pengunjung pertama menjadi super admin.** Buat akunnya segera setelah memasang server.
- **Control plane adalah bagian paling sensitif.** Siapa pun yang menguasainya juga punya akses root ke semua host, karena agent mengambil upgrade dari sana.
- **GitHub App butuh izin luas di akun pribadi:** *Administration: write*. Di organisasi, izin yang dibutuhkan lebih sempit.
- **Side channel CPU** hanya tertutup sebagian. Bila para tenant tidak saling percaya, matikan SMT di host.

## Memeriksa rilis

Rilis dibangun oleh GitHub Actions dan disertai catatan asal-usul yang ditandatangani:

```bash
gh attestation verify sky-agent --repo UnknowUser0/sky-runner
```

## Melaporkan celah keamanan

Jangan buka issue publik. Pakai [formulir laporan privat GitHub](https://github.com/UnknowUser0/sky-runner/security/advisories/new), dan sertakan versi, langkah, serta dampaknya. Kami berusaha membalas dalam 3 hari kerja, tetapi ini proyek sukarela, jadi bisa lebih lama. Hanya rilis terbaru yang mendapat perbaikan keamanan.
