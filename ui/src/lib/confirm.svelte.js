// Pengganti window.confirm: dialog bertema. await confirmDialog({...}) -> true bila dikonfirmasi.
import { tr } from './i18n.js'
export const confirmState = $state({ open: false, title: '', message: '', action: tr('Ya'), danger: false })
let resolve = null

export function confirmDialog({ title, message = '', action = tr('Lanjutkan'), danger = false }) {
  Object.assign(confirmState, { open: true, title, message, action, danger })
  return new Promise((r) => (resolve = r))
}
export function answer(v) {
  confirmState.open = false
  resolve?.(v)
  resolve = null
}
