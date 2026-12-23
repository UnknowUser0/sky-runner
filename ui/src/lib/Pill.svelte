<script>
  // Latar pilihan yang meluncur ke elemen [aria-current] atau [data-on] di dalam induknya.
  // bar: hanya garis tebal di bawahnya.
  // dep: nilai yang mengubah pilihan atau tata letak. Induk harus berposisi dan ber-isolation.
  import { animate } from 'motion'
  import { tick } from 'svelte'
  import { spring } from './motion.js'
  let { dep, bar = false } = $props()
  let el
  let placed = false
  function move(options) {
    const on = el?.parentElement.querySelector('[aria-current], [data-on]')
    if (!el) return
    if (!on?.offsetWidth) return (placed = false), animate(el, { opacity: 0 }, { duration: 0 })
    animate(el, { x: on.offsetLeft, y: on.offsetTop, width: on.offsetWidth, height: on.offsetHeight, opacity: 1 }, placed ? options : { duration: 0 })
    placed = true
  }
  $effect(() => {
    dep
    tick().then(() => move(spring))
  })
  $effect(() => {
    const o = new ResizeObserver(() => move({ duration: 0 }))
    o.observe(el.parentElement)
    return () => o.disconnect()
  })
</script>

<i bind:this={el} aria-hidden="true" class:bar></i>

<style>
  i { position: absolute; z-index: -1; top: 0; left: 0; opacity: 0; background: var(--pill); }
  .bar { background: linear-gradient(var(--ink), var(--ink)) bottom / 100% 4px no-repeat; }
</style>
