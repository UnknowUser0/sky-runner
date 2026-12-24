// Admin punya dua workspace: "user" (seperti pengguna biasa; bawaan) dan "admin". Pilihan diingat per browser.
import { jump } from './router.svelte.js'

const KEY = 'sky.ws'
export const ws = $state({ mode: (typeof localStorage !== 'undefined' && localStorage.getItem(KEY)) || 'user' })
export function setWs(mode, hash = '#/') {
  ws.mode = mode
  try {
    localStorage.setItem(KEY, mode)
  } catch {}
  jump(hash)
}
