// Router hash berbasis path: #/hosts/h-123?add=1. Rincian (host, job, tenant) adalah
// halaman sendiri, jadi bisa dibagikan lewat tautan dan tombol Kembali bekerja.
import { tick } from 'svelte'
import { leave } from './motion.js'

function parse() {
  const raw = location.hash.replace(/^#/, '') || '/'
  const [path, qs = ''] = raw.split('?')
  const seg = path.split('/').filter(Boolean).map(decodeURIComponent)
  return { seg, q: Object.fromEntries(new URLSearchParams(qs)) }
}

export const route = $state(parse())
let turn = 0
window.addEventListener('hashchange', async () => {
  const n = ++turn
  const r = parse()
  let show
  if (r.seg.join('/') !== route.seg.join('/')) {
    show = await leave()
    if (n !== turn) return show() // sudah pindah lagi selagi memudar
    scrollTo(0, 0)
  }
  route.seg = r.seg
  route.q = r.q
  await tick()
  show?.()
})

// Pindah seketika, tanpa memudar: dipakai saat seluruh kerangka halaman ikut berganti.
export function jump(hash) {
  location.hash = hash
  Object.assign(route, parse())
  scrollTo(0, 0)
}

// href membangun tautan: href('/jobs', { status: 'failed' }) -> '#/jobs?status=failed'
export function href(path, q = {}) {
  const qs = new URLSearchParams(Object.entries(q).filter(([, v]) => v !== '' && v != null)).toString()
  return '#' + path + (qs ? '?' + qs : '')
}
export const go = (path, q) => (location.hash = href(path, q))
// replace mengubah query tanpa menambah riwayat (dipakai filter dan pencarian).
export function replaceQuery(patch) {
  const q = { ...route.q, ...patch }
  history.replaceState(null, '', href('/' + route.seg.join('/'), q))
  route.q = Object.fromEntries(Object.entries(q).filter(([, v]) => v !== '' && v != null))
}
