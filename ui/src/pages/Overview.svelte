<script>
  import { get } from '../lib/api.js'
  import { ago } from '../lib/format.js'
  import { hhmm } from '../lib/clock.svelte.js'
  import { hostState } from '../lib/state.js'
  import { boardQs, paged } from '../lib/paged.svelte.js'
  import { href } from '../lib/router.svelte.js'
  import DepBoard from '../lib/DepBoard.svelte'
  import Head from '../lib/Head.svelte'
  import LiveCard from '../lib/LiveCard.svelte'
  import Mini from '../lib/Mini.svelte'
  import Tile from '../lib/Tile.svelte'
  import Icon from '../lib/Icon.svelte'
  import Num from '../lib/Num.svelte'
  import Chart from '../lib/Chart.svelte'
  import { tr, trh } from '../lib/i18n.js'

  let { st, fleet, state: now } = $props()
  const run = paged(() => '/running' + boardQs('owner'), ['jobs'])
  const alerts = paged(() => '/tenants/alerts', ['jobs', 'tenants'])
  const err = $derived(run.err || alerts.err)

  let range = $state('24h')
  let stats = $state(null)
  $effect(() => {
    const r = range // muat ulang saat rentang berganti, lalu tiap menit
    const run = () => get('/stats?range=' + r).then((s) => r === range && (stats = s), () => {})
    run()
    const t = setInterval(run, 60000)
    return () => clearInterval(t)
  })
  const rate = $derived(stats && stats.totals.jobs ? Math.round(((stats.totals.jobs - stats.totals.failed) * 100) / stats.totals.jobs) : null)
  const sec = (n) => tr('{n} dtk', { n: Math.round(n * 10) / 10 })
  // Warna selalu ditemani nama di legenda.
  const JOBS = [['succeeded', tr('Berhasil'), '--run'], ['failed', tr('Gagal'), '--bad'], ['rejected', tr('Ditolak'), '--mute'], ['other', tr('Belum selesai'), '--sun']].map(([key, name, c]) => ({ key, name, color: `var(${c})` }))
  const LOAD = [{ key: 'vcpu', name: tr('vCPU terpakai'), color: 'var(--run)' }]
  const BOOT = [{ key: 'boot_sec', name: tr('Boot rata-rata'), color: 'var(--run)' }]
  let at = $state(null) // waktu yang ditunjuk, sama untuk kedua grafik
  const kpis = $derived(stats && [
    [tr('Job'), stats.totals.jobs], [tr('Berhasil'), rate, (n) => Math.round(n) + '%'], [tr('Ditolak'), stats.totals.rejected],
    stats.totals.minutes >= 120 ? [tr('Waktu VM'), stats.totals.minutes / 60, (n) => tr('{n} jam', { n: Math.round(n) })] : [tr('Waktu VM'), stats.totals.minutes, (n) => tr('{n} mnt', { n: Math.round(n) })],
    [tr('Boot rata-rata'), stats.totals.avg_boot_sec || null, sec], [tr('Tunggu VM'), stats.totals.avg_wait_sec || null, sec],
  ])

  const f = $derived(fleet.o?.fleet)
  const waiting = $derived(fleet.o?.pending_requests ?? 0)
  const load24 = $derived(fleet.o?.load ?? [])
  const later = $derived([
    ...(alerts.d?.items ?? []).flatMap((t) => {
      if (t.suspended) return [{ to: '/tenants/' + t.installation_id, text: tr('{login} sedang ditangguhkan', { login: t.login }), act: tr('Buka tenant') }]
      const hit = [[t.jobs_today, t.max_jobs, 0], [t.minutes_today, t.max_minutes, 1]].find(([u, m]) => m && u / m >= 0.9)
      return hit ? [{ to: '/tenants/' + t.installation_id, text: hit[2] ? tr('{login} memakai {used} dari {max} menit VM hari ini', { login: t.login, used: Math.round(hit[0]), max: hit[1] }) : tr('{login} memakai {used} dari {max} job hari ini', { login: t.login, used: hit[0], max: hit[1] }), act: tr('Atur limit') }] : []
    }),
    ...(alerts.d?.total > alerts.d?.items.length ? [{ to: '/tenants', text: tr('{n} tenant lain mendekati kuota atau ditangguhkan', { n: alerts.d.total - alerts.d.items.length }), act: tr('Semua tenant') }] : []),
    ...(f?.stale ? [{ to: f.stale > 1 ? '/hosts' : '/hosts/' + f.first_stale.id, text: f.stale > 1 ? tr('{n} host memakai agent lama', { n: f.stale }) : tr('{name} memakai agent lama', { name: f.first_stale.name }), act: tr('Lihat host') }] : []),
    ...(st.update?.available ? [{ to: '/settings/updates', text: tr('Versi {v} tersedia', { v: st.update.latest?.version }), act: tr('Baca catatan') }] : []),
  ])
  const top = (l, k) => l.slice(0, 5).map((x) => [x[k], x.jobs])
