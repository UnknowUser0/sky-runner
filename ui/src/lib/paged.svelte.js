// Data dari server yang alamatnya mengikuti filter dan halaman di URL, dimuat ulang saat topiknya berubah.
// Dipanggil saat komponen dibuat. path() dibaca ulang tiap route berganti; d lama tetap tampil sampai yang baru tiba.
import { get } from './api.js'
import { live } from './live.js'
import { route } from './router.svelte.js'

export const pageNo = (key = 'page') => Math.max(1, parseInt(route.q[key]) || 1)
export const qs = (o) => '?' + new URLSearchParams(Object.entries(o).filter(([, v]) => v !== '' && v != null))
// Alamat papan runner. by: 'owner' atau 'repo', sama dengan query blok yang dipilih di peta.
export const boardQs = (by) => qs({ by, [by]: route.q[by], q: route.q.q, page: pageNo() })

export function paged(path, topics, ms = 30000) {
  let d = $state.raw(null)
  let err = $state('')
  let missing = $state(false)
  let load = () => {}
  $effect(() => {
    const at = path()
    let alive = true // abaikan jawaban lama bila alamatnya sudah berganti
    load = () => get(at).then(
      (r) => alive && ((d = r), (err = ''), (missing = false)),
      (e) => alive && ((err = e.message), (missing = e.status === 404), missing && (d = null)),
    )
    load()
    const stop = live(topics, load, ms)
    return () => ((alive = false), stop())
  })
  return { get d() { return d }, get err() { return err }, get missing() { return missing }, reload: () => load() }
}
