# ADR-0004: Lisensi Apache-2.0

- Status: diusulkan
- Tanggal: 2026-12-20

## Konteks

Project open-source yang kemungkinan dipakai perusahaan untuk infrastruktur CI internal.

## Opsi

- MIT: paling sederhana, tanpa klausul paten.
- **Apache-2.0**: permisif, ada lisensi paten eksplisit dan terminasi paten bila pengguna menggugat paten.
- AGPL-3.0: memaksa modifikasi yang dijalankan sebagai layanan dibuka; menghambat adopsi perusahaan.

## Keputusan

**Apache-2.0.** Permisif seperti MIT, tetapi klausul paten melindungi kontributor dan pengguna, dan lebih mudah diterima tim legal perusahaan. Sama dengan lisensi Firecracker (Apache-2.0), sehingga tidak ada friksi saat mengutip dokumentasi atau contoh kode. `actions/runner` (MIT) hanya diunduh ke image guest dan tetap memakai lisensinya sendiri; `software-list` mencatat lisensi tiap komponen guest.

## Konsekuensi

- Setiap file sumber tidak wajib header lisensi; cukup `LICENSE` dan `NOTICE` di root.
- Kontribusi diterima di bawah Apache-2.0 (dinyatakan di `CONTRIBUTING.md`), tanpa CLA.
