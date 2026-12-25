<script>
  // Rincian satu job, dipakai kedua workspace. admin: tampilkan tenant, host, dan VM.
  import { live } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import { ago, cap, clock, duration, jobName, jobState, size, time } from '../lib/format.js'
  import Head from '../lib/Head.svelte'
  import Icon from '../lib/Icon.svelte'
  import Journey from '../lib/Journey.svelte'
  import NotFound from '../lib/NotFound.svelte'
  import Status from '../lib/Status.svelte'
  import { platformName } from '../lib/platform.js'
  import { tr, trs } from '../lib/i18n.js'

  let { id, admin = false } = $props()
  let d = $state(null)
  let err = $state(null)
  $effect(() => {
    const path = (admin ? '/jobs/' : '/me/jobs/') + encodeURIComponent(id)
    let alive = true
    d = err = null
    const load = () => get(path).then((r) => alive && ((d = r), (err = null)), (e) => alive && (err = e))
    load()
    const stop = live(['jobs', 'hosts'], load, 15000)
    return () => ((alive = false), stop())
  })
  const j = $derived(d?.job)
  const v = $derived(d?.vms.at(-1))
  const github = $derived(platformName(j?.provider) === 'GitHub')
  const [kind, label] = $derived(j ? jobState(j) : ['off', ''])
  const open = $derived(j && ['queued', 'running'].includes(j.status))

  const steps = $derived.by(() => {
    if (!j) return []
    if (j.status === 'rejected') return [{ t: tr('Diterima'), w: time(j.queued_at), s: 1 }, { t: tr('Ditolak'), w: tr('Tidak ada VM yang dibuat'), s: 3 }]
    const begun = j.started_at || j.completed_at
    const list = [
      { t: tr('Diterima'), at: j.queued_at },
      ...(admin ? [{ t: tr('VM dibuat'), at: v?.created_at, from: j.queued_at }] : []),
      { t: tr('VM siap'), at: v?.booted_at, from: admin ? v?.created_at : j.queued_at },
      { t: tr('Berjalan'), at: j.started_at, from: v?.booted_at },
    ].map((x) => ({ t: x.t, w: x.at ? time(x.at) : begun ? '-' : tr('menunggu'), d: x.at && x.from ? tr('{from} kemudian', { from: duration(x.from, x.at) }) : '', s: x.at || begun ? 1 : 0 }))
    if (open) {
      const at = list.findIndex((x) => !x.s)
      list[at < 0 ? list.length - 1 : at].s = 2
      if (j.status === 'running') list.at(-1).d = tr('sudah {started_at}', { started_at: duration(j.started_at) })
      list.push({ t: tr('Selesai'), w: tr('VM langsung dihapus'), s: 0 })
    } else list.push({ t: label, w: time(j.completed_at), d: j.started_at ? tr('berjalan {started_at}', { started_at: duration(j.started_at, j.completed_at) }) : '', s: kind === 'bad' ? 3 : 1 })
    return list
  })
  const sub = $derived(!j ? '' : `${jobName(j)}. ` + (j.status === 'running' ? admin && j.host ? tr('Sudah berjalan {started_at} di {host}.', { started_at: duration(j.started_at), host: j.host }) : tr('Sudah berjalan {started_at}.', { started_at: duration(j.started_at) }) : j.status === 'queued' ? tr('Diterima {queued_at}.', { queued_at: ago(j.queued_at) }) : `${label} ${ago(j.completed_at ?? j.queued_at)}.`))
  const vmFail = $derived(d?.vms.findLast((x) => x.failure_reason)?.failure_reason)
</script>

