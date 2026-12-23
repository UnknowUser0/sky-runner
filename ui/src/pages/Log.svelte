<script>
  // Log satu job. Server yang menentukan siapa boleh melihat; di sini 404 berarti tidak ada atau tidak diizinkan.
  import { live } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import { duration, jobState } from '../lib/format.js'
  import { parseLog } from '../lib/log.js'
  import Head from '../lib/Head.svelte'
  import Icon from '../lib/Icon.svelte'
  import NotFound from '../lib/NotFound.svelte'
  import Status from '../lib/Status.svelte'
  import { tr } from '../lib/i18n.js'
  let { id } = $props()
  let d = $state.raw(null)
  let err = $state(null)
  let all = $state(false)
  $effect(() => {
    const path = '/logs/' + encodeURIComponent(id)
    let alive = true, done = false
    d = err = null
    all = false
    // Log lengkap tidak berubah lagi, jadi berhenti memuat ulang begitu sudah ada.
    const load = () => done || get(path).then((r) => alive && ((d = r), (done = r.ready), (err = null)), (e) => alive && (err = e))
    load()
    const stop = live(['jobs'], load, 10000)
    return () => ((alive = false), stop())
  })
  const j = $derived(d?.job)
  const [kind, label] = $derived(j ? jobState(j) : ['off', ''])
  const lines = $derived(d?.ready ? parseLog(d.log) : [])
  const MAX = 3000
  const from = $derived(all ? 0 : Math.max(0, lines.length - MAX))
  // Potongan 200 baris: browser melewati potongan di luar layar, jadi log panjang tetap ringan.
  const chunks = $derived(Array.from({ length: Math.ceil((lines.length - from) / 200) }, (_, i) => from + i * 200))
  function step(s) {
    if (s.status === 'in_progress') return ['run', tr('Berjalan')]
    if (s.status !== 'completed') return ['prep', tr('Menunggu')]
    return { success: ['ok', tr('Berhasil')], failure: ['bad', tr('Gagal')], timed_out: ['bad', tr('Lewat waktu')], cancelled: ['off', tr('Dibatalkan')], skipped: ['off', tr('Dilewati')] }[s.conclusion] ?? ['off', s.conclusion]
  }
</script>

{#if err?.status === 404}
  <NotFound title={tr('Log tidak tersedia')} text={tr('Job ini tidak ada, atau berasal dari repo privat yang bukan milik Anda.')} back={['#/jobs', tr('Lihat semua job')]} />
{:else}
  <div class="body">
    <Head title={j ? j.repo : tr('Log job #{id}', { id })} sub={j ? [j.workflow, j.name].filter(Boolean).join(', ') : ''}>
      {#if j}<a class="btn" href={j.url} target="_blank" rel="noreferrer noopener"><Icon name="github" />{tr('Buka di GitHub')}</a>{/if}
    </Head>
    {#if err}<p class="error" role="alert">{err.message}</p>{/if}
    {#if d}
      <div class="grid">
        <section>
          <div class="sec"><h2>{tr('Langkah')}</h2><Status {kind} {label} /></div>
          {#each d.steps as s (s.number)}
            {@const [k, t] = step(s)}
            <div class="tr" style="--cols: minmax(0, 1fr) auto; min-height: 48px"><span>{s.name}{#if s.started_at}<small>{duration(s.started_at, s.completed_at)}</small>{/if}</span><Status kind={k} label={t} /></div>
          {:else}<p class="soft">{tr('Langkah muncul setelah runner mengambil job ini.')}</p>{/each}
        </section>
        <section>
          <div class="sec"><h2>{tr('Log')}</h2>{#if d.ready && lines.length}<span class="soft">{tr('{n} baris', { n: lines.length })}</span>{/if}</div>
          {#if d.ready}
            {#if d.truncated || from}<p class="cutoff">{d.truncated ? tr('Log ini sangat panjang, jadi hanya 2 MB terakhir yang dimuat.') : ''} {from ? tr('{n} baris awal disembunyikan.', { n: from }) : ''} {#if from}<button class="btn sm" onclick={() => (all = true)}>{tr('Tampilkan semua')}</button>{/if}</p>{/if}
            {#if lines.length}
              <!-- svelte-ignore a11y_no_noninteractive_tabindex (area bergulir harus bisa dijangkau papan ketik) -->
              <div class="log" role="region" aria-label={tr('Isi log')} tabindex="0">
                {#each chunks as c (c)}<div class="chunk">{#each lines.slice(c, Math.min(c + 200, lines.length)) as l, i}<div class="l {l.k}"><span aria-hidden="true">{c + i + 1}</span><span>{l.k === 'error' ? tr('Error:') + ' ' : l.k === 'warning' ? tr('Peringatan:') + ' ' : l.k === 'cmd' ? '$ ' : ''}{l.t}</span></div>{/each}</div>{/each}
              </div>
            {:else}<p class="soft">{tr('Log job ini kosong.')}</p>{/if}
          {:else if j.status === 'rejected'}<p>{tr('Job ini ditolak sebelum berjalan, jadi tidak ada log.')}</p>
          {:else if ['queued', 'running'].includes(j.status)}<p>{tr('GitHub baru membuka isi log setelah job selesai. Langkah yang sedang berjalan diperbarui otomatis, dan log muncul di sini begitu siap.')}</p>
          {:else}<p>{tr('GitHub tidak menyimpan log untuk job ini. Log bisa sudah kedaluwarsa, atau baru saja selesai dan belum siap.')}</p>{/if}
        </section>
      </div>
    {:else if !err}<p class="soft">{tr('Mengambil log dari GitHub…')}</p>{/if}
  </div>
{/if}

<style>
  .grid { display: grid; grid-template-columns: minmax(260px, 360px) minmax(0, 1fr); gap: 40px 48px; align-items: start; }
  .cutoff { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 12px; }
  .log { max-height: calc(100vh - 190px); min-height: 320px; overflow: auto; padding: 14px 0; background: #17150f; color: #f6efdc; font: 500 14.5px/1.6 'IBM Plex Mono', monospace; }
  .log:focus-visible { outline-color: var(--edge); }
  .chunk { content-visibility: auto; contain-intrinsic-size: auto 4640px; }
  .l { display: grid; grid-template-columns: 64px minmax(0, 1fr); gap: 14px; padding-right: 16px; }
  .l > :first-child { color: #a89f86; text-align: right; user-select: none; }
  .l > :last-child { white-space: pre-wrap; overflow-wrap: anywhere; }
  .group { color: #ffc61a; margin-top: 8px; }
  .cmd { color: #ffffff; }
  .error { background: #5a1f16; color: #ffffff; }
  .warning { color: #ffd98a; }
  @container main (max-width: 900px) { .grid { grid-template-columns: minmax(0, 1fr); } }
  @container main (max-width: 760px) { .l { grid-template-columns: 38px minmax(0, 1fr); gap: 10px; } .log { max-height: 75vh; font-size: 14px; } }
</style>
