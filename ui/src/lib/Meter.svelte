<script>
  // Batang pemakaian. max 0 = tanpa batas.
  import Icon from './Icon.svelte'
  import { slide } from './motion.js'
  let { used, max, unit = '', label = '' } = $props()
  const pct = $derived(max ? Math.min(100, (used / max) * 100) : 0)
</script>

<span class="m">
  {#if label}<span class="soft">{label}</span>{/if}
  {#if max}
    <span>{used} dari {max}{unit && ' ' + unit}</span>
    <span class="bar"><i use:slide={{ width: pct + '%' }} class:hot={pct >= 90}></i></span>
  {:else}
    <span class="inf">{used}{unit && ' ' + unit}, tanpa batas <Icon name="inf" /></span>
  {/if}
</span>

<style>
  .m { display: grid; gap: 5px; }
  .bar { display: block; height: 12px; border-radius: 99px; background: var(--track); overflow: hidden; }
  i { display: block; height: 100%; border-radius: 99px; background: var(--run); }
  .hot { background: var(--bad); }
  .inf { display: flex; align-items: center; gap: 8px; }
</style>
