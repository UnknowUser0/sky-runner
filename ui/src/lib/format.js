export function ago(t) {
  if (!t) return '-'
  const s = Math.max(0, (Date.now() - new Date(t).getTime()) / 1000)
  if (s < 60) return `${Math.floor(s)} dtk lalu`
  if (s < 3600) return `${Math.floor(s / 60)} mnt lalu`
  if (s < 172800) return `${Math.floor(s / 3600)} jam lalu`
  return `${Math.floor(s / 86400)} hari lalu`
}

export function duration(a, b) {
  if (!a) return '-'
  const s = Math.max(0, ((b ? new Date(b) : new Date()) - new Date(a)) / 1000)
  if (s < 60) return `${Math.floor(s)} dtk`
  if (s < 3600) return `${Math.floor(s / 60)} mnt`
  return `${Math.floor(s / 3600)} jam ${Math.floor((s % 3600) / 60)} mnt`
}

export const clock = (t) => (t ? new Date(t).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'medium' }) : '-')
export const gib = (mib) => Math.round(mib / 1024)

// Label status untuk manusia. Nilai asli tetap dipakai untuk logika dan filter.
export const statusLabel = {
  running: 'berjalan', queued: 'antre', completed: 'selesai', failed: 'gagal', rejected: 'ditolak',
  active: 'aktif', draining: 'mengosongkan', unhealthy: 'tidak sehat', revoked: 'dicabut',
  booting: 'booting', provisioning: 'menyiapkan', ready: 'siap', stopping: 'berhenti',
  success: 'berhasil', failure: 'gagal', cancelled: 'dibatalkan', destroyed: 'dihapus', orphaned: 'yatim',
}

// tone memetakan status ke warna titik/lencana.
export function tone(status) {
  if (['active', 'running', 'ready', 'completed', 'success', 'online'].includes(status)) return 'ok'
  if (['queued', 'booting', 'provisioning', 'stopping', 'draining', 'pending', 'waiting'].includes(status)) return 'wait'
  if (['failed', 'rejected', 'unhealthy', 'revoked', 'orphaned', 'failure', 'cancelled', 'expired'].includes(status)) return 'bad'
  return 'idle'
}

export async function copy(text) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const t = document.createElement('textarea')
    t.value = text
    document.body.appendChild(t)
    t.select()
    document.execCommand('copy')
    t.remove()
  }
}
