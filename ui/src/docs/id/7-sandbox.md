# Sandbox

Sandbox adalah VM Linux pribadi dengan terminal di browser. Semua akun bisa membuatnya di halaman [Sandbox](/dashboard#/sandboxes), selama admin memberi jatah dan masih ada tempat.

| Ukuran | vCPU | RAM | Disk |
|---|---|---|---|
| Kecil | 1 | 2 GiB | 10 GiB |
| Sedang | 2 | 4 GiB | 20 GiB |
| Besar | 4 | 8 GiB | 40 GiB |

Itu ukuran bawaan. Admin bisa menambah, mengubah, atau menghapusnya, jadi patokannya formulir **Buat sandbox**.

Pilih Ubuntu 26.04 atau Debian 13 saat membuatnya. OS-nya tidak bisa diganti setelah itu. Isinya sama dengan VM untuk job: Docker, Git, dan `sudo` tanpa password. `systemctl` tidak berfungsi.

## Tidur dan bangun

Sandbox tidur sendiri setelah tidak ada terminal atau SSH yang tersambung selama waktu yang Anda pilih saat membuatnya. Program yang berjalan di dalamnya tidak dihitung, jadi biarkan terminalnya terbuka selama masih ada yang harus selesai.

- **Jeda** menidurkannya saat itu juga. Sandbox yang dijeda tidak bangun sendiri, juga yang tidak pernah tidur. Admin bisa menjeda sandbox siapa pun; pemiliknya tetap bisa membangunkannya.
- **Saat tidur, VM-nya dimatikan.** Berkas, paket, serta image dan container Docker tetap ada. Program yang sedang berjalan berhenti, dan isi `/tmp` hilang.
- **Membukanya lagi membangunkannya**, lewat halaman sandbox atau SSH. Biasanya beberapa detik. Bila host-nya penuh, ia menunggu sampai ada tempat.
- Port yang dibagikan mati saat tidur. Bagikan lagi setelah bangun; alamatnya berganti.
- Container Docker menyala lagi sendiri hanya bila dibuat dengan `--restart always`.

**Sandbox yang tidur 7 hari tanpa dibuka dihapus permanen**, dengan pemberitahuan sehari sebelumnya. Admin bisa mengubah angkanya.

## Cadangan

Bila admin mengaktifkannya, isi sandbox dicadangkan setiap kali ia tidur, dan halaman sandbox menampilkan kapan terakhir kali. **Jeda** adalah cara mencadangkannya saat itu juga.

Bila host-nya mati:

- **Tidak ada perubahan sejak cadangan terakhir:** buka saja sandbox-nya. Ia dilanjutkan di host lain, biasanya dalam beberapa menit.
- **Ada perubahan setelahnya:** tunggu host kembali, atau pilih **Pulihkan cadangan**. Perubahan setelah cadangan itu hilang.
- **Belum pernah dicadangkan:** tunggu host kembali.

Tetap simpan pekerjaan penting di luar, misalnya dengan `git push`.

## Terminal

Shell tetap berjalan saat tab ditutup atau koneksi putus. Beberapa tab menampilkan shell yang sama. Tekan F6 untuk keluar dari terminal dengan keyboard.

## Membagikan port HTTP

Jalankan server di sandbox, lalu masukkan nomor port-nya di bagian Port HTTP. Anda mendapat alamat `https://….trycloudflare.com` yang bisa dibuka siapa pun yang mengetahuinya. Menyiapkannya bisa makan waktu sampai semenit. Kalau ditolak karena terlalu banyak alamat baru, tunggu beberapa menit.

- Hanya HTTP dan WebSocket. Untuk protokol lain pakai `sky-sbx forward`.
- Alamatnya acak dan berubah setiap kali port dibagikan lagi.
- Lalu lintasnya melewati layanan gratis Cloudflare, yang tidak menjamin ketersediaan. Jangan pakai untuk produksi.

## Dari komputer sendiri

`sky-sbx` membuka SSH ke sandbox dan meneruskan port langsung ke komputer Anda, tanpa alamat publik. Komputer Anda harus punya OpenSSH; Windows 10 dan 11, macOS, dan kebanyakan Linux sudah memilikinya.

Linux dan macOS:

```bash
curl -fsSL https://runner.skyxserver.com/sky-sbx.sh | sh
```

Windows (PowerShell):

```powershell
irm https://runner.skyxserver.com/sky-sbx.ps1 | iex
```

Di Debian dan Ubuntu, skrip itu mendaftarkan repo apt, jadi berikutnya cukup `sudo apt update && sudo apt upgrade`. Di macOS bisa juga lewat Homebrew: `brew install UnknowUser0/tap/sky-sbx`.

Lalu masuk sekali. Browser terbuka untuk meminta persetujuan Anda:

```bash
sky-sbx login
```

Itu menghubungkan ke `runner.skyxserver.com`. Kalau konsol Anda ada di alamat lain, pakai `sky-sbx login --server https://alamat-konsol-anda`.

## SSH langsung

Setelah masuk, `ssh` biasa sudah mengenal sandbox Anda, begitu juga `scp`, `rsync`, dan VS Code Remote SSH. ID-nya ada di `sky-sbx list` dan di halaman sandbox:

```bash
ssh sbx_ID@sky-sbx
scp berkas.txt sbx_ID@sky-sbx:
```

`login` menambahkan satu baris `Include` di `~/.ssh/config`. Setelan Anda yang lain tidak diubah.

| Perintah | Kegunaan |
|---|---|
| `sky-sbx list` | Menampilkan sandbox Anda |
| `sky-sbx ssh coba-1` | Membuka shell |
| `sky-sbx ssh coba-1 docker ps` | Menjalankan satu perintah |
| `sky-sbx forward coba-1 3000 8080:80` | Port 3000 ke 3000, dan 80 di sandbox ke 8080 di komputer Anda |

Izin perangkat berlaku 30 hari dan bisa dicabut di halaman [Akun](/dashboard#/account).
