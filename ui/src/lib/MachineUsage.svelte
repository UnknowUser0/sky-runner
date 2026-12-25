<script>
  // Pemakaian seluruh mesin satu host: angka terkini, lalu grafiknya.
  import { get } from './api.js'
  import { bytes } from './format.js'
  import Chart from './Chart.svelte'
  import Tile from './Tile.svelte'
  import { num, tr } from './i18n.js'

  let { id } = $props()
  let range = $state('1h')
  let d = $state.raw(null)
  let err = $state('')
  let at = $state(null) // waktu yang ditunjuk, sama untuk semua grafik
  $effect(() => {
    const r = range
    at = null
    const run = () => get(`/host-usage/${encodeURIComponent(id)}?range=${r}`).then((x) => r === range && ((d = x), (err = '')), (e) => (err = e.message))
    run()
    const t = setInterval(run, r === '1h' ? 15000 : 60000)
    return () => clearInterval(t)
  })
  const pct = (v) => num(Math.round(v)) + '%'
  const seri = (key, name, c = '--run') => ({ key, name, color: `var(${c})` })
  const PERCENT = [['cpu', 'CPU'], ['mem', 'RAM'], ['disk', tr('Disk terisi')]]
  const RATE = [
    [tr('Baca dan tulis disk per detik'), [seri('read', tr('Baca')), seri('write', tr('Tulis'), '--sun')]],
    [tr('Jaringan per detik'), [seri('rx', tr('Data masuk')), seri('tx', tr('Data keluar'), '--sun')]],
  ]
  const any = $derived(d?.points.some((p) => p.cpu !== null))
  const RANGES = [['1h', tr('1 jam')], ['24h', tr('24 jam')], ['7d', tr('7 hari')]]
</script>

<section>
  <div class="sec">
    <h2>{tr('Pemakaian mesin')}</h2>
    <div class="chips" role="group" aria-label={tr('Rentang waktu')}>
      {#each RANGES as [k, label]}<button class="chip" aria-pressed={range === k} onclick={() => (range = k)}>{label}</button>{/each}
    </div>
  </div>
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if any}
    <p class="soft">{tr('Seluruh mesin, termasuk VM dan program lain di luar sky-runner.')}</p>
    <div class="tiles">
      {#each PERCENT as [k, name]}<Tile label={name} value={d.now?.[k] ?? null} fmt={pct} part={(d.now?.[k] ?? 0) / 100} />{/each}
      <Tile label={tr('Total jaringan')} value={d.rx_total} fmt={bytes} of={tr('diterima')} note={tr('{n} dikirim, {range} terakhir', { n: bytes(d.tx_total), range: RANGES.find(([k]) => k === range)[1] })} />
    </div>
    <div class="charts" style="--min: 300px">
      {#each PERCENT as [k, name]}<figure><figcaption><b>{name}</b></figcaption><Chart series={[seri(k, name)]} line gaps full={100} fmt={pct} data={d.points} step={d.step_sec} bind:at label={tr('Grafik garis {name} dalam persen', { name })} /></figure>{/each}
    </div>
    <div class="charts" style="--min: 420px">
      {#each RATE as [name, series]}<figure><figcaption><b>{name}</b></figcaption><Chart {series} fmt={bytes} data={d.points} step={d.step_sec} bind:at label={tr('Grafik batang: {name}', { name })} /></figure>{/each}
    </div>
  {:else if d}<p class="soft">{tr('Belum ada data pada rentang ini. Agent v0.12.0 ke atas mengirimnya tiap 10 detik.')}</p>
  {:else if !err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</section>

<style>
  .tiles { margin-top: 16px; }
  /* flex, bukan grid: baris yang tidak penuh melebar, jadi tidak ada celah di kanan. */
  .charts { display: flex; flex-wrap: wrap; gap: 28px 32px; margin-top: 28px; }
  figure { flex: 1 1 min(100%, var(--min)); min-width: 0; margin: 0; }
  figcaption { margin-bottom: 10px; }
</style>
