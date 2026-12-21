<script>
  import { live } from '../lib/live.js'
  import Select from '../lib/Select.svelte'
  const MODES = [{ value: 'inherit', label: 'Ikuti global' }, { value: 'custom', label: 'Atur sendiri' }, { value: 'off', label: 'Matikan' }]
  import { get, api } from '../lib/api.js'
  import { route, go } from '../lib/router.svelte.js'
  import Status from '../lib/Status.svelte'
  import Drawer from '../lib/Drawer.svelte'
  import { LIMITS, showLimit } from '../lib/limits.js'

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
    return live(['tenants', 'jobs'], load, 30000)
  })
  const shown = $derived(tenants.filter((t) => t.login.toLowerCase().includes(q.toLowerCase())))
  const current = $derived(route.seg[1] ? tenants.find((t) => String(t.installation_id) === route.seg[1]) : null)
  const pct = (a, b) => Math.min(100, b ? Math.round((a * 100) / b) : 0)
  const of = (u, m) => (m ? `${u} dari ${m}` : `${u}, tanpa batas`)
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
      form = { ...current, modes: Object.fromEntries(LIMITS.map(([k]) => {
        const o = current.overrides?.[k]
        return [k, { mode: !o ? 'inherit' : o.enabled ? 'custom' : 'off', value: o?.enabled ? o.value : current.limits[k].value }]
      })) }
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
        limits: Object.fromEntries(LIMITS.map(([k]) => [k, { mode: form.modes[k].mode, value: Number(form.modes[k].value) || 0 }])),
        allow_fork_jobs: !!form.allow_fork_jobs, suspended: !!form.suspended,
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
    <div><h1>Tenant</h1><p class="soft">Setiap akun atau organisasi yang memasang GitHub App. Pemakaian dan limit dihitung per hari (UTC).</p></div>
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
              <span class="m" title="{label}: {of(u, m)}"><small class="soft">{label} {u}/{m || '∞'}</small><span class="bar"><i style:width={pct(u, m) + '%'} class:hot={pct(u, m) >= 90}></i></span></span>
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
          <div class="m"><span class="line"><span>{label}</span><span>{of(u, m)}</span></span><span class="bar"><i style:width={pct(u, m) + '%'} class:hot={pct(u, m) >= 90}></i></span></div>
        {/each}
      </section>
      <form onsubmit={save} class="form">
        <h3>Limit</h3>
        <p class="hint" style="margin-top:-8px">“Ikuti global” memakai nilai di halaman <a href="#/limits">Limit</a>. “Matikan” membuat limit itu tanpa batas untuk tenant ini.</p>
        {#each LIMITS as [key, label, unit]}
          <div class="lrow">
            <span class="lname">{label}<span class="hint" style="display:block">Efektif: {showLimit(current.limits[key], unit)}</span></span>
            <Select bind:value={form.modes[key].mode} label="Mode {label}" options={MODES} />
            <input class="input" type="number" min="1" bind:value={form.modes[key].value} disabled={form.modes[key].mode !== 'custom'} required={form.modes[key].mode === 'custom'} aria-label="{label} ({unit})" />
          </div>
        {/each}
        <h3>Akses</h3>
        <p class="soft">{current.repo_mode === 'selected' ? `Hanya ${current.repo_count} repo yang dipilih pemilik akun yang boleh memakai runner.` : 'Semua repo di akun ini boleh memakai runner.'}</p>
        <label class="check"><input type="checkbox" bind:checked={form.allow_fork_jobs} /><span>Izinkan job dari fork<span class="hint" style="display:block">Berisiko untuk repo publik: kode orang asing berjalan di VM.</span></span></label>
        <label class="check"><input type="checkbox" bind:checked={form.suspended} /><span>Tangguhkan tenant<span class="hint" style="display:block">Tidak ada job baru yang diterima. VM yang berjalan dibiarkan selesai.</span></span></label>
        {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
        {#if saved}<p role="status">Tersimpan.</p>{/if}
        <button class="btn primary" style="justify-self:start">Simpan</button>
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
  .lrow { display: grid; grid-template-columns: 1fr 130px 90px; gap: 10px; align-items: center; }
  .lname { font-weight: 500; }
  @media (max-width: 720px) {
    .trow { grid-template-columns: 1fr auto; gap: 8px 12px; }
    .trow.head { display: none; }
    .trow .ms { grid-column: 1 / -1; grid-row: 2; grid-template-columns: 1fr; gap: 8px; }
  }
</style>
