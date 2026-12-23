import { duration } from './format.js'
import { tr } from './i18n.js'

// Nama ukuran bawaan diterjemahkan; nama buatan admin tampil apa adanya.
const PRESET = { small: tr('Kecil'), medium: tr('Sedang'), large: tr('Besar') }
export const sizeLabel = (name) => PRESET[name] ?? name
export const sizeName = (label) => Object.keys(PRESET).find((k) => PRESET[k].toLowerCase() === label.trim().toLowerCase()) ?? label.trim()
export const FOREVER = -1 // pilihan lama khusus admin (store.SandboxForever); expires_at-nya null
// Keadaan sandbox untuk komponen Status: [kind, teks].
export const boxState = (b) => ({ running: ['run', tr('Menyala')], stopping: ['off', tr('Sedang dihapus')] })[b.status] ?? ['prep', tr('Menyiapkan VM')]
export const left = (b, now) => (!b.expires_at ? tr('Tanpa batas waktu') : new Date(b.expires_at) > now ? tr('Sisa {time}', { time: duration(now, b.expires_at) }) : tr('Waktu habis'))
// Pilihan lama dari admin yang masih muat; bila tidak ada, sisa waktunya sendiri.
export const hoursFor = (list, max) => {
  const fit = list.filter((h) => h <= max)
  return fit.length || max < 1 ? fit : [max]
}
// Isian admin "1, 4 12" menjadi [1, 4, 12]; null bila ada yang bukan bilangan bulat 1 sampai max.
export const parseHours = (s, max) => {
  const l = [...new Set(s.split(/[\s,]+/).filter(Boolean).map(Number))].sort((a, b) => a - b)
  return l.length && l.length <= 8 && l.every((h) => Number.isInteger(h) && h >= 1 && h <= max) ? l : null
}
// Jam yang masih bisa ditambahkan, dibulatkan ke atas; server memotongnya tepat di batas.
export const hoursLeft = (b, max) => !b.expires_at ? 0 : Math.max(0, Math.ceil((+new Date(b.created_at) + max * 3600e3 - new Date(b.expires_at)) / 3600e3 - 0.01))
