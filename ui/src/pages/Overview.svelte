<script>
  import { get } from '../lib/api.js'
  import { ago, duration, gib } from '../lib/format.js'
  import { href } from '../lib/router.svelte.js'
  import Status from '../lib/Status.svelte'
  import SlotMap from '../lib/SlotMap.svelte'

  let { st } = $props()
  let o = $state(null)
  let hosts = $state([])
  let jobs = $state([])
  let tenants = $state([])
  let err = $state('')
  let at = $state(Date.now())

  async function load() {
    try {
      ;[o, hosts, jobs, tenants] = await Promise.all([get('/overview'), get('/hosts'), get('/jobs'), get('/tenants')])
      err = ''
      at = Date.now()
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    const t = setInterval(load, 10000)
    return () => clearInterval(t)
  })

  const sum = (m) => Object.values(m ?? {}).reduce((a, b) => a + b, 0)
  const active = $derived(hosts.filter((h) => h.status === 'active'))
  const down = $derived(hosts.filter((h) => h.status === 'unhealthy'))

  // Satu kalimat yang menjawab "armada baik-baik saja?" sebelum angka apa pun.
  const verdict = $derived.by(() => {
    if (!o) return null
    if (hosts.length === 0) return { tone: 'idle', text: 'Belum ada host.', sub: 'Tambahkan satu mesin ber-KVM supaya job bisa berjalan.' }
    if (active.length === 0) return { tone: 'bad', text: 'Tidak ada host yang aktif.', sub: `${o.pending_requests} job menunggu host.` }
    const base = `${o.used_vcpu} dari ${o.capacity_vcpu} vCPU terpakai, ${sum(o.vms_by_status)} VM berjalan, ${o.pending_requests} job menunggu.`
    if (down.length) return { tone: 'bad', text: `${down.length} host tidak merespons.`, sub: base }
    if (o.pending_requests > 0 && o.used_vcpu >= o.capacity_vcpu) return { tone: 'wait', text: 'Kapasitas penuh.', sub: base }
    return { tone: 'ok', text: 'Semua host sehat.', sub: base }
  })

  const live = $derived(jobs.filter((j) => ['running', 'queued', 'booting', 'provisioning'].includes(j.status)).slice(0, 8))

  const todo = $derived.by(() => {
    const l = []
    if (!st.github_configured) l.push({ to: '/settings/github', text: 'GitHub App belum terhubung.', do: 'Hubungkan sekarang', tone: 'bad' })
    for (const h of down) l.push({ to: '/hosts/' + h.id, text: `${h.name} tidak mengirim heartbeat sejak ${ago(h.last_heartbeat)}.`, do: 'Lihat host', tone: 'bad' })
    for (const t of tenants) {
      const hit = [['job', t.jobs_today, t.max_jobs], ['menit', t.minutes_today, t.max_minutes], ['VM paralel', t.active_vms, t.max_parallel]].find(([, u, m]) => m && u / m >= 0.9)
      if (hit && !t.suspended) l.push({ to: '/tenants/' + t.installation_id, text: `${t.login} hampir mencapai batas ${hit[0]} harian (${Math.round(hit[1])} dari ${hit[2]}).`, do: 'Atur kuota', tone: 'wait' })
      if (t.suspended) l.push({ to: '/tenants/' + t.installation_id, text: `${t.login} sedang ditangguhkan.`, do: 'Buka tenant', tone: 'idle' })
    }
    if (st.update?.available) l.push({ to: '/settings/updates', text: `Versi ${st.update.latest?.version} tersedia (sekarang ${st.update.current}).`, do: 'Lihat catatan rilis', tone: 'idle' })
    return l
  })

  const day = $derived.by(() => {
    const m = o?.jobs_by_status24h ?? {}
    const order = [['completed', 'selesai', 'var(--cobalt)'], ['running', 'berjalan', 'color-mix(in srgb, var(--cobalt) 45%, var(--sheet))'], ['queued', 'antre', 'var(--amber)'], ['failed', 'gagal', 'var(--red)'], ['rejected', 'ditolak', 'var(--rule-strong)']]
    return order.map(([k, label, color]) => ({ k, label, color, n: m[k] ?? 0 })).filter((x) => x.n > 0)
  })
  const dayTotal = $derived(day.reduce((a, b) => a + b.n, 0))
</script>

