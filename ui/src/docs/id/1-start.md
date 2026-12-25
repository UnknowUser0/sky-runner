# Mulai

sky-runner menjalankan job GitHub Actions, GitLab CI, dan Gitea Actions di mesin milik sendiri. Setiap job mendapat VM baru, dan VM itu dihapus begitu job selesai.

## Siapkan akun

1. Buka [dashboard](/dashboard), lalu masuk dengan GitHub, GitLab, atau Gitea, atau lewat undangan dari admin. Tombol yang tampil mengikuti platform yang diaktifkan admin.
2. Pilih repo yang boleh memakai runner. Di GitHub, pasang dulu GitHub App lewat tombol di beranda. Di GitLab dan Gitea, pilih **Aktifkan** pada repo di halaman [Repo](/dashboard#/repos); webhook dipasang otomatis.

Satu akun bisa dikaitkan ke ketiga platform sekaligus di halaman [Akun](/dashboard#/account), lalu Anda bisa masuk lewat yang mana saja.

Repo GitLab hanya muncul bila Anda Maintainer atau Owner. Repo Gitea hanya muncul bila Anda admin di sana.

## Tulis workflow pertama

Di GitHub dan Gitea, ganti nilai `runs-on` dengan salah satu label sky-runner:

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

Di GitLab, tulis labelnya di `tags`:

```yaml
test:
  tags: [sky-runner-medium]
  script: echo "Halo dari sky-runner"
```

Setelah di-push, job muncul di halaman [Job](/dashboard#/jobs) beberapa detik kemudian.

## Halaman yang bisa dibuka siapa saja

- [Runner aktif](/) menampilkan runner yang sedang hidup. Untuk repo privat hanya nama pemiliknya yang terlihat.
- [Kapasitas](/#/capacity) menampilkan total CPU, RAM, dan disk dari semua mesin.
