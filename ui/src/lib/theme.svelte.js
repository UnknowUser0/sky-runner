// Tema: 'auto' mengikuti sistem, 'light' / 'dark' dipilih admin. Disimpan di browser ini saja.
const KEY = 'sky-theme'
export const theme = $state({ mode: localStorage.getItem(KEY) || 'auto' })

export function setTheme(mode) {
  theme.mode = mode
  localStorage.setItem(KEY, mode)
  apply()
}
function apply() {
  if (theme.mode === 'auto') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = theme.mode
}
apply()
