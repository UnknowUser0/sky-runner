<script>
  // Grafik waktu: series dengan `bar` ditumpuk jadi batang, satu seri `line` jadi garis.
  // gaps: null berarti tidak ada data dan garisnya terputus (0 tetap digambar). full: puncak sumbu yang tetap.
  // at (indeks yang ditunjuk) bisa dibagi, supaya dua grafik menunjuk waktu yang sama.
  import { untrack } from 'svelte'
  import { gridStep } from './curve.js'
  import { grow } from './motion.js'
  import Scrub from './Scrub.svelte'
  import { date, num, tr } from './i18n.js'

  let { data, step, series, line = false, gaps = false, full: ceil = 0, fmt = (v) => num(v), at = $bindable(null), label } = $props()
  const H = 210, L = 58, B = 28, T = 8
  let w = $state(0)
  let off = $state([]) // seri yang disembunyikan lewat legenda
  const on = $derived(series.filter((s) => !off.includes(s.key)))

  let rows = $state.raw([])
  $effect(() => {
    const next = data.map((d) => series.map((s) => (off.includes(s.key) ? 0 : d[s.key])))
    return grow(untrack(() => rows), next, (r) => (rows = r))
  })
  const max = $derived(Math.max(...data.map((d) => on.reduce((n, s) => n + d[s.key], 0)), 0))
  const grid = $derived(gridStep(ceil || max))
  const top = $derived(ceil || Math.max(grid, Math.ceil(max / grid - 1e-9) * grid))
  const Y = (v) => T + (H - T - B) * (1 - v / top)
  const band = $derived(Math.max(0, w - L) / Math.max(1, data.length))
  const X = (i) => L + band * (i + 0.5)
  // Tanpa gaps, bucket bernilai 0 berarti tidak ada VM, jadi garis melewatinya.
  const has = (i) => (gaps ? data[i]?.[series[0].key] != null : !!data[i]?.[series[0].key])
  const path = $derived(line ? rows.map(([v], i) => (has(i) ? `${i && (!gaps || has(i - 1)) ? 'L' : 'M'}${X(i)} ${Y(v)}` : '')).join('').replace(/^L/, 'M') : '')
  const none = $derived(gaps ? tr('Tidak ada data') : tr('Tidak ada VM'))

  const day = { day: 'numeric', month: 'short' }, hm = { hour: '2-digit', minute: '2-digit' }
  const tick = (t) => date(t, step >= 7200 ? day : hm)
  const full = (t) => date(t, step >= 86400 ? day : { ...day, ...hm })
  const every = $derived(Math.max(1, Math.ceil(76 / (band || 76))))
  const shown = $derived(at ?? data.length - 1)
  const text = $derived(data[shown] ? `${full(data[shown].t)}: ` + on.map((s) => `${s.name} ${line && !has(shown) ? none : fmt(data[shown][s.key] ?? 0)}`).join(', ') : '')
  const toggle = (k) => (off = off.includes(k) ? off.filter((x) => x !== k) : [...off, k])
</script>

<div class="plot" bind:clientWidth={w} style:height="{H}px">
  <svg aria-hidden="true" width={w} height={H}>
    {#each { length: Math.round(top / grid) + 1 }, i}
      <line x1={L} x2={w} y1={Y(i * grid)} y2={Y(i * grid)} class="grid" /><text x={L - 10} y={Y(i * grid) + 5} text-anchor="end">{fmt(i * grid)}</text>
    {/each}
    {#if at !== null && data[at]}<rect x={X(at) - band / 2} y={T} width={band} height={H - T - B} class="hit" />{/if}
    {#if line}
      {#if path}<path d={path} style:stroke={series[0].color} />{/if}
      {#if at !== null && rows[at] && has(at)}<circle cx={X(at)} cy={Y(rows[at][0])} r="8" style:fill={series[0].color} />{/if}
    {:else}
      {#each rows as r, i}
        {#each r as v, j}
          {@const base = r.slice(0, j).reduce((a, b) => a + b, 0)}
          {#if v > 0.01}<rect x={X(i) - band * 0.36} y={Y(base + v)} width={band * 0.72} height={Math.max(0, Y(base) - Y(base + v))} rx={Math.min(3, band * 0.2)} style:fill={series[j].color} />{/if}
        {/each}
      {/each}
    {/if}
    {#each data as d, i}{#if i % every === 0 && X(i) + 24 < w}<text x={X(i)} y={H - 6} text-anchor="middle">{tick(d.t)}</text>{/if}{/each}
  </svg>
  <div class="over" style:left="{L}px" style:bottom="{B}px"><Scrub n={data.length} bind:at {label} {text} band /></div>
</div>
<div class="read" aria-hidden="true">
  <b>{at === null ? tr('Tunjuk grafik untuk rinciannya') : full(data[at]?.t)}</b>
  {#if line && at !== null}<span>{has(at) ? fmt(data[at][series[0].key]) : none}</span>{/if}
</div>
{#if !line}
  <div class="legend" role="group" aria-label={tr('Seri yang ditampilkan')}>
    {#each series as s}
      <button aria-pressed={!off.includes(s.key)} onclick={() => toggle(s.key)}><i style:background={s.color}></i>{s.name}{#if at !== null && !off.includes(s.key)}<b>{fmt(data[at]?.[s.key] ?? 0)}</b>{/if}</button>
    {/each}
  </div>
{/if}

<style>
  .plot { position: relative; }
  svg { position: absolute; inset: 0; }
  text { fill: var(--soft); font-size: 14px; }
  .grid { stroke: var(--line); }
  .hit { fill: color-mix(in srgb, var(--ink) 9%, transparent); }
  path { fill: none; stroke-width: 4; stroke-linecap: round; stroke-linejoin: round; }
  circle { stroke: var(--bg); stroke-width: 3; }
  .over { position: absolute; right: 0; top: 0; }
  .read { display: flex; gap: 14px; min-height: 28px; margin-top: 6px; font-size: 16px; }
  .read b { color: var(--soft); }
  .legend { display: flex; flex-wrap: wrap; gap: 0 18px; }
  .legend button { display: flex; align-items: center; gap: 8px; min-height: 44px; padding: 0; border: 0; background: none; font-size: 16px; }
  .legend i { width: 14px; height: 14px; }
  .legend [aria-pressed='false'] { color: var(--soft); text-decoration: line-through; }
  .legend [aria-pressed='false'] i { opacity: 0.3; }
</style>
