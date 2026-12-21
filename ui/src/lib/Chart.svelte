<script>
  // Pulau grafik: recharts dimuat malas, hanya saat halaman yang butuh grafik dibuka.
  let { kind, height = 240, label, ...props } = $props()
  let el = $state()
  let h = null
  let alive = true

  $effect(() => {
    const p = $state.snapshot(props)
    if (!el) return
    if (h) return h.update(p)
    import('../charts/charts.jsx').then((m) => {
      if (alive && !h) h = m.mount(el, kind, p)
    })
  })
  $effect(() => () => {
    alive = false
    h?.destroy()
    h = null
  })
</script>

<div bind:this={el} class="chart" style:height={height + 'px'} role="img" aria-label={label}></div>

<style>
  .chart { width: 100%; min-width: 0; }
  .chart :global(.recharts-wrapper) { font-family: inherit; }
  .chart :global(.recharts-legend-item-text) { color: var(--soft) !important; }
</style>
