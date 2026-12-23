// Log GitHub Actions menjadi baris siap tampil: { t: teks, k: '' | 'group' | 'error' | 'warning' | 'cmd' }.
// Cap waktu dan kode warna dibuang; teksnya selalu dirender sebagai teks, tidak pernah sebagai HTML.
const KINDS = { group: 'group', error: 'error', warning: 'warning', command: 'cmd' }
export function parseLog(text) {
  const out = []
  for (const raw of text.replace(/^\uFEFF/, '').replace(/\r/g, '').replace(/\n$/, '').split('\n')) {
    // eslint-disable-next-line no-control-regex
    const line = raw.replace(/^\uFEFF?\d{4}-\d\d-\d\dT[\d:.]+Z ?/, '').replace(/\x1b\[[\d;?]*[A-Za-z]/g, '')
    const m = line.match(/^##\[(\w+)\](.*)$/)
    if (m?.[1] === 'endgroup') continue
    out.push(m ? { t: m[2], k: KINDS[m[1]] ?? '' } : { t: line, k: '' })
  }
  return out
}
