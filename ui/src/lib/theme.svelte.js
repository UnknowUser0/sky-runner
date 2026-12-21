// Tema: 'auto' mengikuti sistem, 'light' / 'dark' dipilih admin. Disimpan di browser ini saja.
const KEY = 'sky-theme'
export const theme = $state({ mode: localStorage.getItem(KEY) || 'auto' })

export function setTheme(mode) {
  // Transisi warna singkat hanya saat tema diganti (bukan saat memuat halaman).
  if (!matchMedia('(prefers-reduced-motion: reduce)').matches) {
    const el = document.documentElement
    el.classList.add('theming')
    setTimeout(() => el.classList.remove('theming'), 400)
  }
  theme.mode = mode
  localStorage.setItem(KEY, mode)
  apply()
}
function apply() {
  if (theme.mode === 'auto') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = theme.mode
}
apply()
