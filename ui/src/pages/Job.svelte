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
  const [kind, label] = $derived(j ? jobState(j) : ['off', ''])
  const open = $derived(j && ['queued', 'running'].includes(j.status))

  const steps = $derived.by(() => {
    if (!j) return []
    if (j.status === 'rejected') return [{ t: 'Masuk', w: time(j.queued_at), s: 1 }, { t: 'Ditolak', w: 'Tidak ada VM yang dibuat', s: 3 }]
    const begun = j.started_at || j.completed_at
    const list = [
      { t: 'Masuk', at: j.queued_at },
      ...(admin ? [{ t: 'VM dibuat', at: v?.created_at, from: j.queued_at }] : []),
      { t: 'VM siap', at: v?.booted_at, from: admin ? v?.created_at : j.queued_at },
      { t: 'Berjalan', at: j.started_at, from: v?.booted_at },
    ].map((x) => ({ t: x.t, w: x.at ? time(x.at) : begun ? '-' : 'menunggu', d: x.at && x.from ? duration(x.from, x.at) + ' kemudian' : '', s: x.at || begun ? 1 : 0 }))
    if (open) {
      const at = list.findIndex((x) => !x.s)
      list[at < 0 ? list.length - 1 : at].s = 2
      if (j.status === 'running') list.at(-1).d = 'sudah ' + duration(j.started_at)
      list.push({ t: 'Selesai', w: 'VM langsung dihapus', s: 0 })
    } else list.push({ t: label, w: time(j.completed_at), d: j.started_at ? 'berjalan ' + duration(j.started_at, j.completed_at) : '', s: kind === 'bad' ? 3 : 1 })
    return list
  })
  const sub = $derived(!j ? '' : `${jobName(j)}. ` + (j.status === 'running' ? `Sudah berjalan ${duration(j.started_at)}${admin && j.host ? ' di ' + j.host : ''}.` : j.status === 'queued' ? `Masuk ${ago(j.queued_at)}.` : `${label} ${ago(j.completed_at ?? j.queued_at)}.`))
  const vmFail = $derived(d?.vms.findLast((x) => x.failure_reason)?.failure_reason)
</script>

{#if err?.status === 404}
  <NotFound title="Job tidak ditemukan" text="Job ini tidak ada{admin ? '' : ' atau bukan milik akun Anda'}." back={['#/jobs', 'Semua job']} />
{:else}
  <div class="body">
    <Head title={j?.repo ?? 'Job #' + id} {sub} back={['#/jobs', 'Semua job']}>
      {#if j && j.status !== 'rejected'}<a class="btn main" href={j.url} target="_blank" rel="noreferrer noopener"><Icon name="github" />Buka log di GitHub</a>{/if}
    </Head>
    {#if err}<p class="error" role="alert">{err.message}</p>{/if}
    {#if j}
      {#if j.reject_reason}
        <div class="note bad"><p><b>Job ini ditolak.</b> {cap(j.reject_reason)}.</p>{#if !admin}<a class="btn" href="#/labels">Lihat label yang bisa dipakai</a>{:else}<a class="btn" href={'#/tenants/' + j.installation_id}>Buka tenant</a>{/if}</div>
      {:else if vmFail}
        <div class="note bad"><p><b>VM berhenti lebih awal.</b> {cap(vmFail)}.</p></div>
      {:else if kind === 'bad'}
        <div class="note bad"><p><b>Job ini gagal.</b> Runner bekerja normal, tetapi salah satu langkah workflow berakhir dengan error. Log lengkapnya ada di GitHub.</p></div>
      {/if}
      <section><div class="sec"><h2>Perjalanan job</h2></div><Journey {steps} /></section>
      <div class="cols">
        <section>
          <div class="sec"><h2>Rincian</h2></div>
          <dl class="defs">
            <dt>Status</dt><dd><Status {kind} {label} /></dd>
            {#if admin}<dt>Tenant</dt><dd><a href={'#/tenants/' + j.installation_id}>{j.tenant}</a></dd>{/if}
            {#if j.workflow}<dt>Workflow</dt><dd>{j.workflow}</dd>{/if}
            {#if j.name}<dt>Job</dt><dd>{j.name}</dd>{/if}
            <dt>Masuk antrean</dt><dd>{clock(j.queued_at)}</dd>
            <dt>Nomor</dt><dd>#{j.id}</dd>
          </dl>
        </section>
        <section>
          <div class="sec"><h2>{admin ? 'VM' : 'Runner'}</h2></div>
          <dl class="defs">
            <dt>Label</dt><dd><code>{j.label}</code>{#if !admin}<br /><a href="#/labels">Lihat label lain</a>{/if}</dd>
            {#if j.vcpu}<dt>Ukuran</dt><dd>{size(j)}</dd>{/if}
            {#if j.timeout_minutes}<dt>Batas waktu</dt><dd>{j.timeout_minutes} menit</dd>{/if}
            {#if admin}
              {#each d.vms as x (x.id)}<dt>VM</dt><dd><code>{x.id}</code><br />di {x.host}{x.failure_reason ? ', berhenti: ' + x.failure_reason : ''}</dd>{/each}
            {/if}
          </dl>
        </section>
      </div>
      {#if j.status !== 'rejected'}<div class="note"><p>VM hanya dipakai untuk satu job. Setelah job selesai, VM beserta seluruh isinya dihapus.</p></div>{/if}
    {:else if !err}<p class="soft">Memuat…</p>{/if}
  </div>
{/if}
