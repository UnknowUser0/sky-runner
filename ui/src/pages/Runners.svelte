<script>
  // Halaman publik: semua runner yang sedang hidup, dari semua repo yang terhubung. Untuk repo privat server hanya mengirim nama pemiliknya.
  // Tingginya tidak bergantung pada jumlah runner: peta blok membagi bidang yang tetap, papan memuat 10 baris per halaman.
  import { boardQs, paged } from '../lib/paged.svelte.js'
  import { since } from '../lib/dial.js'
  import { clock } from '../lib/clock.svelte.js'
  import { cap } from '../lib/format.js'
  import BlockMap from '../lib/BlockMap.svelte'
  import DepBoard from '../lib/DepBoard.svelte'
  import IdleBlocks from '../lib/IdleBlocks.svelte'
  import { tr, trh, words } from '../lib/i18n.js'
  let { authed } = $props()
  // svelte-ignore state_referenced_locally
  const live = paged(() => '/runners' + boardQs('owner'), authed ? ['jobs', 'hosts'] : [], authed ? 30000 : 15000)
  const d = $derived(live.d)
  const link = (r) => (r.private || !authed ? null : '/dashboard#/logs/' + r.job_id)
</script>

{#if !d}<div class="body {live.err ? 'error' : 'soft wait'}" role={live.err ? 'alert' : undefined}>{live.err || tr('Memuat…')}</div>
{:else if !d.all}
  <section class="ground top idle">
    <div class="head">
      <h1>{tr('Tidak ada runner yang hidup')}</h1>
      <div class="facts"><p>{tr('Runner muncul di sini begitu ada job yang memakai label sky-runner.')}</p></div>
    </div>
    <IdleBlocks />
  </section>
{:else}
  <section class="ground top">
    <div class="head">
      <h1>{tr('{count} runner sedang hidup', { n: d.all, count: cap(words(d.all)) })}</h1>
      <div class="facts">
        <p>{tr('Runner terlama sudah hidup {time}.', { time: since(d.oldest, clock.t) })}</p>
        {#if d.hidden}<p>{tr('{hidden} runner berasal dari repo privat, jadi hanya nama pemiliknya yang ditampilkan.', { hidden: d.hidden })}</p>{/if}
        {#if !authed && d.all > d.hidden}<p>{@html trh('<a href="/dashboard">Masuk</a> untuk membuka log job dari repo publik.')}</p>{/if}
        {#if live.err}<p class="error" role="alert">{live.err}</p>{/if}
      </div>
    </div>
    <BlockMap {d} />
  </section>
  <DepBoard {d} {link} />
{/if}

<style>
  .top { padding: 18px var(--pad) 22px; }
  .idle { display: flex; flex-direction: column; min-height: calc(100vh - 72px); }
  .head { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 14px 48px; }
  h1 { flex: 1 1 460px; font-size: 62px; }
  .facts { flex: 0 1 440px; display: grid; gap: 6px; text-wrap: pretty; }
  @container main (max-width: 760px) {
    .top { padding: 10px 16px 14px; }
    h1 { flex-basis: 100%; font-size: 46px; }
  }
</style>
