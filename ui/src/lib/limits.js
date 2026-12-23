// Daftar limit yang dikenal controller (internal/store/limits.go): kunci, nama, satuan, penjelasan, pembagi.
// Memori disimpan dalam MiB tetapi ditampilkan dan diisi dalam GiB.
import { num, tr } from './i18n.js'
export const LIMITS = [
  ['max_parallel', tr('VM bersamaan'), tr('VM'), tr('Job yang melewati batas ini menunggu di antrean sampai salah satu VM selesai.')],
  ['max_jobs_per_day', tr('Job per hari'), tr('job'), tr('Hitungan harian (UTC). Job di atas batas ditolak.')],
  ['max_minutes_per_day', tr('Menit VM per hari'), tr('menit'), tr('Total waktu VM menyala per hari (UTC). Di atas batas, job ditolak.')],
  ['max_job_timeout_minutes', tr('Lama maksimum satu job'), tr('menit'), tr('VM dihentikan paksa bila satu job berjalan lebih lama.')],
  ['max_vcpu', tr('vCPU per VM'), 'vCPU', tr('Spesifikasi maksimum satu worker. Label yang lebih besar ditolak.')],
  ['max_memory_mib', tr('Memori per VM'), 'GiB', tr('Spesifikasi maksimum satu worker.'), 1024],
  ['max_disk_gib', tr('Disk per VM'), 'GiB', tr('Spesifikasi maksimum satu worker.')],
]

// Nilai limit untuk ditampilkan: "tanpa batas" bila dimatikan.
export const showLimit = (l, unit = '', div = 1) => (l && l.enabled ? `${num(l.value / div)}${unit ? ' ' + unit : ''}` : tr('tanpa batas'))

// Isian angka dalam satuan tampilan; kolom kosong (null) dibiarkan kosong supaya `required` bekerja.
export const toUnit = (v, div = 1) => (v == null ? v : v / div)
export const fromUnit = (v, div = 1) => (v == null ? v : v * div)
