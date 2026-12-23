<script>
  // Jam kecil: busur menunjukkan beban (0..1). off: tidak berdetak (host terputus).
  import { arc } from './dial.js'
  let { load = 0, off = false, size = 40 } = $props()
</script>

<svg aria-hidden="true" width={size} height={size} viewBox="0 0 800 800" class:off>
  <circle cx="400" cy="400" r="396" />
  {#if off}<path d="M250 250 550 550M550 250 250 550" stroke-width="90" />
  {:else if load > 0}<path d={arc(230, 0, -60 * Math.min(1, load))} stroke-width="170" />
  {:else}<path d="M400 60v110M400 630v110M60 400h110M630 400h110" stroke-width="60" />{/if}
</svg>

<style>
  svg { flex: none; display: block; }
  circle { fill: light-dark(#17150f, #3d3828); }
  path { fill: none; stroke: #ffc61a; }
  .off circle { fill: var(--bad); }
  .off path { stroke: var(--bg); }
</style>
