import { ago, duration } from './format.js'
import { tr } from './i18n.js'

// Nama ukuran bawaan diterjemahkan; nama buatan admin tampil apa adanya.
const PRESET = { small: tr('Kecil'), medium: tr('Sedang'), large: tr('Besar') }
export const sizeLabel = (name) => PRESET[name] ?? name
export const sizeName = (label) => Object.keys(PRESET).find((k) => PRESET[k].toLowerCase() === label.trim().toLowerCase()) ?? label.trim()
export const FOREVER = -1 // tidak pernah tidur, khusus admin (store.SandboxForever); idle_hours-nya null
// Host-nya mati dan cadangannya tidak ada, atau lebih lama dari isi terakhir: tidak bisa dibuka begitu saja.
export const lost = (b) => !!b.host_gone && (!b.backup_at || !!b.backup_old)
export const backedUp = (b) => (b.backup_at ? tr('Dicadangkan {time}', { time: ago(b.backup_at) }) : '')
// Keadaan sandbox untuk komponen Status: [kind, teks].
export const boxState = (b) => {
  if (lost(b)) return ['bad', tr('Host mati')]
  if (b.waking) return ['prep', tr('Menunggu dibangunkan')]
  if (b.paused && b.status === 'sleeping') return ['off', tr('Dijeda')]
  return { running: ['run', tr('Berjalan')], suspending: ['prep', tr('Mulai tidur')], sleeping: ['off', tr('Tidur')], stopping: ['off', tr('Sedang dihapus')] }[b.status] ?? ['prep', tr('Menyiapkan VM')]
}
// Yang terjadi bila sandbox dibiarkan; '' selama keadaannya sedang berubah.
export function left(b, now) {
  const until = (t) => (new Date(t) - now >= 48 * 3600e3 ? tr('{n} hari', { n: Math.floor((new Date(t) - now) / 864e5) }) : duration(now, t))
  if (b.status === 'running') return !b.idle_hours ? tr('Tidak pernah tidur') : new Date(b.sleep_at) > now ? tr('Tidur dalam {time}', { time: until(b.sleep_at) }) : tr('Segera tidur')
  if (b.status !== 'sleeping' || b.waking || !b.delete_at) return ''
  return new Date(b.delete_at) > now ? tr('Dihapus dalam {time}', { time: until(b.delete_at) }) : tr('Segera dihapus')
}
