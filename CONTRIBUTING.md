# Berkontribusi ke sky-runner

Terima kasih sudah mau membantu. Dokumen ini singkat; detail desain ada di [docs/architecture.md](docs/architecture.md) dan [docs/security-model.md](docs/security-model.md).

## Sebelum mulai

- Laporan keamanan: lewat [SECURITY.md](SECURITY.md), bukan issue publik.
- Perubahan besar (fitur baru, mengubah model keamanan, hypervisor lain, platform baru): buka issue dulu untuk diskusi. Keputusan arsitektur dicatat sebagai ADR di `docs/adr/`.
- Non-goal saat ini: macOS, Windows, CI selain GitHub Actions, Gitea Actions, dan GitLab CI, menjalankan agent di container. PR untuk ini kemungkinan ditolak sampai ada ADR yang disetujui.

## Lingkungan pengembangan

Butuh Go (versi di `go.mod`), Postgres 16+ untuk integration test, `shellcheck`, dan opsional `hadolint` serta Docker.

Dashboard ada di `ui/` (Svelte 5 + Vite, dibangun dengan [Bun](https://bun.sh)). Hasil build masuk `internal/web/dist` dan di-embed ke binary; folder itu tidak di-commit. Tanpa build UI, `go build` tetap jalan dan controller hanya melayani API plus pesan "UI belum dibangun".

```bash
cd ui && bun install && bun run build   # produksi (image Docker melakukan ini sendiri)
cd ui && bun run dev                     # dev server dengan data contoh, langsung masuk tanpa login
cd ui && bun run dev:api                 # dev server; /api diteruskan ke controller di 127.0.0.1:8080
cd ui && bun site/build.js               # halaman situs (site/) dari ui/src/docs dan ui/site; commit hasilnya
```

```bash
go vet ./...
go test -race ./...                          # unit test + cek statis compose
# integration test (database kosong; skema dihapus tiap test):
SKY_TEST_DATABASE_URL='postgres://user:pass@127.0.0.1:5432/skytest?sslmode=disable' go test -race -p 1 ./...
# tambahkan SKY_TEST_REDIS_URL='redis://127.0.0.1:6379/0' untuk menguji cache dengan Redis nyata
shellcheck scripts/*.sh && shellcheck -s sh image/*.sh
hadolint --ignore DL3008 --ignore DL3003 Dockerfile image/Dockerfile
docker compose --profile monitoring config -q
```

Bagian yang butuh KVM (agent nyata, guest image) diuji manual dengan [test/e2e](test/e2e/README.md). Tulis di PR apakah kamu sudah menjalankannya.

## Aturan kode

- **Minimal dulu.** Pakai yang sudah ada di repo, lalu standard library, baru dependency baru (perlu alasan di PR). Hindari abstraksi untuk kebutuhan yang belum ada.
- Penyederhanaan yang punya batas ditandai komentar `// shortcut: <batas>, <kapan perlu ditingkatkan>`. Komentar lama memakai kata `ponytail:` untuk hal yang sama.
- Komentar menjelaskan **kenapa**, bukan apa.
- Logika non-trivial wajib punya test. Bug fix datang dengan test yang gagal sebelum perbaikan.
- Migrasi database hanya maju (`internal/db/migrations/NNNN_nama.sql`); jangan ubah migrasi yang sudah dirilis.
- Teks di konsol web ditulis dengan `tr()` supaya bisa diterjemahkan. Menambah bahasa cukup satu berkas: [docs/translating.md](docs/translating.md).
- Bahasa: dokumentasi pengguna dan komentar boleh Bahasa Indonesia; identifier, log key, dan pesan commit teknis dalam bahasa Inggris boleh.

## Aturan keamanan yang tidak bisa ditawar

PR yang melanggar ini ditolak:

- tidak ada service yang me-mount `/var/run/docker.sock` atau berjalan `privileged` (dicek `test/static`);
- secret tidak masuk ke VM atau log; kredensial GitHub App hanya disimpan terenkripsi di database, kredensial infrastruktur hanya di `.env`;
- JIT config hanya lewat vsock ke VM yang bersangkutan, sekali pakai;
- default jaringan VM tetap deny ke host, VM lain, jaringan privat, dan metadata cloud;
- versi image, binary, dan unduhan dipin dan diverifikasi checksum bila memungkinkan.

## Pull request

- Satu topik per PR, deskripsi berisi **Sebelum / Sesudah** dan cara menguji.
- Semua pemeriksaan di atas lulus. CI hanya jalan bila kode berubah, dan untuk PR dari luar baru jalan setelah disetujui pemelihara karena memakai mesin milik proyek.
- `main` hanya bisa diubah lewat PR dengan `ci-ok` hijau.
- Bila isi agent atau base image berubah, naikkan `cmd/sky-agent/VERSION` atau `image/VERSION`; CI menolak bila lupa.
- Commit kecil dan jelas; squash saat merge.
- Dengan mengirim PR, kamu setuju kontribusimu dilisensikan di bawah Apache-2.0 (lihat [LICENSE](LICENSE)).
