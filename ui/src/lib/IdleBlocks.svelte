<script>
  // Pengganti peta blok saat tidak ada runner: blok kosong yang dilompati si Kubus. Blok yang diinjak menyala
  // sebentar. Hiasan saja, jadi tidak terbaca pembaca layar; keadaannya ditulis halaman pemakainya.
  import { animate, inView } from 'motion'
  import { calm } from './motion.js'
  const TOPS = [0.3, 0.46, 0.36, 0.56, 0.42, 0.26, 0.5, 0.34, 0.44, 0.6, 0.38, 0.28, 0.48, 0.32]
  const TONES = ['#38331f', '#2b2717', '#4a4535', '#322d1c']
  let w = $state(0), h = $state(0)
  let at = $state(1), look = $state(1)
  const n = $derived(Math.max(3, Math.min(TOPS.length, Math.round(w / 118))))
  const size = $derived(Math.min(64, (w / n) * 0.62, h * 0.2))
  const spot = (i) => ({ x: ((i + 0.5) * w) / n - size / 2, y: h * (1 - TOPS[i]) - size })

  // Lompat ke kolom lain, atau di tempat bila i kolom yang sama. Selesai saat mendarat.
  async function hop(el, i, high = 0.16) {
    const a = spot(at), b = spot(i), body = el.firstElementChild
    if (i !== at) look = Math.sign(i - at)
    await animate(body, { scaleY: [1, 0.78], scaleX: [1, 1.12] }, { duration: 0.12 })
    animate(body, { scaleY: [0.78, 1.12, 1], scaleX: [1.12, 0.92, 1] }, { duration: 0.4 })
    if (high > 0.2) animate(body, { rotate: [0, 360 * look] }, { duration: 0.62 })
    const top = Math.max(0, Math.min(a.y, b.y) - h * high)
    const time = high > 0.2 ? 0.62 : 0.46
    animate(el, { x: [a.x, b.x] }, { duration: time, ease: 'linear' })
    await animate(el, { y: [a.y, top, b.y] }, { duration: time, ease: ['easeOut', 'easeIn'] })
    at = i
    animate(body, { scaleY: [0.74, 1.06, 1], scaleX: [1.16, 0.96, 1] }, { duration: 0.32 })
  }

  function play(el, dims) {
    let alive, wake, poked = false
    const rest = (ms) => new Promise((r) => ((wake = r), setTimeout(r, ms)))
    const sit = () => {
      if (at >= n) at = n - 1
      const p = spot(at)
      animate(el, p, { duration: 0 })
    }
    async function run(me) {
      let dir = 1
      while (alive === me) {
        await rest(500 + Math.random() * 1300)
        if (alive !== me) return
        if (poked) {
          poked = false
          await hop(el, at, 0.34)
          continue
        }
        if (Math.random() < 0.18) dir = -dir
        if (at + dir < 0 || at + dir >= n) dir = -dir
        await hop(el, at + dir)
      }
    }
    const start = () => {
      stop?.()
      sit()
      stop = calm() ? null : inView(el, () => {
        run((alive = {}))
        return () => ((alive = null), wake?.())
      })
    }
    let stop
    const map = el.parentElement
    const poke = () => ((poked = true), wake?.())
    const see = (e) => (look = e.clientX > el.getBoundingClientRect().left + size / 2 ? 1 : -1)
    map.addEventListener('pointerdown', poke)
    map.addEventListener('pointermove', see)
    if (dims.w) start()
    return {
      update: (d) => d.w && start(), // ukuran berubah: tempatnya dihitung ulang
      destroy() {
        stop?.()
        alive = null
        map.removeEventListener('pointerdown', poke)
        map.removeEventListener('pointermove', see)
      },
    }
  }
</script>

<div class="map" aria-hidden="true" bind:clientWidth={w} bind:clientHeight={h}>
  {#each { length: n }, i}
    <i class:lit={i === at} style="left: {(i / n) * 100}%; width: {100 / n}%; height: {TOPS[i] * 100}%; --tone: {TONES[i % 4]}"></i>
  {/each}
  <div class="kubus" style="width: {size}px; height: {size}px" use:play={{ w, h }}>
    <svg viewBox="0 0 64 64" overflow="visible">
      <path d="M17 58v8M47 58v8" stroke="#ffc61a" stroke-width="8" />
      <rect x="2" y="2" width="60" height="58" fill="#ffc61a" />
      <rect x="2" y="50" width="60" height="10" fill="#d29e00" />
      <g class="eyes" style="transform: translateX({look * 7}px)">
        <rect x="17" y="17" width="9" height="16" fill="#17150f" /><rect x="38" y="17" width="9" height="16" fill="#17150f" />
        <path d="M26 41h12" stroke="#17150f" stroke-width="4" />
      </g>
    </svg>
  </div>
</div>

<style>
  .map { position: relative; flex: 1 0 auto; height: var(--map, 470px); margin-top: 24px; overflow: hidden; background: #17150f; }
  i { position: absolute; bottom: 0; background: var(--tone); border: 2px solid #17150f; border-bottom: 0; transition: background-color 1.6s; }
  i.lit { background: #ffc61a; transition-duration: 80ms; }
  .kubus { position: absolute; left: 0; top: 0; }
  svg { display: block; width: 100%; height: 100%; transform-origin: 50% 100%; }
  .eyes { transition: transform 180ms; }
  .eyes rect { transform-box: fill-box; transform-origin: center; animation: blink 4.2s infinite; }
  @keyframes blink { 0%, 95%, 100% { transform: scaleY(1); } 97.5% { transform: scaleY(0.1); } }
  @media (prefers-reduced-motion: reduce) { .eyes, i { transition: none; } .eyes rect { animation: none; } }
  @container main (max-width: 760px) { .map { height: min(420px, var(--map, 420px)); margin-top: 18px; } }
</style>
