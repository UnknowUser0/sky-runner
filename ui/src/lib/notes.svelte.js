// Notifikasi, dipakai bersama oleh lencana sidebar dan halaman Notifikasi.
import { get, post } from './api.js'
export const notes = $state({ items: null, unread: 0, err: '' })

export async function loadNotes() {
  try {
    const r = await get('/notifications')
    Object.assign(notes, { items: r.items, unread: r.unread, err: '' })
  } catch (e) {
    notes.err = e.message
  }
}
export async function markRead() {
  if (!notes.unread) return
  await post('/notifications/read').catch(() => {})
  notes.unread = 0 // baris tetap bertanda sampai dimuat ulang
}
