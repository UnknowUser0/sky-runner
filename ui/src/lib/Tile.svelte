<script>
  // Ubin angka di beranda. part (0..1) menampilkan batang; null berarti tanpa batas, jadi tanpa batang.
  import Num from './Num.svelte'
  import { slide } from './motion.js'
  let { label, value, of = '', note = '', part = null, bad = false, href = null, fmt = undefined } = $props()
</script>

<svelte:element this={href ? 'a' : 'div'} {href} class="tile">
  <span class="k">{label}</span>
  <span class="v" class:bad>{#if value === null}-{:else}<Num {value} {fmt} />{/if}{#if of}<small>{of}</small>{/if}</span>
  {#if part !== null}<span class="bar"><i use:slide={{ width: Math.min(100, part * 100) + '%' }} class:hot={part >= 0.9}></i></span>{/if}
  {#if note}<span class="n">{note}</span>{/if}
</svelte:element>

<style>
  .tile { display: flex; flex-direction: column; gap: 6px; min-width: 0; padding: 18px 20px; border: 1px solid var(--line); text-decoration: none; }
  a.tile:hover { border-color: var(--edge); }
  a.tile:hover .k { text-decoration: underline; text-underline-offset: 4px; }
  .k { font-weight: 600; }
  .v { font-size: 42px; line-height: 1.05; font-weight: 800; letter-spacing: -0.04em; }
  .v small { display: inline; margin-left: 7px; font-size: 18px; font-weight: 500; letter-spacing: 0; color: var(--soft); }
  @container main (max-width: 760px) { .tile { padding: 14px; } .v { font-size: 34px; } .v small { margin-left: 5px; font-size: 16px; } }
  .bad { color: var(--bad); }
  .bar { height: 10px; margin: 4px 0 2px; background: var(--track); }
  i { display: block; height: 100%; background: var(--run); }
  .hot { background: var(--bad); }
  .n { color: var(--soft); font-size: 16px; }
</style>
