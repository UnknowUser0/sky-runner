<script>
  import { live } from '../lib/live.js'
  import { get, api } from '../lib/api.js'
  import { LIMITS, fromUnit, showLimit, toUnit } from '../lib/limits.js'
  import Head from '../lib/Head.svelte'
  import Meter from '../lib/Meter.svelte'
  import NotFound from '../lib/NotFound.svelte'
  import Select from '../lib/Select.svelte'
  import Status from '../lib/Status.svelte'

  let { id } = $props()
  const MODES = [{ value: 'inherit', label: 'Ikuti global' }, { value: 'custom', label: 'Nilai sendiri' }, { value: 'off', label: 'Matikan' }]
  let tenants = $state(null)
  let err = $state('')
  let form = $state(null)
  let formErr = $state('')
  let saved = $state(false)
  let busy = $state(false)
  const t = $derived(tenants?.find((x) => String(x.installation_id) === id))

  async function load() {
    try {
      tenants = await get('/tenants')
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['tenants', 'jobs'], load, 30000)
  })
  $effect(() => {
    // Formulir diisi ulang hanya saat pindah tenant, bukan tiap data disegarkan.
    if (!t || form?.id === t.installation_id) return
    form = { id: t.installation_id, fork: t.allow_fork_jobs, suspended: t.suspended, modes: Object.fromEntries(LIMITS.map(([k]) => {
      const o = t.overrides?.[k]
      return [k, { mode: !o ? 'inherit' : o.enabled ? 'custom' : 'off', value: o?.enabled ? o.value : t.limits[k].value }]
    })) }
    formErr = ''
    saved = false
  })
  async function save(e) {
    e.preventDefault()
    formErr = ''
    saved = false
    busy = true
    try {
      await api('PATCH', '/tenants/' + form.id, {
        limits: Object.fromEntries(LIMITS.map(([k]) => [k, { mode: form.modes[k].mode, value: Math.round(Number(form.modes[k].value) || 0) }])),
        allow_fork_jobs: !!form.fork, suspended: !!form.suspended,
      })
      saved = true
      await load()
    } catch (x) {
      formErr = x.message
    } finally {
      busy = false
    }
  }
</script>

{#if t && form}
  <div class="body">
    <Head title={t.login} sub="{t.type === 'Organization' ? 'Organisasi' : 'Akun pribadi'}. {t.active_vms} VM sedang berjalan." back={['#/tenants', 'Semua tenant']}>
      {#if t.suspended}<Status kind="rej" label="Ditangguhkan" />{:else}<Status kind="ok" label="Aktif" />{/if}
    </Head>
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    <section>
      <div class="sec"><h2>Pemakaian hari ini</h2></div>
      <div class="cols" style="--min: 200px">
        <Meter label="VM bersamaan" used={t.active_vms} max={t.max_parallel} />
        <Meter label="Job" used={t.jobs_today} max={t.max_jobs} />
        <Meter label="Menit VM" used={Math.round(t.minutes_today)} max={t.max_minutes} />
      </div>
    </section>
    {#if t.unlimited}<div class="note"><p><b>Tenant ini milik admin.</b> Semua limit dilewati, apa pun nilai di bawah.</p></div>{/if}
    <form class="stack" style="gap: 36px" onsubmit={save}>
      <section>
        <div class="sec" style="margin-bottom: 6px"><h2>Limit</h2></div>
        <p class="soft" style="margin-bottom: 16px">Ikuti global memakai nilai di halaman <a href="#/limits">Limit</a>. Matikan berarti tanpa batas untuk tenant ini.</p>
        {#each LIMITS as [key, label, unit, , div]}
          <div class="tr fold" style="--cols: minmax(200px, 1fr) 190px 140px 60px">
            <span class="full"><b>{label}</b><small>Berlaku: {showLimit(t.limits[key], unit, div)}</small></span>
            <span style="flex: 1 1 140px"><Select bind:value={form.modes[key].mode} label="Mode {label}" options={MODES} /></span>
            <span style="flex: 0 1 110px"><input class="input" type="number" min={div ? 0.5 : 1} step={div ? 'any' : 1} bind:value={() => toUnit(form.modes[key].value, div), (v) => (form.modes[key].value = fromUnit(v, div))} disabled={form.modes[key].mode !== 'custom'} required={form.modes[key].mode === 'custom'} aria-label="{label} ({unit})" /></span>
            <span class="soft">{unit}</span>
          </div>
        {/each}
      </section>
      <section>
        <div class="sec"><h2>Akses</h2></div>
        <p>{t.repo_mode === 'selected' ? `Pemilik akun mengizinkan ${t.repo_count} repo memakai runner.` : 'Pemilik akun mengizinkan semua reponya memakai runner.'}</p>
        <label class="check"><input type="checkbox" bind:checked={form.fork} /><span>Izinkan job dari fork<small>Berisiko untuk repo publik, karena kode orang lain ikut berjalan di VM Anda.</small></span></label>
        <label class="check"><input type="checkbox" bind:checked={form.suspended} /><span>Tangguhkan tenant<small>Job baru tidak diterima. VM yang sedang berjalan dibiarkan selesai.</small></span></label>
      </section>
      {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
      <div class="acts"><button class="btn main" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan perubahan'}</button><span role="status">{saved ? 'Perubahan disimpan.' : ''}</span></div>
    </form>
  </div>
{:else if tenants}
  <NotFound title="Tenant tidak ditemukan" text="Tidak ada tenant dengan ID {id}." back={['#/tenants', 'Semua tenant']} />
{:else}<div class="body {err ? 'error' : 'soft'}">{err || 'Memuat…'}</div>{/if}
