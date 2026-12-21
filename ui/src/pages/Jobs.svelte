<script>
  import { live } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import { ago, duration, clock } from '../lib/format.js'
  import { route, go, href, replaceQuery } from '../lib/router.svelte.js'
  import Status from '../lib/Status.svelte'
  import Drawer from '../lib/Drawer.svelte'

  let jobs = $state([])
  let loaded = $state(false)
  let err = $state('')

  async function load() {
    try {
      jobs = await get('/jobs')
      err = ''
    } catch (e) {
      err = e.message
    }
    loaded = true
  }
  $effect(() => {
    load()
    return live(['jobs'], load, 30000)
  })

  const filters = [
    ['', 'Semua', () => true],
    ['running', 'Berjalan', (j) => ['running', 'booting', 'provisioning'].includes(j.status)],
    ['queued', 'Antre', (j) => j.status === 'queued'],
    ['completed', 'Selesai', (j) => j.status === 'completed' && j.conclusion !== 'failure'],
    ['failed', 'Gagal', (j) => j.status === 'failed' || j.conclusion === 'failure'],
    ['rejected', 'Ditolak', (j) => j.status === 'rejected'],
  ]
  const status = $derived(route.q.status ?? '')
  const text = $derived(route.q.q ?? '')
  const test = $derived(filters.find((f) => f[0] === status)?.[2] ?? filters[0][2])
  const shown = $derived(jobs.filter((j) => test(j) && `${j.id} ${j.repo} ${j.label} ${j.host}`.toLowerCase().includes(text.toLowerCase())))

  // Detail satu job, dimuat saat route /jobs/:id.
  let detail = $state(null)
  let derr = $state('')
  $effect(() => {
    const id = route.seg[1]
    detail = null
    derr = ''
    if (id) get('/jobs/' + id).then((r) => (detail = r), (e) => (derr = e.message))
  })
  const step = (a, b) => (a && b ? ((new Date(b) - new Date(a)) / 1000).toFixed(1).replace('.', ',') + ' dtk' : '')
</script>

