# Label dan isi VM

Label menentukan ukuran VM dan jenis CPU-nya. Daftar yang berlaku di server ini ada di halaman [Label](/dashboard#/labels), karena admin bisa menambah, mengubah, atau menonaktifkannya.

Label bawaan setelah pemasangan baru:

| Label | vCPU | RAM | Disk |
|---|---|---|---|
| `sky-runner-small` | 2 | 4 GiB | 20 GiB |
| `sky-runner-medium` | 4 | 8 GiB | 40 GiB |
| `sky-runner-large` | 8 | 16 GiB | 80 GiB |

Pakai satu label sky-runner per job. Label arsitektur dari GitHub, yaitu `x64` atau `arm64`, boleh ditambahkan asalkan cocok dengan image labelnya.

## Yang tersedia di VM

- Ubuntu 26.04, atau Debian 13 bila labelnya memakai image Debian, dengan git, git-lfs, Python 3, dan Docker beserta Buildx dan Compose.
- `sudo` tanpa password.
- Akses keluar ke internet lewat IPv4.

Daftar lengkapnya ada di `/etc/sky-runner/software-list.txt` di dalam VM.

## Yang berbeda dari ubuntu-latest

- **Bahasa pemrograman tidak terpasang.** Pakai action seperti `actions/setup-node` atau `actions/setup-go`.
- **Tidak ada systemd.** Perintah `systemctl` tidak berfungsi.
- **IPv6 mati.**
- **Tidak ada cache di mesin antar-job.** Pakai `actions/cache`.

## Label ARM64

Di mesin ARM, image ini berjalan langsung di CPU. Di mesin x86, CPU ARM diemulasi, jadi jauh lebih lambat. Emulasi cocok untuk uji kecocokan dan build ringan, bukan kompilasi besar.
