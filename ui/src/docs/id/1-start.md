# Mulai

sky-runner menjalankan job GitHub Actions di mesin milik sendiri. Setiap job mendapat VM baru, dan VM itu dihapus begitu job selesai.

## Siapkan akun

1. Buka [dashboard](/dashboard), lalu masuk dengan GitHub atau lewat undangan dari admin.
2. Pasang GitHub App di akun atau organisasi Anda. Tombolnya ada di beranda dashboard.
3. Pilih repo yang boleh memakai runner. Pilihan ini bisa diubah kapan saja di halaman [Repo](/dashboard#/repos).

## Tulis workflow pertama

Ganti nilai `runs-on` dengan salah satu label sky-runner:

```yaml
name: test
on: push

jobs:
  test:
    runs-on: sky-runner-medium
    steps:
      - uses: actions/checkout@v4
      - run: echo "Halo dari sky-runner"
```

Setelah di-push, job muncul di halaman [Job](/dashboard#/jobs) beberapa detik kemudian.

## Halaman yang bisa dibuka siapa saja

- [Runner aktif](/) menampilkan runner yang sedang hidup. Untuk repo privat hanya nama pemiliknya yang terlihat.
- [Kapasitas](/#/capacity) menampilkan total CPU, RAM, dan disk dari semua mesin.
