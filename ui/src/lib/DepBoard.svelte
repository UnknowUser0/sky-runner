<script>
  // Papan keberangkatan: runner yang hidup, terlama di atas, 10 baris per halaman. Pencarian, penyaring, dan halaman ada di alamat.
  // Semuanya dikerjakan server; d adalah jawabannya (LivePage). link(r): alamat rincian sebuah baris, atau null.
  import { since, toneOf } from './dial.js'
  import { clock, hhmm } from './clock.svelte.js'
  import { href, replaceQuery, route } from './router.svelte.js'
  import Pager from './Pager.svelte'
  import Search from './Search.svelte'
  import Select from './Select.svelte'
  import { num, tr } from './i18n.js'
  let { d, by = 'owner', link } = $props()
  const tone = $derived(toneOf(d.groups))
  const pick = $derived(route.q[by] ?? '')
  // Pilihan memuat kelompok terbanyak; yang dipilih lewat alamat tetap ada walau di luar itu.
  const options = $derived([{ value: '', label: by === 'repo' ? tr('Semua repo') : tr('Semua pemilik') }, ...d.groups.map((o) => ({ value: o.name, label: `${o.name} (${num(o.n)})` })), ...(pick && !d.groups.some((o) => o.name === pick) ? [{ value: pick, label: pick }] : [])])
  const rows = $derived(d.items.map((r) => ({ ...r, job: [r.workflow, r.name].filter(Boolean).join(', '), href: link(r) })))
  const query = (o) => ({ [by]: pick, q: route.q.q, ...o })
</script>

<section class="black dep" id="papan">
  <div class="ctl">
    <h2 aria-live="polite"><span class="sr">{tr('{count} runner', { n: d.total, count: num(d.total) })}</span>
      <span class="flap" aria-hidden="true">{#each [...num(d.total)] as c, i (`${num(d.total).length - i} ${c}`)}<span class:sep={!/\d/.test(c)}>{c}</span>{/each}</span>
      <span class="who" aria-hidden="true">{pick ? tr('runner {owner}', { owner: pick }) : tr('runner di papan')}</span></h2>
    <div class="filters">
      <Search value={route.q.q} width="100%" label={tr('Cari repo atau job')} onsearch={(q) => replaceQuery({ q, page: '' })} />
      <div class="pick"><Select value={pick} label={by === 'repo' ? tr('Repo') : tr('Pemilik')} onchange={(v) => replaceQuery({ [by]: v, page: '' })} {options} /></div>
    </div>
  </div>
  <div class="rows" class:tall={d.all > d.per_page} style="--cols: 64px minmax(150px, 1.2fr) minmax(130px, 1.3fr) 178px 116px">
    <div class="tr th"><span>{tr('Mulai')}</span><span>{tr('Repo')}</span><span>{tr('Job')}</span><span>{tr('Label')}</span><span class="time">{tr('Berjalan')}</span></div>
    {#each rows as r, i (r.job_id ?? `${r.owner} ${r.created_at} ${i}`)}
      <svelte:element this={r.href ? 'a' : 'div'} href={r.href} class="tr">
        <span class="at">{r.started_at ? hhmm(r.started_at) : ''}</span>
        <span class="repo"><i style:background={tone(r[by])} aria-hidden="true"></i><span class="cut" title={r.repo ?? r.owner}>{#if r.private}<b>{r.owner}</b>, {tr('repo privat')}{:else}<b>{r.repo}</b>{/if}</span></span>
        <span class="job cut" class:none={r.private} title={r.job}>{r.job}</span>
        <code class="opt cut" title={r.label}>{r.label ?? ''}</code>
        <span class="time">{r.started_at ? since(r.started_at, clock.t) : tr('menyiapkan')}</span>
      </svelte:element>
    {:else}<p class="soft none-hit">{tr('Tidak ada runner yang cocok.')}</p>{/each}
  </div>
  <Pager {d} label={tr('Halaman daftar runner')} link={(page) => href('/', query({ page }))} />
</section>

<style>
  .dep { padding: 30px var(--pad) 44px; scroll-margin-top: 72px; }
  .ctl { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 18px 32px; }
  h2 { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 8px 16px; }
  .who { overflow-wrap: anywhere; }
  .flap { display: flex; gap: 5px; font-size: 64px; line-height: 1; letter-spacing: 0; }
  .flap span { display: grid; place-items: center; width: 0.8em; height: 1.2em; background: linear-gradient(#4a4535 49%, #0c0b07 49% 51.5%, #38331f 51.5%); animation: flip 320ms cubic-bezier(0.2, 0.7, 0.2, 1); }
  .flap .sep { width: 0.26em; background: none; }
  @keyframes flip { from { transform: perspective(300px) rotateX(-85deg); } }
  .filters { flex: 0 1 540px; display: flex; gap: 12px; }
  .filters > :global(*) { flex: 1 1 0; min-width: 0; }
  .rows { margin-top: 22px; }
  .tall { min-height: 555px; } /* tinggi tetap saat disaring */
  .rows .tr { min-height: 52px; padding: 6px 0; }
  .rows .th { min-height: 0; border-color: #ffc61a; }
  .th + .tr { border-top: 0; }
  .at, .rows .tr:not(.th) .time { color: #ffc61a; font-weight: 700; }
  .time { text-align: right; white-space: nowrap; }
  .cut { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .repo { display: flex; align-items: center; gap: 12px; }
  .repo > :last-child { min-width: 0; }
  i { width: 16px; height: 16px; flex: none; border-radius: 50%; }
  .none-hit { padding: 24px 0; }
  @media (prefers-reduced-motion: reduce) { .flap span { animation: none; } }
  @container main (max-width: 1000px) {
    .rows { --cols: 60px minmax(0, 1.2fr) minmax(0, 1fr) 112px !important; }
    .opt, .th span:nth-child(4) { display: none; }
  }
  @container main (max-width: 760px) {
    .dep { padding: 24px 16px 36px; }
    .flap { font-size: 52px; }
    .filters { flex: 1 0 100%; flex-direction: column; }
    .filters > :global(*) { flex: none; }
    .tall { min-height: 0; }
    .rows .tr:not(.th) { grid-template-columns: 52px minmax(0, 1fr) auto; gap: 0 10px; min-height: 64px; }
    .job { order: 1; grid-column: 2 / -1; color: var(--soft); }
    .none { display: none; }
    .repo i { display: none; }
  }
</style>
