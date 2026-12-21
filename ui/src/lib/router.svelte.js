// Router hash berbasis path: #/hosts/h-123?add=1. Detail (host, job, tenant) dibuka
// sebagai panel di atas daftar, jadi daftar tetap terlihat dan bisa dibagikan lewat tautan.
function parse() {
  const raw = location.hash.replace(/^#/, '') || '/'
  const [path, qs = ''] = raw.split('?')
  const seg = path.split('/').filter(Boolean).map(decodeURIComponent)
  return { seg, q: Object.fromEntries(new URLSearchParams(qs)) }
}

export const route = $state(parse())
window.addEventListener('hashchange', () => {
  const r = parse()
  route.seg = r.seg
  route.q = r.q
})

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
