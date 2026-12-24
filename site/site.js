// Tema, dropdown bahasa, dan daftar halaman dokumen. Dimuat di <head> supaya warna tidak berkedip.
// Tanpa skrip ini situs tetap jalan: tema mengikuti perangkat dan dropdown memakai <details>.
(() => {
  const KEY = 'sky-theme', root = document.documentElement, dark = matchMedia('(prefers-color-scheme: dark)')
  let mode = null
  try { mode = localStorage.getItem(KEY) } catch {} // penyimpanan bisa diblokir
  const isDark = () => (mode ? mode === 'dark' : dark.matches)
  const apply = () => {
    if (mode === 'dark' || mode === 'light') root.dataset.theme = mode
    else { mode = null; delete root.dataset.theme }
    document.querySelector('.theme')?.setAttribute('aria-pressed', isDark())
  }
  apply()
  dark.addEventListener('change', apply)

  document.addEventListener('DOMContentLoaded', () => {
    const theme = document.querySelector('.theme'), lang = document.querySelector('.lang'), pages = document.querySelector('.pages')
    theme.hidden = false
    apply()
    theme.addEventListener('click', () => {
      const next = !isDark()
      mode = next === dark.matches ? null : next ? 'dark' : 'light' // sama dengan perangkat: kembali mengikutinya
      try { mode ? localStorage.setItem(KEY, mode) : localStorage.removeItem(KEY) } catch {}
      apply()
    })
    document.addEventListener('click', (e) => { if (!lang.contains(e.target)) lang.open = false })
    lang.addEventListener('focusout', (e) => { if (e.relatedTarget && !lang.contains(e.relatedTarget)) lang.open = false })
    lang.addEventListener('keydown', (e) => { if (e.key === 'Escape' && lang.open) { lang.open = false; lang.firstElementChild.focus() } })
    if (pages) {
      const small = matchMedia('(max-width: 860px)'), fit = () => (pages.open = !small.matches)
      fit()
      small.addEventListener('change', fit)
    }
  })
})()
