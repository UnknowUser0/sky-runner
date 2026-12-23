// Hitungan murni untuk muka jam: 60 menit = satu putaran, sekarang di pukul 12, makin lampau makin ke kiri.
// Warna pemilik di atas muka hitam. Nama selalu ditulis di daftar, jadi warna hanya penghubung.
import { tr } from './i18n.js'
export const NEUTRAL = '#a39b84'
const TONES = ['#ffc61a', '#ffffff', '#ff7a45', '#7cc7ff', '#b9e769', '#ff9fc9']
// Lebih banyak pemilik daripada warna: lima terbanyak berwarna, sisanya berbagi satu warna netral.
// groups: [{ name, n }], terbanyak dulu.
export function toneOf(groups) {
  const l = groups.map((g) => g.name)
  if (l.length <= TONES.length) {
    l.sort()
    return (o) => TONES[Math.max(0, l.indexOf(o))]
  }
  const top = l.slice(0, 5)
  return (o) => TONES[top.indexOf(o)] ?? NEUTRAL
}

// Lama sejak t untuk daftar runner.
export function since(t, now) {
  const m = Math.floor((now - new Date(t)) / 60000)
  return m < 1 ? tr('<1 mnt') : m < 60 ? tr('{m} mnt', { m }) : tr('{n} jam {n2} mnt', { n: Math.floor(m / 60), n2: m % 60 })
}

// Busur dari menit a ke b (menit lampau, berlawanan jarum jam). b < a berarti searah jarum jam.
export function arc(r, a, b) {
  b = Math.max(a - 59.98, Math.min(a + 59.98, b))
  const at = (m) => `${(400 - r * Math.sin((m * Math.PI) / 30)).toFixed(1)} ${(400 - r * Math.cos((m * Math.PI) / 30)).toFixed(1)}`
  return `M${at(a)}A${r} ${r} 0 ${Math.abs(b - a) > 30 ? 1 : 0} ${b > a ? 0 : 1} ${at(b)}`
}