</script>

{#snippet rank(title, rows)}
  <div>
    <b>{title}</b>
    {#each rows as [name, n]}
      <div class="rank"><span>{name}</span><span class="bar"><i style:width="{(n / rows[0][1]) * 100}%"></i></span><b>{n}</b></div>
    {:else}<p class="soft">{tr('Belum ada job pada rentang ini.')}</p>{/each}
  </div>
{/snippet}

<div class="body">
  {#if now}
    <Head title={now.title} sub={now.text}><a class="btn main" href={href('/hosts', { add: 1 })}><Icon name="plus" />{tr('Tambah host')}</a></Head>
  {:else if !fleet.err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
  {#if fleet.err || err}<div class="note bad" role="alert"><p><b>{tr('Data tidak bisa dimuat.')}</b> {fleet.err || err}. {tr('Mencoba lagi otomatis.')}</p></div>{/if}
  {#if !st.connected}<div class="note bad"><p>{@html trh('<b>Belum ada platform yang terhubung.</b> Hubungkan GitHub, GitLab, atau Gitea supaya job bisa masuk.')}</p><a class="btn sm" href="#/settings/apps">{tr('Buka Aplikasi')}</a></div>{/if}
  {#if f?.down}<div class="note bad"><p><b>{f.down > 1 ? tr('{n} host terputus.', { n: f.down }) : tr('{name} terputus.', { name: f.first_down.name })}</b> {tr('Kabar terakhir pukul {last_heartbeat}.', { last_heartbeat: hhmm(f.first_down.last_heartbeat) })} {tr('Periksa daya dan jaringannya, lalu cek layanan sky-agent.')}</p><a class="btn sm" href={f.down > 1 ? '#/hosts' : '#/hosts/' + f.first_down.id}>{tr('Periksa host')}</a></div>{/if}
  {#if now}
    <div class="tiles">
      <Tile label={tr('Job berjalan')} value={run.d?.all ?? null} note={waiting ? tr('{n} menunggu VM', { n: waiting }) : tr('Tidak ada antrean')} href="#/jobs?status=running" />
      <Tile label={tr('vCPU terpakai')} value={f.used_vcpu} of={tr('dari {vcpu}', { vcpu: f.vcpu })} part={f.vcpu ? f.used_vcpu / f.vcpu : 0} />
      <Tile label={tr('Host hidup')} value={f.up} of={tr('dari {n}', { n: f.total })} bad={!!f.down} note={f.down ? tr('{n} terputus', { n: f.down }) : tr('Semua tersambung')} href="#/hosts" />
      <Tile label={tr('Job berhasil')} value={rate} fmt={(n) => Math.round(n) + '%'} note={{ '24h': tr('24 jam terakhir'), '7d': tr('7 hari terakhir'), '30d': tr('30 hari terakhir') }[range]} />
    </div>
    <div class="split">
      <LiveCard d={run.d} by="owner" empty={run.d ? tr('Tidak ada job yang berjalan.') : tr('Memuat…')} />
      <section>
        <div class="sec"><h2>{tr('Host')}</h2><a href="#/hosts">{tr('Kelola')}</a></div>
        {#each f.top as h (h.id)}
          {@const s = hostState(h)}
          <a class="tr" style="--cols: 40px minmax(0, 1fr) auto" href={'#/hosts/' + h.id}>
            <Mini load={h.vcpu ? h.used_vcpu / h.vcpu : 0} off={s.kind === 'bad'} />
            <span><b>{h.name}</b><small>{s.kind === 'bad' ? `${s.text}, ${ago(h.last_heartbeat)}` : `${s.text}, ${tr('{n} VM', { n: h.active_vms })}`}</small></span>
            <span>{h.used_vcpu} / {h.vcpu}<span class="sr"> {tr('vCPU terpakai')}</span></span>
          </a>
        {:else}<p class="soft">{tr('Belum ada host. Tambahkan satu mesin Linux ber-KVM.')}</p>{/each}
        {#if f.total > f.top.length}<a class="tr" style="--cols: 1fr" href="#/hosts"><b>{tr('{n} host lainnya', { n: f.total - f.top.length })}</b></a>{/if}
        {#if f.total}<p class="hint cap">{tr('Angka di kanan adalah vCPU terpakai dan total.')}</p>{/if}
      </section>
    </div>
    {#if run.d?.all}<DepBoard d={run.d} link={(r) => '#/jobs/' + r.job_id} />{/if}
  {/if}
  {#if later.length}
    <section>
      <div class="sec"><h2>{tr('Bisa menunggu')}</h2></div>
      {#each later as l}<div class="tr" style="--cols: minmax(0, 1fr) auto"><span>{l.text}</span><a href={'#' + l.to}><b>{l.act}</b></a></div>{/each}
    </section>
  {/if}

  <section class="act">
    <div class="sec">
      <h2>{tr('Aktivitas')}</h2>
      <div class="chips" role="group" aria-label={tr('Rentang waktu')}>
        {#each [['24h', tr('24 jam')], ['7d', tr('7 hari')], ['30d', tr('30 hari')]] as [k, label]}<button class="chip" aria-pressed={range === k} onclick={() => (range = k)}>{label}</button>{/each}
      </div>
    </div>
    {#if stats}
      <dl class="kpis">{#each kpis as [k, v, fmt] (k)}<div><dt>{k}</dt><dd>{#if v === null}-{:else}<Num value={v} {fmt} />{/if}</dd></div>{/each}</dl>
    {:else}<p class="soft">{tr('Memuat statistik…')}</p>{/if}
  </section>
  {#if stats}
      <div class="cols" style="--min: 420px">
        <figure><figcaption><b>{{ 3600: tr('Job per jam'), 21600: tr('Job per 6 jam'), 86400: tr('Job per hari') }[stats.step_sec]}</b></figcaption><Chart series={JOBS} data={stats.jobs} step={stats.step_sec} bind:at label={tr('Grafik batang jumlah job menurut hasil: {jobs} job, {failed} gagal, {rejected} ditolak', { jobs: stats.totals.jobs, failed: stats.totals.failed, rejected: stats.totals.rejected })} /></figure>
        <figure><figcaption><b>{tr('Waktu boot VM')}</b></figcaption><Chart series={BOOT} line fmt={sec} data={stats.vms} step={stats.step_sec} bind:at label={tr('Grafik garis waktu boot, rata-rata {avg_boot_sec} detik', { avg_boot_sec: stats.totals.avg_boot_sec })} /></figure>
        {#if load24.length}<figure><figcaption><b>{tr('vCPU terpakai, 24 jam terakhir')}</b></figcaption><Chart series={LOAD} line data={load24} step={1800} label={tr('Grafik garis vCPU terpakai 24 jam terakhir, puncak {n} vCPU', { n: Math.max(...load24.map((p) => p.vcpu)) })} /></figure>{/if}
        {@render rank(tr('Tenant tersibuk'), top(stats.top_tenants, 'login'))}
        {@render rank(tr('Repo tersibuk'), top(stats.top_repos, 'repo'))}
      </div>
  {/if}
</div>

<style>
  .cap { margin-top: 12px; }
  .kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); gap: 20px; margin-top: 20px; }
  .kpis dt { color: var(--soft); font-size: 16px; }
  .kpis dd { font-size: 32px; font-weight: 800; letter-spacing: -0.03em; }
  figcaption { margin-bottom: 10px; }
  .rank { display: grid; border-top: 1px solid var(--line); grid-template-columns: minmax(0, 1fr) 110px 48px; gap: 14px; align-items: center; min-height: 40px; overflow-wrap: anywhere; }
  .rank > b { text-align: right; }
  .bar { height: 12px; background: var(--track); }
  .bar i { display: block; height: 100%; background: var(--run); }
</style>
