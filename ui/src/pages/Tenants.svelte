<script>
  import { get, api } from '../lib/api.js'
  import { route, go } from '../lib/router.svelte.js'
  import Status from '../lib/Status.svelte'
  import Drawer from '../lib/Drawer.svelte'

  let tenants = $state([])
  let loaded = $state(false)
  let q = $state('')
  let err = $state('')

  async function load() {
    try {
      tenants = await get('/tenants')
      err = ''
    } catch (e) {
      err = e.message
    }
    loaded = true
  }
  $effect(() => {
    load()
    const t = setInterval(load, 15000)
    return () => clearInterval(t)
  })
  const shown = $derived(tenants.filter((t) => t.login.toLowerCase().includes(q.toLowerCase())))
  const current = $derived(route.seg[1] ? tenants.find((t) => String(t.installation_id) === route.seg[1]) : null)
  const pct = (a, b) => Math.min(100, b ? Math.round((a * 100) / b) : 0)
  const meters = (t) => [
    ['VM paralel', t.active_vms, t.max_parallel],
    ['Job hari ini', t.jobs_today, t.max_jobs],
    ['Menit hari ini', Math.round(t.minutes_today), t.max_minutes],
  ]

  let form = $state(null)
  let formErr = $state('')
  let saved = $state(false)
  $effect(() => {
    // Formulir diisi ulang hanya saat pindah tenant, bukan tiap polling.
    if (current && form?.installation_id !== current.installation_id) {
      form = { ...current }
      formErr = ''
      saved = false
    }
  })
  async function save(e) {
    e.preventDefault()
    formErr = ''
    saved = false
    try {
      await api('PATCH', '/tenants/' + form.installation_id, {
        max_parallel: +form.max_parallel, max_jobs_per_day: +form.max_jobs, max_minutes_per_day: +form.max_minutes,
        max_job_timeout: +form.max_timeout, allow_fork_jobs: !!form.allow_fork_jobs, suspended: !!form.suspended,
      })
      saved = true
      await load()
    } catch (x) {
      formErr = x.message
    }
  }
</script>

<div class="page">
  <div class="pagehead">
    <div><h1>Tenant</h1><p class="soft">Setiap akun atau organisasi yang memasang GitHub App. Kuota dihitung per hari (UTC).</p></div>
    <input class="input" style="width:220px" type="search" bind:value={q} placeholder="Cari tenant" aria-label="Cari tenant" />
  </div>
  {#if err}<p class="error" role="alert">{err}</p>{/if}

  {#if loaded && shown.length === 0}
    <p class="empty">{tenants.length ? `Tidak ada tenant bernama “${q}”.` : 'Belum ada tenant. Tenant muncul otomatis saat sebuah akun memasang GitHub App dan menjalankan job pertamanya.'}</p>
  {:else}
    <div class="rows">
      <div class="row head trow"><span>Tenant</span><span>Pemakaian hari ini</span><span class="r">Status</span></div>
      {#each shown as t (t.installation_id)}
        <a class="row trow" href={'#/tenants/' + t.installation_id} aria-current={route.seg[1] === String(t.installation_id) ? 'true' : undefined}>
          <span><b>{t.login}</b><small class="soft">{t.type === 'Organization' ? 'organisasi' : 'pribadi'}</small></span>
          <span class="ms">
            {#each meters(t) as [label, u, m]}
              <span class="m" title="{label}: {u} dari {m}"><small class="soft">{label} {u}/{m}</small><span class="bar"><i style:width={pct(u, m) + '%'} class:hot={pct(u, m) >= 90}></i></span></span>
            {/each}
          </span>
          <span class="r">{#if t.suspended}<Status status="rejected" label="ditangguhkan" />{:else}<Status status="active" label="aktif" />{/if}</span>
        </a>
      {/each}
    </div>
  {/if}
</div>

{#if route.seg[1] && loaded}
  {#if current && form}
    <Drawer title={current.login} sub={`installation ${current.installation_id}`} onclose={() => go('/tenants')}>
      <section class="ms big">
        {#each meters(current) as [label, u, m]}
          <div class="m"><span class="line"><span>{label}</span><span>{u} dari {m}</span></span><span class="bar"><i style:width={pct(u, m) + '%'} class:hot={pct(u, m) >= 90}></i></span></div>
        {/each}
      </section>
      <form onsubmit={save} class="form">
        <h3>Kuota</h3>
        <label class="field">VM paralel maksimum<input class="input" type="number" min="1" bind:value={form.max_parallel} required /></label>
        <label class="field">Job per hari<input class="input" type="number" min="1" bind:value={form.max_jobs} required /></label>
        <label class="field">Menit per hari<input class="input" type="number" min="1" bind:value={form.max_minutes} required /></label>
        <label class="field">Batas waktu satu job (menit)<input class="input" type="number" min="1" bind:value={form.max_timeout} required /></label>
        <label class="check"><input type="checkbox" bind:checked={form.allow_fork_jobs} /><span>Izinkan job dari fork<span class="hint" style="display:block">Berisiko untuk repo publik: kode orang asing berjalan di VM.</span></span></label>
        <label class="check"><input type="checkbox" bind:checked={form.suspended} /><span>Tangguhkan tenant<span class="hint" style="display:block">Tidak ada job baru yang diterima. VM yang berjalan dibiarkan selesai.</span></span></label>
        {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
        {#if saved}<p role="status">Kuota disimpan.</p>{/if}
        <button class="btn primary" style="justify-self:start">Simpan kuota</button>
      </form>
    </Drawer>
  {:else if !current}
    <Drawer title="Tenant tidak ditemukan" onclose={() => go('/tenants')}><p>Tidak ada tenant dengan ID <code>{route.seg[1]}</code>.</p></Drawer>
  {/if}
{/if}

<style>
  .trow { grid-template-columns: minmax(140px, 1fr) 3fr 120px; }
  small { display: block; font-size: 13px; }
  .r { text-align: right; justify-self: end; }
  a.row[aria-current='true'] { background: color-mix(in srgb, var(--cobalt) 9%, transparent); }
  .ms { display: grid; grid-template-columns: repeat(3, 1fr); gap: 16px; }
  .ms.big { grid-template-columns: 1fr; gap: 14px; }
  .m { display: grid; gap: 5px; }
  .line { display: flex; justify-content: space-between; }
  .bar { display: block; height: 6px; background: var(--rule); }
  .bar i { display: block; height: 100%; background: var(--cobalt); }
  .bar i.hot { background: var(--red); }
  .form { display: grid; gap: 16px; }
  h3 { font-size: 15px; }
  @media (max-width: 720px) {
    .trow { grid-template-columns: 1fr auto; gap: 8px 12px; }
    .trow.head { display: none; }
    .trow .ms { grid-column: 1 / -1; grid-row: 2; grid-template-columns: 1fr; gap: 8px; }
  }
</style>
