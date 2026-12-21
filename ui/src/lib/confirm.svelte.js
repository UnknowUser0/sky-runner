// Pengganti window.confirm: dialog bertema. await confirmDialog({...}) -> true bila dikonfirmasi.
export const confirmState = $state({ open: false, title: '', message: '', action: 'Ya', danger: false })
let resolve = null

export function confirmDialog({ title, message = '', action = 'Lanjutkan', danger = false }) {
  Object.assign(confirmState, { open: true, title, message, action, danger })
  return new Promise((r) => (resolve = r))
}
export function answer(v) {
  confirmState.open = false
  resolve?.(v)
  resolve = null
}
