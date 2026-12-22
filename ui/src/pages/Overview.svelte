<script>
  import { live as watch } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import { ago, duration, jobState, time } from '../lib/format.js'
  import { href } from '../lib/router.svelte.js'
  import { hostWeather } from '../lib/weather.js'
  import Hero from '../lib/Hero.svelte'
  import Icon from '../lib/Icon.svelte'
  import Status from '../lib/Status.svelte'
  import Weather from '../lib/Weather.svelte'
  import Chart from '../lib/Chart.svelte'

  let { st, fleet, weather } = $props()
  let jobs = $state([])
  let tenants = $state([])
  let err = $state('')

  async function load() {
    try {
      ;[jobs, tenants] = await Promise.all([get('/jobs'), get('/tenants')])
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return watch(['jobs', 'tenants'], load, 30000)
  })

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
  const dec = (n) => n.toFixed(1).replace('.', ',')
  const kpis = $derived(stats && [
    ['Job', stats.totals.jobs], ['Berhasil', rate === null ? '-' : rate + '%'], ['Ditolak', stats.totals.rejected],
    ['Waktu VM', stats.totals.minutes >= 120 ? Math.round(stats.totals.minutes / 60) + ' jam' : Math.round(stats.totals.minutes) + ' mnt'],
    ['Boot rata-rata', stats.totals.avg_boot_sec ? dec(stats.totals.avg_boot_sec) + ' dtk' : '-'], ['Tunggu VM', stats.totals.avg_wait_sec ? dec(stats.totals.avg_wait_sec) + ' dtk' : '-'],
  ])

  const hosts = $derived((fleet.hosts ?? []).filter((h) => h.status !== 'revoked'))
  const down = $derived(hosts.filter((h) => h.status === 'unhealthy'))
  const running = $derived(jobs.filter((j) => j.status === 'running'))
  const queued = $derived(jobs.filter((j) => j.status === 'queued'))

  // Bukit = vCPU terpakai 24 jam terakhir.
  const load24 = $derived(fleet.o?.load ?? [])
  const cap = $derived(hosts.filter((h) => h.status === 'active').reduce((n, h) => n + h.vcpu, 0))
  const peak = $derived(load24.reduce((a, p, i) => (p.vcpu > a.v ? { v: p.vcpu, x: (i / Math.max(1, load24.length - 1)) * 100, t: p.t } : a), { v: 0, x: 0 }))
  const ticks = $derived(load24.flatMap((p, i) => {
    const d = new Date(p.t), prev = i && new Date(load24[i - 1].t)
    return prev && d.getHours() % 6 === 0 && prev.getHours() !== d.getHours() ? [{ x: (i / (load24.length - 1)) * 100, h: String(d.getHours()).padStart(2, '0') + '.00' }] : []
  }).filter((t) => t.x > 3 && t.x < 96))

  const later = $derived([
    ...tenants.flatMap((t) => {
      if (t.suspended) return [{ to: '/tenants/' + t.installation_id, text: `${t.login} sedang ditangguhkan`, act: 'Buka tenant' }]
      const hit = [['job', t.jobs_today, t.max_jobs], ['menit VM', t.minutes_today, t.max_minutes]].find(([, u, m]) => m && u / m >= 0.9)
      return hit ? [{ to: '/tenants/' + t.installation_id, text: `${t.login} memakai ${Math.round(hit[1])} dari ${hit[2]} ${hit[0]} hari ini`, act: 'Atur limit' }] : []
    }),
    ...(st.update?.available ? [{ to: '/settings/updates', text: `Versi ${st.update.latest?.version} tersedia`, act: 'Baca catatan' }] : []),
  ])
  const top = (l, k) => l.slice(0, 5).map((x) => [x[k], x.jobs])
</script>

