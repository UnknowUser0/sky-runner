// Semua gerak lewat berkas ini (motion.dev). "Kurangi gerakan" di perangkat: tiap animasi langsung ke akhirnya.
import { animate, inView, MotionGlobalConfig } from 'motion'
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
