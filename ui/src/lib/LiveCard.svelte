<script>
  // Kartu "Sedang berjalan" di dashboard: peta blok yang sama dengan halaman publik. Papannya (DepBoard) dipasang halaman di bawahnya.
  import BlockMap from './BlockMap.svelte'
  import IdleBlocks from './IdleBlocks.svelte'
  import { tr } from './i18n.js'
  let { d, by, empty } = $props()
</script>

<section class="ground live">
  <div class="sec"><h2>{tr('Sedang berjalan')}</h2><a href="#/jobs">{tr('Lihat semua job')}</a></div>
  {#if d?.all}<BlockMap {d} {by} />
  {:else}<IdleBlocks /><p class="none">{empty}</p>{/if}
</section>

<style>
  .live { --map: 360px; display: flex; flex-direction: column; padding: 20px 22px 14px; }
  .live > :global(.map) { margin-top: 8px; }
  .none { min-height: 48px; padding-top: 12px; font-size: 18px; }
</style>
