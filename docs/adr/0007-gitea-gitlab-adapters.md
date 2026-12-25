# ADR-0007: Gitea dan GitLab lewat adapter di controller

- Status: diterima
- Tanggal: 2026-12-25

## Konteks

sky-runner hanya mengenal GitHub Actions: tenant adalah instalasi GitHub App, job adalah `workflow_job`, dan guest menjalankan `actions/runner`. Bagian yang mahal (antrean, penempatan VM, isolasi, pembersihan) tidak bergantung pada GitHub. Yang bergantung hanya tiga hal: webhook masuk, pendaftaran runner, dan program runner di dalam VM.

## Keputusan

1. **Satu adapter per platform di controller** (`internal/forge`). Tugasnya menerima webhook, mendaftarkan runner sekali pakai, menghapus runner, dan mengecek fork. Agent tidak berubah: ia meneruskan config runner apa adanya ke VM.
2. **Satu koneksi = satu tenant.** Koneksi adalah alamat server ditambah satu pemilik (organisasi, pengguna, atau grup), dibuat admin di konsol dengan sebuah access token. Token dan webhook secret disimpan terenkripsi, terikat ke alamat server dan pemiliknya. Setiap koneksi punya alamat webhook sendiri (`/webhook/{id}`). Repo di luar pemilik itu diabaikan.
3. **ID internal.** Nomor job di setiap server bisa sama, jadi tenant dan job selain GitHub mendapat nomor dari sequence mulai 2^52 (masih aman di JavaScript). Nomor asli disimpan di `jobs.external_id`. Gitea lama memakai nomor yang sama saat job dijalankan ulang; job yang sudah selesai lalu antre lagi menjadi baris baru.
4. **Runner didaftarkan controller, bukan VM.** Yang masuk ke VM hanya kredensial satu runner itu. Registration token Gitea dan access token GitLab tidak pernah masuk ke VM.
   - Gitea: runner ephemeral di tingkat repo. Server yang tidak mendukung runner ephemeral ditolak.
   - GitLab: project runner yang terkunci ke satu project, dan guest berhenti setelah satu job.
5. **Guest** memilih program runner dari isi config: `actions/runner` untuk GitHub, `gitea-runner` (mode host) untuk Gitea, `gitlab-runner run-single` (executor Docker) untuk GitLab.
6. **Fork.** Gitea dicek saat webhook masuk; bila API tidak menjawab, reconciler mengulang. Pipeline fork GitLab berjalan di project fork, jadi job di project sendiri dianggap sudah diizinkan. Hook `job-started` tidak dipakai di Gitea karena environment-nya bisa diatur workflow. Gantinya, VM yang ternyata mengambil job yang sudah ditolak langsung dihentikan controller.

## Alternatif yang ditolak

- **Polling API setiap platform.** Lebih lambat dan memakai banyak permintaan. Webhook sudah menjadi pola di sini.
- **Memberi registration token ke VM.** Token itu bisa dipakai berulang kali; job yang jahat bisa mendaftarkan runner sendiri.
- **Mode fleeting atau autoscaler GitLab.** Menggantikan scheduler kita dengan milik GitLab, sehingga limit tenant tidak berlaku.
- **Kolom kunci komposit (platform, nomor job).** Menyentuh semua foreign key dan API konsol tanpa manfaat tambahan.

## Konsekuensi

- (+) Limit, antrean, dan pembersihan sama untuk semua platform. Perilaku GitHub tidak berubah.
- (−) Tenant Gitea dan GitLab hanya terlihat oleh admin; pengguna konsol tetap masuk lewat GitHub.
- (−) Log job dibuka di platformnya, belum di konsol.
- (−) Webhook dipasang manual di Gitea dan GitLab. GitLab Free tidak punya webhook grup, jadi dipasang per project.
- (−) Base image bertambah besar, terutama karena gitlab-runner (sekitar 140 MB sebelum kompresi).
