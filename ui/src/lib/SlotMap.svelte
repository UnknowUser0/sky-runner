<script>
  // Satu sel = satu vCPU host. Terisi = dipakai VM. Dibatasi 64 sel; di atas itu
  // satu sel mewakili beberapa vCPU. `used` adalah agregat per host, bukan posisi VM.
  let { total, used, state = 'active', size = 12 } = $props()
  const n = $derived(Math.max(1, Math.min(64, total)))
  const filled = $derived(total ? Math.round((Math.min(used, total) / total) * n) : 0)
</script>

<span class="map {state}" style:--s="{size}px" role="img" aria-label="{used} dari {total} vCPU terpakai">
  {#each { length: n } as _, i}<b class:on={i < filled} style:--i={i}></b>{/each}
</span>

<style>
  .map { display: flex; flex-wrap: wrap; gap: 3px; max-width: calc(32 * (var(--s) + 3px)); }
  b { width: var(--s); height: calc(var(--s) * 1.5); border: 1.5px solid var(--rule-strong); border-radius: 2px; }
  .on { background: var(--cobalt); border-color: var(--cobalt); animation: fill 420ms ease-out backwards; animation-delay: calc(var(--i) * 14ms); }
  .draining .on { background: var(--hatch), var(--sheet); border-color: var(--amber); }
  .unhealthy b { border-color: var(--red); border-style: dashed; opacity: 0.55; background: none; }
  .revoked b { opacity: 0.35; background: none; }
  @keyframes fill { from { transform: scaleY(0.2); opacity: 0; } }
</style>
