# ADR-0002: PostgreSQL `SKIP LOCKED` sebagai antrean, tanpa Redis/Kafka

- Status: diusulkan
- Tanggal: 2026-12-20

## Konteks

Kita butuh state yang tahan lama (tenant, job, VM, host) dan antrean permintaan VM yang di-claim oleh banyak agent tanpa double-claim. Volume target v1: puluhan sampai ratusan job per menit, beberapa host.

## Opsi

1. **Postgres saja**: tabel `vm_requests` + `SELECT ... FOR UPDATE SKIP LOCKED` + lease.
2. Postgres untuk state + Redis (list/stream) untuk antrean.
3. Postgres + NATS/Kafka.

## Keputusan

**Opsi 1.** State dan antrean di satu database berarti satu transaksi bisa sekaligus mencatat delivery webhook, membuat job, dan memasukkan request ke antrean. Tidak ada kondisi "job tercatat tapi pesan antrean hilang" yang harus diperbaiki. Satu komponen lebih sedikit untuk di-backup, dimonitor, dan di-upgrade.

Agent memakai long-poll HTTP (tahan sampai 25 detik). Selama menunggu, controller mencoba claim tiap 1 detik. `// ponytail: polling 1 detik per agent yang menunggu -> bila host banyak, bangunkan long-poll dengan LISTEN/NOTIFY.`

## Konsekuensi

- (+) Exactly-once claim lewat row lock, konsisten dengan state.
- (+) Satu dependency infrastruktur.
- (−) Throughput dibatasi Postgres. `// ponytail: SKIP LOCKED nyaman sampai ratusan claim/detik di satu Postgres -> bila jadi bottleneck, partisi antrean per label atau pindahkan antrean ke NATS JetStream; state tetap di Postgres.`
- (−) Tabel antrean menumpuk dead tuple; reconciler menghapus delivery webhook > 7 hari dan menandai request yang tidak ter-claim `expired`; baris `vm_requests` dan `vms` lama dipertahankan sebagai riwayat dan autovacuum dibiarkan aktif. (Pembersihan baris lama: belum ada; lihat docs/limitations.md.)