{#if err?.status === 404}
  <NotFound title={tr('Job tidak ditemukan')} text={admin ? tr('Job ini tidak ada.') : tr('Job ini tidak ada atau bukan milik akun Anda.')} back={['#/jobs', tr('Semua job')]} />
{:else}
  <div class="body">
    <Head title={j?.repo ?? tr('Job #{id}', { id })} {sub} back={['#/jobs', tr('Semua job')]}>
      {#if j && j.status !== 'rejected'}{#if j.url}<a class="btn" href={j.url} target="_blank" rel="noreferrer noopener">{#if github}<Icon name="github" />{/if}{tr('Buka di {platform}', { platform: platformName(j.provider) })}</a>{/if}{#if github && (!admin || !j.private)}<a class="btn main" href={'#/logs/' + j.id}>{tr('Lihat log')}</a>{/if}{/if}
    </Head>
    {#if err}<p class="error" role="alert">{err.message}</p>{/if}
    {#if j}
      {#if j.reject_reason}
        <div class="note bad"><p><b>{tr('Job ini ditolak.')}</b> {cap(trs(j.reject_reason))}.</p>{#if !admin}<a class="btn" href="#/labels">{tr('Lihat label yang bisa dipakai')}</a>{:else}<a class="btn" href={'#/tenants/' + j.installation_id}>{tr('Buka tenant')}</a>{/if}</div>
      {:else if vmFail}
        <div class="note bad"><p><b>{tr('VM berhenti lebih awal.')}</b> {cap(trs(vmFail))}.</p></div>
      {:else if kind === 'bad'}
        <div class="note bad"><p><b>{tr('Job ini gagal.')}</b> {tr('Runner bekerja normal, tetapi salah satu langkah workflow berakhir dengan error.')} {!github ? tr('Log bisa dibaca di {platform}.', { platform: platformName(j.provider) }) : admin && j.private ? tr('Isi log repo privat hanya bisa dibuka pemiliknya.') : tr('Baca log untuk melihat langkah mana.')}</p></div>
      {/if}
      <section><div class="sec"><h2>{tr('Perjalanan job')}</h2></div><Journey {steps} /></section>
      <div class="cols">
        <section>
          <div class="sec"><h2>{tr('Rincian')}</h2></div>
          <dl class="defs">
            <dt>{tr('Status')}</dt><dd><Status {kind} {label} /></dd>
            {#if admin}<dt>{tr('Tenant')}</dt><dd><a href={'#/tenants/' + j.installation_id}>{j.tenant}</a></dd>{/if}
            {#if j.workflow}<dt>{tr('Workflow')}</dt><dd>{j.workflow}</dd>{/if}
            {#if j.name}<dt>{tr('Job')}</dt><dd>{j.name}</dd>{/if}
            <dt>{tr('Masuk antrean')}</dt><dd>{clock(j.queued_at)}</dd>
            <dt>{tr('Nomor')}</dt><dd>#{j.id}</dd>
          </dl>
        </section>
        <section>
          <div class="sec"><h2>{admin ? tr('VM') : tr('Runner')}</h2></div>
          <dl class="defs">
            <dt>{tr('Label')}</dt><dd><code>{j.label}</code>{#if !admin}<br /><a href="#/labels">{tr('Lihat label lain')}</a>{/if}</dd>
            {#if j.vcpu}<dt>{tr('Ukuran')}</dt><dd>{size(j)}</dd>{/if}
            {#if j.timeout_minutes}<dt>{tr('Batas waktu')}</dt><dd>{tr('{timeout_minutes} menit', { timeout_minutes: j.timeout_minutes })}</dd>{/if}
            {#if admin}
              {#each d.vms as x (x.id)}<dt>{tr('VM')}</dt><dd><code>{x.id}</code><br />{x.failure_reason ? tr('di {host}, berhenti: {failure_reason}', { host: x.host, failure_reason: trs(x.failure_reason) }) : tr('di {host}', { host: x.host })}</dd>{/each}
            {/if}
          </dl>
        </section>
      </div>
      {#if j.status !== 'rejected'}<div class="note"><p>{tr('VM hanya dipakai untuk satu job. Setelah job selesai, VM beserta seluruh isinya dihapus.')}</p></div>{/if}
    {:else if !err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
  </div>
{/if}
