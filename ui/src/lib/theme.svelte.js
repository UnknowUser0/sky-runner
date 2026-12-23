// Tema: 'auto' mengikuti perangkat, 'light' / 'dark' dipilih sendiri. Disimpan di browser ini saja.
const KEY = 'sky-theme'
const mq = matchMedia('(prefers-color-scheme: dark)')
export const theme = $state({ mode: localStorage.getItem(KEY) || 'auto', system: mq.matches })
mq.addEventListener('change', (e) => (theme.system = e.matches))
export const isDark = () => theme.mode === 'dark' || (theme.mode === 'auto' && theme.system)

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
// Satu tombol: balik terang/gelap. Bila hasilnya sama dengan perangkat, kembali mengikuti perangkat.
export function toggleTheme() {
  const dark = !isDark()
  setTheme(dark === theme.system ? 'auto' : dark ? 'dark' : 'light')
}
function apply() {
  if (theme.mode === 'auto') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = theme.mode
}
apply()
