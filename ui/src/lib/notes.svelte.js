// Notifikasi, dipakai bersama oleh lonceng dan halaman Notifikasi. items: halaman pertama saja.
import { get, post } from './api.js'
import { trs } from './i18n.js'
export const notes = $state({ items: null, unread: 0, err: '' })

export const local = (l) => l.map((n) => ({ ...n, title: trs(n.title), body: trs(n.body) }))

export async function loadNotes() {
  try {
    const r = await get('/notifications')
    Object.assign(notes, { items: local(r.items), unread: r.unread, err: '' })
  } catch (e) {
    notes.err = e.message
  }
}
export async function markRead() {
  if (!notes.unread) return
  await post('/notifications/read').catch(() => {})
  notes.unread = 0 // baris tetap bertanda sampai dimuat ulang
}
