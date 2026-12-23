// Pembaruan langsung lewat SSE (/api/v1/events): controller memberi tahu topik data
// yang berubah, halaman memuat ulang datanya. Satu koneksi dipakai bersama semua halaman.
// Polling lambat tetap berjalan sebagai cadangan bila koneksi SSE putus.
const subs = new Set()
let es = null

function connect() {
  if (es || typeof EventSource === 'undefined') return
  es = new EventSource('/api/v1/events')
  es.addEventListener('change', (e) => {
    let topics = []
    try {
      topics = JSON.parse(e.data)
    } catch {}
    for (const s of subs) if (s.topics.some((t) => topics.includes(t))) s.run()
  })
  // Tersambung kembali setelah putus (EventSource mencoba sendiri): segarkan semuanya.
  es.addEventListener('open', () => {
    if (es.hadError) for (const s of subs) s.run()
    es.hadError = false
  })
  es.addEventListener('error', () => {
    es.hadError = true
  })
}

// live(['hosts', 'jobs'], load) -> fungsi pembersih. Dipakai di $effect.
// Tanpa topik: hanya polling (halaman publik, karena SSE wajib login).
export function live(topics, fn, fallbackMs = 60000) {
  const s = { topics, run: debounce(fn, 250) }
  subs.add(s)
  if (topics.length) connect()
  const t = setInterval(fn, fallbackMs)
  return () => {
    subs.delete(s)
    clearInterval(t)
    if (!subs.size && es) (es.close(), (es = null))
  }
}

function debounce(fn, ms) {
  let h
  return () => (clearTimeout(h), (h = setTimeout(fn, ms)))
}