<div class="page">
  <div class="pagehead">
    <div><h1>Job</h1><p class="soft">100 job terbaru, diperbarui tiap 10 detik.</p></div>
    <input class="input" style="width:240px" type="search" value={text} oninput={(e) => replaceQuery({ q: e.currentTarget.value })} placeholder="Cari repo, label, atau host" aria-label="Cari job" />
  </div>
  <div class="chips" role="group" aria-label="Filter status" style="margin-bottom:18px">
    {#each filters as [key, label, fn]}
      <a class="chip" class:on={status === key} href={href('/jobs', { status: key, q: text })} aria-pressed={status === key}>{label} <span class="soft">{jobs.filter(fn).length}</span></a>
    {/each}
  </div>
  {#if err}<p class="error" role="alert">{err}</p>{/if}

  {#if loaded && shown.length === 0}
    <p class="empty">{jobs.length ? 'Tidak ada job yang cocok dengan filter ini.' : 'Belum ada job. Pasang GitHub App di repo, lalu jalankan workflow dengan runs-on: sky-runner-medium.'}</p>
  {:else}
    <div class="rows">
      <div class="row head jobrow"><span>Job</span><span>Status</span><span>Host</span><span class="r">Durasi</span><span class="r">Masuk</span></div>
      {#each shown as j (j.id)}
        <a class="row jobrow" href={'#/jobs/' + j.id} aria-current={route.seg[1] === String(j.id) ? 'true' : undefined}>
          <span><span class="mono">#{j.id}</span> {j.repo}<small class="soft">{j.label}</small></span>
          <span>
            <Status status={j.conclusion === 'failure' ? 'failed' : j.status} />
            {#if j.reject_reason}<small class="soft">{j.reject_reason}</small>{/if}
          </span>
          <span class="soft">{j.host || '-'}</span>
          <span class="r soft">{duration(j.started_at, j.completed_at)}</span>
          <span class="r soft">{ago(j.queued_at)}</span>
        </a>
      {/each}
    </div>
  {/if}
</div>

{#if route.seg[1]}
  <Drawer title={'Job #' + route.seg[1]} sub={detail?.job.repo ?? ''} onclose={() => go('/jobs', route.q)}>
    {#if derr}
      <p class="error">{derr === 'tidak ditemukan' ? 'Job ini tidak ada. Mungkin sudah dihapus dari riwayat.' : derr}</p>
    {:else if detail}
      {@const j = detail.job}
      <section class="blk">
        <Status status={j.conclusion === 'failure' ? 'failed' : j.status} />
        {#if j.reject_reason}<p class="error">Ditolak: {j.reject_reason}.</p>{/if}
      </section>
      <dl class="defs">
        <dt>Repo</dt><dd>{j.repo}</dd>
        <dt>Label</dt><dd class="mono">{j.label}</dd>
        <dt>Masuk antrean</dt><dd>{clock(j.queued_at)} <span class="soft">({ago(j.queued_at)})</span></dd>
        <dt>Durasi</dt><dd>{duration(j.started_at, j.completed_at)}</dd>
        {#if j.host}<dt>Host</dt><dd><a href={'#/hosts'}>{j.host}</a></dd>{/if}
      </dl>
      <section>
        <h3>VM untuk job ini</h3>
        {#if detail.vms.length === 0}
          <p class="empty" style="padding-block:12px">Belum ada VM. Job menunggu host dengan kapasitas kosong.</p>
        {/if}
        {#each detail.vms as v (v.id)}
          <div class="vm">
            <p><span class="mono">{v.id}</span> di {v.host} <Status status={v.status} /></p>
            {#if v.failure_reason}<p class="error">Berhenti karena: {v.failure_reason}.</p>{/if}
            <ol class="tl">
              <li><span>Dibuat</span><time>{clock(v.created_at)}</time></li>
              {#if v.booted_at}<li><span>Booting selesai</span><time>{clock(v.booted_at)}</time><em>{step(v.created_at, v.booted_at)}</em></li>{/if}
              {#if v.started_at}<li><span>Runner mulai</span><time>{clock(v.started_at)}</time><em>{step(v.booted_at, v.started_at)}</em></li>{/if}
              {#if v.stopped_at}<li><span>Berhenti</span><time>{clock(v.stopped_at)}</time><em>{step(v.started_at, v.stopped_at)}</em></li>{/if}
            </ol>
          </div>
        {/each}
      </section>
    {:else}
      <p class="soft">Memuat…</p>
    {/if}
  </Drawer>
{/if}

<style>
  .jobrow { grid-template-columns: minmax(200px, 2.2fr) minmax(140px, 1.2fr) 1fr 80px 100px; }
  small { display: block; font-size: 13px; }
  .r { text-align: right; }
  a.row[aria-current='true'] { background: color-mix(in srgb, var(--cobalt) 9%, transparent); }
  .blk { display: grid; gap: 8px; }
  h3 { font-size: 15px; margin-bottom: 10px; }
  .vm { display: grid; gap: 10px; padding: 14px 0; border-top: 1px solid var(--rule); }
  .tl { list-style: none; margin: 0; padding: 0 0 0 14px; border-left: 2px solid var(--rule-strong); display: grid; gap: 10px; }
  .tl li { display: grid; grid-template-columns: 130px 1fr auto; gap: 10px; font-size: 13px; position: relative; }
  .tl li::before { content: ''; position: absolute; left: -20px; top: 6px; width: 8px; height: 8px; background: var(--cobalt); border-radius: 50%; }
  .tl time { color: var(--soft); }
  .tl em { font-style: normal; color: var(--ink); }
  @media (max-width: 720px) {
    .jobrow { grid-template-columns: 1fr auto; gap: 4px 12px; }
    .jobrow.head { display: none; }
    .jobrow > :nth-child(n + 3) { display: none; }
    .tl li { grid-template-columns: 1fr auto; }
    .tl time { grid-column: 1; }
  }
</style>
