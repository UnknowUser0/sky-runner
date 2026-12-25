<script>
  import { boardQs, paged } from '../../lib/paged.svelte.js'
  import { ago, duration, jobName, jobState, size } from '../../lib/format.js'
  import CopyBtn from '../../lib/CopyBtn.svelte'
  import DepBoard from '../../lib/DepBoard.svelte'
  import Head from '../../lib/Head.svelte'
  import Icon from '../../lib/Icon.svelte'
  import LiveCard from '../../lib/LiveCard.svelte'
  import Meter from '../../lib/Meter.svelte'
  import Status from '../../lib/Status.svelte'
  import Usage from '../../lib/Usage.svelte'
  import { get } from '../../lib/api.js'
  import { live } from '../../lib/live.js'
  import { flow } from '../../lib/motion.js'
  import { usable } from '../../lib/state.js'
  import { isForge, linkable, logins, platformName } from '../../lib/platform.js'
  import { date, tr, trh } from '../../lib/i18n.js'

  let { st, me, labels, state: now } = $props()
  const last = paged(() => '/me/jobs', ['jobs'])
  const active = paged(() => '/me/running' + boardQs('repo'), ['jobs'])
  const err = $derived(last.err || active.err)
  // Langkah persiapan: 0 kaitkan akun, 1 pilih repo, 2 siap.
  const mine = $derived(logins(me.user))
  const step = $derived(!Object.keys(mine).length ? 0 : !usable(me).length ? 1 : 2)
  const gitlab = $derived(me.installations.some((t) => t.provider === 'gitlab'))
  let sandboxes = $state(null)
  const loadBoxes = () => get('/me/sandboxes').then((r) => (sandboxes = r), () => {}) // tanpa ini beranda tetap berguna
  $effect(() => {
    loadBoxes()
    return live(['sandboxes', 'settings'], loadBoxes)
  })
  // Pemakaian harian dihitung per hari UTC; tampilkan jamnya menurut zona pengguna.
  const reset = date(Date.UTC(2026, 0, 1), { hour: '2-digit', minute: '2-digit', timeZoneName: 'short' })
</script>

