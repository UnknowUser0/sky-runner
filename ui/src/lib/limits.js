// Daftar limit yang dikenal controller (internal/store/limits.go).
export const LIMITS = [
  ['max_parallel', 'VM bersamaan', 'VM', 'Job yang melewati batas ini menunggu di antrean sampai salah satu VM selesai.'],
  ['max_jobs_per_day', 'Job per hari', 'job', 'Hitungan harian (UTC). Job di atas batas ditolak.'],
  ['max_minutes_per_day', 'Menit VM per hari', 'menit', 'Total waktu VM menyala per hari (UTC). Di atas batas, job ditolak.'],
  ['max_job_timeout_minutes', 'Lama maksimum satu job', 'menit', 'VM dihentikan paksa bila satu job berjalan lebih lama.'],
  ['max_vcpu', 'vCPU per VM', 'vCPU', 'Spesifikasi maksimum satu worker. Label yang lebih besar ditolak.'],
  ['max_memory_mib', 'Memori per VM', 'MiB', 'Spesifikasi maksimum satu worker.'],
  ['max_disk_gib', 'Disk per VM', 'GiB', 'Spesifikasi maksimum satu worker.'],
]

// Nilai limit untuk ditampilkan: "tanpa batas" bila dimatikan.
export const showLimit = (l, unit = '') => (l && l.enabled ? `${l.value}${unit ? ' ' + unit : ''}` : 'tanpa batas')
