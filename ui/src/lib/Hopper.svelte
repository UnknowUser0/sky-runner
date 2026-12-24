<script>
  // Si Kubus melompat dari satu tempat ke tempat lain di dalam elemen induknya: IdleBlocks dan BlockMap.
  // spots: [{ x, y }] px, minimal satu. cheer: angka yang bila naik membuatnya melompat tinggi.
  import { animate, inView } from 'motion'
  import { calm } from './motion.js'
  import Kubus from './Kubus.svelte'
  let { spots, size, cheer = 0, edge = false, at = $bindable(0) } = $props()
  let look = $state(1)

  // Lompat ke tempat lain, atau di tempat bila i sama dengan at. Selesai saat mendarat.
  async function hop(el, i, high = 0.16) {
    const a = spots[at], b = spots[i], body = el.firstElementChild, h = el.parentElement.clientHeight
    if (i !== at) look = Math.sign(b.x - a.x) || 1
    await animate(body, { scaleY: [1, 0.78], scaleX: [1, 1.12] }, { duration: 0.12 })
    animate(body, { scaleY: [0.78, 1.12, 1], scaleX: [1.12, 0.92, 1] }, { duration: 0.4 })
    if (high > 0.2) animate(body, { rotate: [0, 360 * look] }, { duration: 0.62 })
    const top = Math.max(0, Math.min(a.y, b.y) - h * high)
    const time = high > 0.2 ? 0.62 : 0.46
    animate(el, { x: [a.x, b.x] }, { duration: time, ease: 'linear' })
    await animate(el, { y: [a.y, top, b.y] }, { duration: time, ease: ['easeOut', 'easeIn'] })
    at = Math.min(i, spots.length - 1)
    animate(body, { scaleY: [0.74, 1.06, 1], scaleX: [1.16, 0.96, 1] }, { duration: 0.32 })
  }

  function play(el, now) {
    let alive, wake, poked = false
    const rest = (ms) => new Promise((r) => ((wake = r), setTimeout(r, ms)))
    const sit = () => {
      at = Math.min(at, spots.length - 1)
      animate(el, { x: spots[at].x, y: spots[at].y }, { duration: 0 })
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
        if (at + dir < 0 || at + dir >= spots.length) dir = -dir
        await hop(el, spots[at + dir] ? at + dir : at)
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
    start()
    return {
      update(next) {
        if (next.cheer > now.cheer) poke()
        if (next.key !== now.key) start() // tempatnya berubah
        now = next
      },
      destroy() {
        stop?.()
        alive = null
        map.removeEventListener('pointerdown', poke)
        map.removeEventListener('pointermove', see)
      },
    }
  }
</script>

<div class="kubus" aria-hidden="true" style="width: {size}px; height: {size}px" use:play={{ cheer, key: JSON.stringify(spots) }}>
  <Kubus {look} {edge} />
</div>

<style>
  .kubus { position: absolute; left: 0; top: 0; pointer-events: none; }
</style>
