<script>
  // Kartu "Sedang berjalan" di dashboard: peta blok yang sama dengan halaman publik. Papannya (DepBoard) dipasang halaman di bawahnya.
  import BlockMap from './BlockMap.svelte'
  import Dial from './Dial.svelte'
  import { clock, hhmm } from './clock.svelte.js'
  import { tr } from './i18n.js'
  let { d, by, empty } = $props()
</script>

<section class="ground live">
  <div class="sec"><h2>{tr('Sedang berjalan')}</h2><a href="#/jobs">{tr('Lihat semua job')}</a></div>
  {#if d?.all}<BlockMap {d} {by} />
  {:else}<div class="none"><div><Dial big={hhmm(clock.t)} small={tr('sekarang')} label={tr('Jam menunjukkan pukul {t}', { t: hhmm(clock.t) })} /></div><p>{empty}</p></div>{/if}
</section>

<style>
  .live { --map: 360px; display: flex; flex-direction: column; padding: 20px 22px 14px; }
  .live > :global(.map) { margin-top: 8px; }
  .none { display: flex; flex-wrap: wrap; align-items: center; gap: 20px 32px; padding: 12px 0; font-size: 20px; }
  .none > div { flex: 0 1 280px; }
</style>
