import { duration } from './format.js'
import { tr } from './i18n.js'

export const SIZES = [['small', tr('Kecil')], ['medium', tr('Sedang')], ['large', tr('Besar')]]
// Keadaan sandbox untuk komponen Status: [kind, teks].
export const boxState = (b) => ({ running: ['run', tr('Menyala')], stopping: ['off', tr('Sedang dihapus')] })[b.status] ?? ['prep', tr('Menyiapkan VM')]
export const left = (b, now) => (new Date(b.expires_at) > now ? tr('Sisa {time}', { time: duration(now, b.expires_at) }) : tr('Waktu habis'))
// Pilihan lama yang masih boleh dipakai; batas admin selalu ikut supaya selalu ada pilihan.
export const hoursFor = (max) => [...new Set([1, 4, 12, 24].filter((h) => h < max).concat(max))].filter((h) => h > 0)
// Jam yang masih bisa ditambahkan, dibulatkan ke atas; server memotongnya tepat di batas.
export const hoursLeft = (b, max) => Math.max(0, Math.ceil((+new Date(b.created_at) + max * 3600e3 - new Date(b.expires_at)) / 3600e3 - 0.01))