{#if step < 2}
<div class="body">
    <Head title={now.title} sub={now.text} />
    <Usage {sandboxes} link />
    <ol class="steps">
      {#each [tr('Kaitkan akun'), tr('Pilih repo'), tr('Pilih label')] as t, i}
        <li class:done={i < step} class:on={i === step} aria-current={i === step ? 'step' : undefined}><span>{#if i < step}<Icon name="check" size={18} />{:else}{i + 1}{/if}</span>{t}</li>
      {/each}
    </ol>
    <section class="stack" style="max-width: 640px">
      {#if step === 0}
        <h2>{tr('Kaitkan akun Anda')}</h2>
        <p>{tr('Kami perlu tahu repo mana yang boleh Anda atur. Anda akan diminta menyetujuinya di sana. Platform lain bisa ditambahkan nanti.')}</p>
        {#if linkable(st).length}<div class="acts">{#each linkable(st) as p}<a class="btn main" href="/auth/{p}/start"><Icon name={p} />{tr('Kaitkan {name}', { name: platformName(p) })}</a>{/each}</div>
        {:else}<div class="note warn"><p>{@html trh('<b>Belum bisa dikaitkan.</b> Admin belum menghubungkan satu platform pun. Hubungi admin Anda.')}</p></div>{/if}
      {/if}
      {#if step === 1}
        {#each me.installations.filter((t) => isForge(t.provider)) as t (t.installation_id)}
          <h2>{tr('Aktifkan repo {platform}', { platform: platformName(t.provider) })}</h2>
          <p>{tr('Pilih repo yang job-nya boleh berjalan di sini. Webhook dipasang otomatis.')}</p>
          <div class="acts"><a class="btn main" href={'#/repos/' + t.installation_id}>{tr('Pilih repo')}</a></div>
        {/each}
      {/if}
      {#if step === 1 && mine.github}
        <h2>{tr('Pasang GitHub App')}</h2>
        <p>{tr('Pilih akun atau organisasi, lalu repo yang ingin dijalankan di sini. Setelah selesai, kembali ke halaman ini.')}</p>
        {#if !me.install_url}<div class="note warn"><p>{@html trh('<b>Belum bisa dipasang.</b> Admin belum menghubungkan GitHub App. Hubungi admin Anda.')}</p></div>{/if}
        <div class="acts">{#if me.install_url}<a class="btn main" href={me.install_url} target="_blank" rel="noreferrer noopener">{tr('Pasang GitHub App')}</a>{/if}<a class="btn" href="/auth/github/start">{tr('Sudah dipasang, segarkan')}</a></div>
      {/if}
    </section>
</div>
{:else}
<div class="body">
    <Head title={now.title} sub={now.text}><a class="btn main" href="#/labels">{tr('Pilih label')}</a></Head>
    <Usage {me} {sandboxes} link />
    <div class="split">
      <LiveCard d={active.d} by="repo" empty={active.d ? tr('Tidak ada job yang berjalan.') : tr('Memuat…')} />
      <section use:flow>
        <div class="sec"><h2>{tr('Job terbaru')}</h2><a href="#/jobs">{tr('Lihat semua job')}</a></div>
        {#if err}<p class="error" role="alert">{err}</p>{/if}
        {#each last.d?.jobs.slice(0, 6) ?? [] as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr" style="--cols: minmax(0, 1fr) auto" href={'#/jobs/' + j.id}><span><b>{j.repo}</b><small>{jobName(j)}, {ago(j.queued_at)}</small></span><Status {kind} label={kind === 'run' ? duration(j.started_at) : label} /></a>
        {:else}{#if last.d}<p class="soft">{tr('Belum ada job. Tulis salah satu label di workflow Anda, lalu push. Job pertama muncul di sini.')}</p>{/if}{/each}
      </section>
    </div>
    {#if active.d?.all}<DepBoard d={active.d} by="repo" link={(r) => '#/jobs/' + r.job_id} />{/if}
      <section>
        <div class="sec"><h2>{tr('Label yang bisa dipakai')}</h2><a href="#/labels">{tr('Lihat rinciannya')}</a></div>
        {#each labels as l (l.name)}
          <div class="tr" style="--cols: minmax(0, 1fr) auto"><span><code style="font-size: 17px">{l.name}</code><small>{size(l)}</small></span><CopyBtn value={l.name} label={tr('Salin {name}', { name: l.name })} /></div>
        {/each}
        <p class="soft" style="margin-top: 14px">{@html gitlab ? trh('Tulis di baris <code>runs-on</code>, atau <code>tags</code> di GitLab.') : trh('Tulis di baris <code>runs-on</code> pada workflow Anda.')}</p>
      </section>
    <section style="--cols: minmax(120px, 170px) repeat(3, minmax(110px, 1fr))">
      <div class="sec"><h2>{tr('Pemakaian hari ini')}</h2><span class="soft">{tr('Mulai dari nol lagi pukul {reset}', { reset })}</span></div>
      {#each me.installations as t (t.installation_id)}
        <a class="tr use" href={'#/repos/' + t.installation_id}>
          <span><b>{t.login}</b><small>{platformName(t.provider)}, {t.suspended ? tr('Ditangguhkan') : t.type === 'Organization' ? tr('Organisasi') : tr('Pribadi')}</small></span>
          <Meter label={tr('VM bersamaan')} used={t.active_vms} max={t.max_parallel} />
          <Meter label={tr('Job')} used={t.jobs_today} max={t.max_jobs} />
          <Meter label={tr('Menit VM')} used={Math.round(t.minutes_today)} max={t.max_minutes} />
        </a>
      {/each}
    </section>
</div>
{/if}

<style>
  .steps { display: flex; flex-wrap: wrap; gap: 14px 32px; }
  .steps li { display: flex; align-items: center; gap: 10px; font-weight: 600; color: var(--soft); }
  .steps span { width: 34px; height: 34px; display: grid; place-items: center; border: 2px solid var(--edge); border-radius: 50%; }
  .steps .on, .steps .done { color: var(--ink); }
  .steps .on span { background: var(--sun); border-color: var(--sun); color: #17150f; }
  .steps .done span { background: var(--btn); border-color: var(--btn); color: var(--btn-t); }
  .use { padding: 16px 0; }
  @container main (max-width: 760px) { .use { grid-template-columns: minmax(0, 1fr); gap: 12px; } }
</style>
