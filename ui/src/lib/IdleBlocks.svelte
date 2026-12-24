<script>
  // Pengganti peta blok saat tidak ada runner: blok kosong yang dilompati si Kubus. Blok yang diinjak menyala
  // sebentar. Hiasan saja, jadi tidak terbaca pembaca layar; keadaannya ditulis halaman pemakainya.
  import Hopper from './Hopper.svelte'
  const TOPS = [0.3, 0.46, 0.36, 0.56, 0.42, 0.26, 0.5, 0.34, 0.44, 0.6, 0.38, 0.28, 0.48, 0.32]
  const TONES = ['#38331f', '#2b2717', '#4a4535', '#322d1c']
  let w = $state(0), h = $state(0)
  let at = $state(1)
  const n = $derived(Math.max(3, Math.min(TOPS.length, Math.round(w / 118))))
  const size = $derived(Math.min(64, (w / n) * 0.62, h * 0.2))
  const spots = $derived(TOPS.slice(0, n).map((top, i) => ({ x: ((i + 0.5) * w) / n - size / 2, y: h * (1 - top) - size })))
</script>

<div class="map" aria-hidden="true" bind:clientWidth={w} bind:clientHeight={h}>
  {#each { length: n }, i}
    <i class:lit={i === at} style="left: {(i / n) * 100}%; width: {100 / n}%; height: {TOPS[i] * 100}%; --tone: {TONES[i % 4]}"></i>
  {/each}
  {#if w}<Hopper {spots} {size} bind:at />{/if}
</div>

<style>
  .map { position: relative; flex: 1 0 auto; height: var(--map, 470px); margin-top: 24px; overflow: hidden; background: #17150f; }
  i { position: absolute; bottom: 0; background: var(--tone); border: 2px solid #17150f; border-bottom: 0; transition: background-color 1.6s; }
  i.lit { background: #ffc61a; transition-duration: 80ms; }
  @media (prefers-reduced-motion: reduce) { i { transition: none; } }
  @container main (max-width: 760px) { .map { height: min(420px, var(--map, 420px)); margin-top: 18px; } }
</style>
