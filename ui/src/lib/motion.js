// Semua gerak lewat berkas ini (motion.dev). "Kurangi gerakan" di perangkat: tiap animasi langsung ke akhirnya.
import { animate, inView, MotionGlobalConfig, stagger } from 'motion'
import { blend } from './curve.js'

const mq = matchMedia('(prefers-reduced-motion: reduce)')
const sync = () => (MotionGlobalConfig.skipAnimations = mq.matches)
sync()
mq.addEventListener('change', sync)
export const calm = () => mq.matches
export const spring = { type: 'spring', stiffness: 420, damping: 34 }

// Gerak berulang; berhenti saat elemen tidak terlihat. Mengembalikan fungsi pembersih.
export function loop(el, keyframes, options) {
  if (calm()) return () => {}
  let a
  const off = inView(el, () => {
    a = animate(el, keyframes, { repeat: Infinity, ...options })
    return () => a.stop()
  })
  return () => (off(), a?.stop())
}

// Ubah baris angka dari prev ke next; set dipanggil tiap frame. Mengembalikan fungsi pembersih.
export function grow(prev, next, set) {
  if (calm()) return set(next), () => {}
  const a = animate(0, 1, { duration: 0.9, ease: [0.2, 0.7, 0.2, 1], onUpdate: (p) => set(blend(prev, next, p)) })
  return () => a.stop()
}

// use:slide={{ width: '40%' }}: langsung benar saat muncul, lalu bergerak hanya bila nilainya berubah.
export function slide(el, to) {
  Object.assign(el.style, to)
  return { update: (next) => void animate(el, next, { type: 'spring', stiffness: 150, damping: 20 }) }
}

// use:flow pada wadah daftar ber-key: baris baru meluncur masuk, baris lain bergeser ke tempat barunya.
export function flow(node) {
  const measure = () => new Map([...node.children].map((c) => [c, c.offsetTop - node.offsetTop]))
  let was = measure()
  const o = new MutationObserver(() => {
    const now = measure()
    let fresh = 0
    for (const [el, top] of now) {
      if (!was.has(el)) animate(el, { opacity: [0, 1], x: [-18, 0] }, { ...spring, delay: Math.min(fresh++ * 0.03, 0.3) })
      else if (was.get(el) !== top) animate(el, { y: [was.get(el) - top, 0] }, spring)
    }
    was = now
  })
  o.observe(node, { childList: true })
  return { destroy: () => o.disconnect() }
}

// Bagian halaman naik berurutan saat halaman dibuka, begitu juga bagian yang baru muncul setelah datanya tiba.
// Mengembalikan fungsi pembersih.
export function enter(main) {
  const rise = (els) => {
    els = els.filter((el) => el.isConnected && !el.matches('dialog, .flash, .wait'))
    if (els.length) animate(els, { opacity: [0, 1], y: [14, 0] }, { duration: 0.42, delay: stagger(0.04), ease: [0.22, 1, 0.36, 1] })
  }
  const o = new MutationObserver((list) => open(list.flatMap((m) => [...m.addedNodes]).filter((n) => n.nodeType === 1)))
  const open = (els) => rise(els.flatMap((el) => {
    if (!el.matches('.body')) return el
    o.observe(el, { childList: true })
    return [...el.children]
  }))
  o.observe(main, { childList: true })
  open([...main.children])
  return () => o.disconnect()
}

// Halaman lama memudar sebelum diganti. Mengembalikan fungsi yang menampilkan <main> lagi.
export async function leave() {
  const main = document.querySelector('main')
  if (!main || calm()) return () => {}
  const a = main.animate({ opacity: 0 }, { duration: 110, easing: 'ease-in', fill: 'forwards' })
  await new Promise((r) => setTimeout(r, 110)) // bukan a.finished: tidak pernah selesai di tab yang tersembunyi
  return () => a.cancel()
}

// use:fold={open}: isi grup menu membuka dan menutup. Saat tertutup display none, jadi tidak terjangkau Tab.
export function fold(el, open) {
  const rest = () => Object.assign(el.style, { display: open ? '' : 'none', height: '', overflow: '' })
  let a
  rest()
  return {
    update(next) {
      if (next === open) return
      a?.stop()
      const from = open ? el.offsetHeight : 0
      open = next
      Object.assign(el.style, { display: '', height: '', overflow: 'hidden' })
      const to = open ? el.scrollHeight : 0
      const run = (a = animate(el, { height: [from + 'px', to + 'px'], opacity: open ? 1 : 0 }, { duration: 0.24, ease: [0.2, 0.7, 0.2, 1] }))
      run.then(() => a === run && rest())
    },
    destroy: () => a?.stop(),
  }
}

// Tombol menekan ke dalam saat disentuh. Satu pendengar untuk seluruh halaman.
let held
addEventListener('pointerdown', (e) => {
  held = e.target.closest?.('.btn:not(:disabled), .chip, .num')
  if (held) animate(held, { scale: 0.95 }, { duration: 0.1 })
})
for (const t of ['pointerup', 'pointercancel']) addEventListener(t, () => {
  if (held) animate(held, { scale: 1 }, { type: 'spring', stiffness: 600, damping: 15 })
  held = null
})
