// Daftar limit yang dikenal controller (internal/store/limits.go): kunci, nama, satuan, penjelasan, pembagi.
// Memori disimpan dalam MiB tetapi ditampilkan dan diisi dalam GiB.
export const LIMITS = [
  ['max_parallel', 'VM bersamaan', 'VM', 'Job yang melewati batas ini menunggu di antrean sampai salah satu VM selesai.'],
  ['max_jobs_per_day', 'Job per hari', 'job', 'Hitungan harian (UTC). Job di atas batas ditolak.'],
  ['max_minutes_per_day', 'Menit VM per hari', 'menit', 'Total waktu VM menyala per hari (UTC). Di atas batas, job ditolak.'],
  ['max_job_timeout_minutes', 'Lama maksimum satu job', 'menit', 'VM dihentikan paksa bila satu job berjalan lebih lama.'],
  ['max_vcpu', 'vCPU per VM', 'vCPU', 'Spesifikasi maksimum satu worker. Label yang lebih besar ditolak.'],
  ['max_memory_mib', 'Memori per VM', 'GiB', 'Spesifikasi maksimum satu worker.', 1024],
  ['max_disk_gib', 'Disk per VM', 'GiB', 'Spesifikasi maksimum satu worker.'],
]

// Nilai limit untuk ditampilkan: "tanpa batas" bila dimatikan.
export const showLimit = (l, unit = '', div = 1) => (l && l.enabled ? `${(l.value / div).toLocaleString('id-ID', { useGrouping: false })}${unit ? ' ' + unit : ''}` : 'tanpa batas')

// Isian angka dalam satuan tampilan; kolom kosong (null) dibiarkan kosong supaya `required` bekerja.
export const toUnit = (v, div = 1) => (v == null ? v : v / div)
export const fromUnit = (v, div = 1) => (v == null ? v : v * div)