<div class="page">
  <div class="pagehead">
    <div class="verdict">
      {#if verdict}
        <h1><Status status={verdict.tone === 'ok' ? 'active' : verdict.tone === 'bad' ? 'failed' : verdict.tone === 'wait' ? 'queued' : 'idle'} bare />{verdict.text}</h1>
        <p class="soft">{verdict.sub}</p>
      {:else}
        <h1 class="soft">Memuat…</h1>
      {/if}
    </div>
    <a class="btn primary" href={href('/hosts', { add: 1 })}>Tambah host</a>
  </div>
  {#if err}<p class="error" role="alert">Data tidak bisa dimuat: {err}. Mencoba lagi otomatis.</p>{/if}

  <section aria-labelledby="h-hosts">
    <div class="sec"><h2 id="h-hosts">Kapasitas host</h2><a href="#/hosts">Kelola host</a></div>
    {#if hosts.length === 0 && o}
      <p class="empty">Belum ada host. Buka <a href={href('/hosts', { add: 1 })}>Tambah host</a> untuk mendapat satu perintah pemasangan.</p>
    {:else}
      <div class="rows">
        {#each hosts as h (h.id)}
          <a class="row host" href={'#/hosts/' + h.id}>
            <span class="name"><b>{h.name}</b><Status status={h.status} /></span>
            <SlotMap total={h.vcpu} used={h.used_vcpu} state={h.status} />
            <span class="num">{h.used_vcpu} dari {h.vcpu} vCPU<small class="soft">{h.active_vms} VM, {gib(h.memory_mib)} GiB</small></span>
          </a>
        {/each}
      </div>
    {/if}
  </section>

  {#if dayTotal > 0}
    <section aria-labelledby="h-day">
      <div class="sec"><h2 id="h-day">Job 24 jam terakhir</h2><a href="#/jobs">Semua job</a></div>
      <div class="bar" role="img" aria-label={day.map((d) => `${d.n} ${d.label}`).join(', ')}>
        {#each day as d}<span style:flex={d.n} style:background={d.color} title="{d.n} {d.label}"></span>{/each}
      </div>
      <p class="legend">
        {#each day as d}<a href={href('/jobs', { status: d.k })}><i style:background={d.color}></i>{d.n} {d.label}</a>{/each}
      </p>
      <p class="hint">Boot rata-rata {o.avg_boot_sec1h ? o.avg_boot_sec1h.toFixed(1).replace('.', ',') + ' detik' : 'belum ada data'} dalam sejam terakhir. {o.failed_vms1h ? `${o.failed_vms1h} VM gagal dalam sejam terakhir.` : 'Tidak ada VM gagal dalam sejam terakhir.'}</p>
    </section>
  {/if}

  <div class="two">
    <section aria-labelledby="h-live">
      <div class="sec"><h2 id="h-live">Berjalan dan antre</h2><a href={href('/jobs', { status: 'running' })}>Lihat job</a></div>
      {#if live.length === 0}
        <p class="empty">Tidak ada job aktif. Job baru muncul di sini begitu workflow memakai <code>runs-on: sky-runner-medium</code>.</p>
      {:else}
        <div class="rows">
          {#each live as j (j.id)}
            <a class="row job" href={'#/jobs/' + j.id}>
              <span><span class="mono">#{j.id}</span> {j.repo}<small class="soft">{j.label}{j.host ? ' di ' + j.host : ''}</small></span>
              <span class="right"><Status status={j.status} /><small class="soft">{j.status === 'queued' ? ago(j.queued_at) : duration(j.started_at)}</small></span>
            </a>
          {/each}
        </div>
      {/if}
    </section>

    <section aria-labelledby="h-todo">
      <div class="sec"><h2 id="h-todo">Perlu ditangani</h2></div>
      {#if todo.length === 0}
        <p class="empty">Tidak ada yang perlu ditangani.</p>
      {:else}
        <div class="rows">
          {#each todo as t}
            <a class="row todo" href={'#' + t.to}><Status status={t.tone === 'bad' ? 'failed' : t.tone === 'wait' ? 'queued' : 'idle'} bare /><span>{t.text}<small class="soft">{t.do}</small></span></a>
          {/each}
        </div>
      {/if}
    </section>
  </div>
  <p class="hint stamp">Diperbarui {ago(new Date(at))}, otomatis tiap 10 detik.</p>
</div>

<style>
  .verdict h1 { display: flex; align-items: center; gap: 14px; font-size: 36px; font-stretch: 118%; }
  .verdict h1 :global(.st i) { width: 16px; height: 16px; border-width: 3px; }
  .verdict p { margin-top: 6px; font-size: 15px; }
  section { margin-bottom: 44px; }
  .sec { display: flex; justify-content: space-between; align-items: baseline; margin-bottom: 10px; }
  .sec h2 { font-size: 17px; font-stretch: 108%; }
  .sec a { font-size: 13px; color: var(--soft); }
  small { display: block; font-size: 13px; }
  .host { grid-template-columns: 200px 1fr 150px; }
  .name { display: grid; gap: 2px; }
  .num { text-align: right; }
  .bar { display: flex; height: 22px; gap: 2px; border: 1px solid var(--ink); padding: 2px; }
  .bar span { min-width: 3px; }
  .legend { display: flex; gap: 6px 22px; flex-wrap: wrap; margin: 10px 0 8px; }
  .legend a { display: inline-flex; align-items: center; gap: 7px; text-decoration: none; }
  .legend i { width: 10px; height: 10px; }
  .two { display: grid; grid-template-columns: 3fr 2fr; gap: 40px; }
  .job { grid-template-columns: 1fr auto; }
  .right { text-align: right; display: grid; justify-items: end; }
  .todo { grid-template-columns: auto 1fr; align-items: start; }
  .todo :global(.st) { margin-top: 5px; }
  .stamp { margin-top: -12px; }
  @media (max-width: 860px) { .two { grid-template-columns: 1fr; gap: 0; } }
  @media (max-width: 720px) {
    .verdict h1 { font-size: 26px; }
    .host { grid-template-columns: 1fr auto; gap: 8px 12px; }
    .host :global(.map) { grid-column: 1 / -1; grid-row: 2; }
  }
</style>
