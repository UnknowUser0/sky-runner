import { tr } from './i18n.js'

// Butir menu yang sedang aktif: kunci terpanjang yang menjadi awal alamat. '' hanya cocok dengan beranda.
export function activeKey(keys, seg) {
  const path = (seg[0] === 'logs' ? ['jobs'] : seg[0] === 'settings' && !seg[1] ? ['settings', 'github'] : seg).join('/')
  return keys.filter((k) => path === k || (k && path.startsWith(k + '/'))).sort((a, b) => b.length - a.length)[0] ?? null
}

// Halaman mana yang dibuka: 'dash' di /dashboard, 'public' di /, /#/capacity, dan /#/docs. Alamat lama
// seperti /#/invite/… dan /#/jobs/1 (email dan bookmark sebelum /dashboard ada) harus dipindahkan: 'move'.
export const place = (pathname, seg) => (/^\/dashboard(\/|$)/.test(pathname) ? 'dash' : ['', 'capacity', 'docs'].includes(seg[0] ?? '') ? 'public' : 'move')

// Isi pemilih workspace. now: 'admin', 'user', atau null untuk pengguna yang hanya punya satu workspace.
export const spaces = (now, set) => [
  ...(now ? [{ head: 'Workspace' }, ...[['admin', tr('Admin'), 'gear'], ['user', tr('Pengguna'), 'users']].map(([k, label, icon]) => ({ label, icon, on: now === k, run: () => now !== k && set(k) }))] : []),
  { head: tr('Halaman publik') },
  { label: tr('Runner aktif'), icon: 'globe', href: '/' },
  { label: tr('Kapasitas'), icon: 'limit', href: '/#/capacity' },
  { label: tr('Dokumentasi'), icon: 'book', href: '/#/docs' },
]