{#if weather}
  <Hero {weather} load={load24} max={cap}>
    {#if peak.v}
      <span class="tag peak" style:left="clamp(80px, {peak.x}%, calc(100% - 200px))">Puncak {peak.v} vCPU</span>
      <span class="tag now">Sekarang {hosts.reduce((n, h) => n + h.used_vcpu, 0)}</span>
      <span class="sr">vCPU terpakai 24 jam terakhir. Puncak {peak.v} vCPU pukul {time(peak.t)}.</span>
    {/if}
    {#each ticks as t}<span class="tick" aria-hidden="true" style:left="{t.x}%">{t.h}</span>{/each}
  </Hero>
{/if}

{#snippet jobRow(j)}
  {@const [kind, label] = jobState(j)}
  <a class="tr" style="--cols: minmax(0, 1fr) auto" href={'#/jobs/' + j.id}>
    <span><b>{j.repo}</b><small>{j.label}{j.host ? ' di ' + j.host : ''}</small></span>
    <Status {kind} label={kind === 'run' ? duration(j.started_at) : label} />
  </a>
{/snippet}
{#snippet rank(title, rows)}
  <div>
    <b>{title}</b>
    {#each rows as [name, n]}
      <div class="rank"><span>{name}</span><span class="bar"><i style:width="{(n / rows[0][1]) * 100}%"></i></span><b>{n}</b></div>
    {:else}<p class="soft">Belum ada job pada rentang ini.</p>{/each}
  </div>
{/snippet}

<div class="body">
  {#if fleet.err || err}<div class="note bad" role="alert"><p><b>Data tidak bisa dimuat.</b> {fleet.err || err}. Mencoba lagi otomatis.</p></div>{/if}
  {#if !st.github_configured}
    <div class="note bad"><p><b>GitHub App belum terhubung.</b> Tanpa itu, sky-runner tidak menerima job apa pun.</p><a class="btn main" href="#/settings/github">Hubungkan GitHub</a></div>
  {/if}
  {#each down as h (h.id)}
    <div class="note bad"><p><b>{h.name} terputus sejak {time(h.last_heartbeat)}.</b> Periksa daya dan jaringannya, lalu cek layanan sky-agent.</p><a class="btn main" href={'#/hosts/' + h.id}>Periksa host</a></div>
  {/each}

  <div class="cols" style="--min: 380px">
    <section>
      <div class="sec"><h2>Sedang berjalan</h2>{#if running.length > 5}<a href={href('/jobs', { status: 'running' })}>Lihat {running.length} job</a>{:else}<a href="#/jobs">Semua job</a>{/if}</div>
      {#each running.slice(0, 5) as j (j.id)}{@render jobRow(j)}{:else}<p class="soft">Tidak ada job yang berjalan. Job muncul di sini begitu workflow memakai label sky-runner.</p>{/each}
    </section>
    <div class="stack" style="gap: 32px; align-content: start">
      <section>
        <div class="sec"><h2>Menunggu VM</h2></div>
        {#each queued.slice(0, 4) as j (j.id)}{@render jobRow(j)}{:else}<p class="soft">Tidak ada antrean.</p>{/each}
      </section>
      {#if later.length}
        <section>
          <div class="sec"><h2>Bisa menunggu</h2></div>
          {#each later as l}<div class="tr" style="--cols: minmax(0, 1fr) auto"><span>{l.text}</span><a href={'#' + l.to}><b>{l.act}</b></a></div>{/each}
        </section>
      {/if}
    </div>
  </div>

  <section>
    <div class="sec"><h2>Keadaan tiap host</h2><a class="btn" href={href('/hosts', { add: 1 })}><Icon name="plus" />Tambah host</a></div>
    <div class="hosts">
      {#each hosts as h (h.id)}
        {@const w = hostWeather(h)}
        <a href={'#/hosts/' + h.id}>
          <Weather kind={w.kind} width={84} />
          <span class="big" class:error={h.status === 'unhealthy'}>{w.text}</span>
          <b>{h.name}</b>
          <span class="soft">{h.status === 'unhealthy' ? 'Kabar terakhir ' + ago(h.last_heartbeat) : `${h.used_vcpu} dari ${h.vcpu} vCPU, ${h.active_vms} VM`}</span>
        </a>
      {:else}{#if fleet.hosts}<p class="soft">Belum ada host.</p>{/if}{/each}
    </div>
  </section>

  <section>
    <div class="sec">
      <h2>Aktivitas</h2>
      <div class="chips" role="group" aria-label="Rentang waktu">
        {#each [['24h', '24 jam'], ['7d', '7 hari'], ['30d', '30 hari']] as [k, label]}<button class="chip" aria-pressed={range === k} onclick={() => (range = k)}>{label}</button>{/each}
      </div>
    </div>
    {#if stats}
      <dl class="kpis">{#each kpis as [k, v]}<div><dt>{k}</dt><dd>{v}</dd></div>{/each}</dl>
      <div class="cols">
        <figure><figcaption><b>{{ 3600: 'Job per jam', 21600: 'Job per 6 jam', 86400: 'Job per hari' }[stats.step_sec]}</b></figcaption><Chart kind="jobs" data={stats.jobs} step={stats.step_sec} label="Grafik batang jumlah job menurut hasil: {stats.totals.jobs} job, {stats.totals.failed} gagal, {stats.totals.rejected} ditolak" /></figure>
        <figure><figcaption><b>Waktu boot VM</b></figcaption><Chart kind="boot" data={stats.vms} step={stats.step_sec} label="Grafik garis waktu boot, rata-rata {dec(stats.totals.avg_boot_sec)} detik" /></figure>
        {@render rank('Tenant tersibuk', top(stats.top_tenants, 'login'))}
        {@render rank('Repo tersibuk', top(stats.top_repos, 'repo'))}
      </div>
    {:else}<p class="soft">Memuat statistik…</p>{/if}
  </section>
</div>

<style>
  .tag { position: absolute; padding: 4px 14px; border-radius: 99px; background: var(--pill); font-size: 16px; font-weight: 600; white-space: nowrap; }
  .peak { top: 4px; transform: translateX(-50%); }
  .now { right: 16px; top: 52px; background: var(--btn); color: var(--btn-t); }
  .tick { position: absolute; bottom: 6px; transform: translateX(-50%); color: #fff; font-size: 16px; font-weight: 600; }
  .hosts { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 180px), 1fr)); gap: 28px; }
  .hosts a { display: grid; justify-items: start; align-content: start; text-decoration: none; }
  .hosts a:hover b { text-decoration: underline; }
  .hosts :global(svg) { margin-left: -6px; }
  .big { margin-top: 8px; font-size: 24px; font-weight: 700; letter-spacing: -0.02em; }
  .kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); gap: 20px; margin-bottom: 32px; padding: 22px 26px; border-radius: 24px; background: var(--fill); }
  .kpis dt { color: var(--soft); font-size: 16px; }
  .kpis dd { font-size: 27px; font-weight: 700; letter-spacing: -0.02em; }
  figcaption { margin-bottom: 10px; }
  .rank { display: grid; grid-template-columns: minmax(0, 1fr) 110px 48px; gap: 14px; align-items: center; min-height: 40px; overflow-wrap: anywhere; }
  .rank > b { text-align: right; }
  .bar { height: 12px; border-radius: 99px; background: var(--track); }
  .bar i { display: block; height: 100%; border-radius: 99px; background: var(--run); }
  @container main (max-width: 760px) { .peak { display: none; } .now { top: auto; bottom: 34px; } }
</style>
