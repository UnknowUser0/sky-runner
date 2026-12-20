# ADR-0001: Firecracker sebagai hypervisor, bukan Cloud Hypervisor

- Status: diusulkan (menunggu konfirmasi tahap 1)
- Tanggal: 2026-12-20

## Konteks

Batas isolasi antar-job dan antar-tenant harus microVM. Dua kandidat VMM berbasis KVM yang ditulis di Rust dan dirancang untuk workload modern: Firecracker dan Cloud Hypervisor.

Kebutuhan kita: boot cepat, permukaan serangan kecil, bisa dijalankan sebagai non-root dalam sandbox, block device + satu NIC + kanal host-guest, Linux guest x86_64. Kita **tidak** butuh GPU, PCI passthrough, hotplug, Windows guest, atau shared filesystem.

## Opsi

| Aspek | Firecracker | Cloud Hypervisor |
|---|---|---|
| Device model | Sangat minimal: virtio-block, virtio-net, virtio-vsock, serial, balloon | Lebih lengkap: virtio-fs, VFIO/PCI passthrough, hotplug CPU/memori/device, vhost-user |
| Sandbox bawaan | **Jailer** resmi: chroot, ns, cgroup, drop privilege, plus seccomp per thread | seccomp bawaan dan dukungan Landlock; tidak ada padanan jailer, sandbox luar harus dibuat sendiri **(perlu dicek ulang untuk versi terbaru)** |
| Rekam jejak multi-tenant | AWS Lambda dan Fargate; banyak runner CI (actuated, dsb.) | Dipakai di Kata Containers, Azure, beberapa platform CI |
| Guest Windows | Tidak | Ya |
| Kebijakan kernel | Tabel host/guest kernel yang divalidasi (5.10, 6.1, 6.18) | Lebih longgar |
| Disk | Hanya file raw | raw, qcow2, vhd |

## Keputusan

**Firecracker + jailer.** Alasan utama: jailer resmi memberi lapisan pertahanan kedua tanpa kita merancang sandbox sendiri, dan device model yang lebih kecil berarti lebih sedikit kode yang bisa diserang dari guest. Semua fitur ekstra Cloud Hypervisor justru masuk ke non-goals v1.

## Konsekuensi

- (+) Permukaan serangan kecil, sandbox standar yang didokumentasikan.
- (−) Tidak ada qcow2/reflink bawaan, jadi CoW dibuat dengan overlay di dalam guest (architecture §10.2).
- (−) Tidak ada virtio-fs: tidak bisa berbagi direktori host ke guest. Ini sesuai keinginan (tidak ada cache bersama).
- (−) Kebijakan host kernel ketat: Ubuntu 24.04 (6.8) di luar daftar validasi. Debian 12 (6.1) divalidasi. Lihat architecture §15.
- (−) Guest kernel harus dibangun sendiri dengan opsi Docker; config guest contoh dari Firecracker terlalu minimal untuk dockerd.
- Kalau nanti butuh Windows guest atau GPU, Cloud Hypervisor menjadi kandidat untuk backend kedua. Interface `internal/vm` cukup satu implementasi sekarang; jangan dibuat abstraksi sebelum backend kedua benar-benar ada.

## Sumber

- https://github.com/firecracker-microvm/firecracker/blob/main/docs/jailer.md
- https://github.com/firecracker-microvm/firecracker/blob/main/docs/kernel-policy.md
- https://github.com/firecracker-microvm/firecracker/blob/main/docs/vsock.md
