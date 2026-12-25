<script>
  import { api } from '../lib/api.js'
  import { LIMITS, fromUnit, showLimit, toUnit } from '../lib/limits.js'
  import { paged } from '../lib/paged.svelte.js'
  import Head from '../lib/Head.svelte'
  import Meter from '../lib/Meter.svelte'
  import NotFound from '../lib/NotFound.svelte'
  import Select from '../lib/Select.svelte'
  import Status from '../lib/Status.svelte'
  import { platformName } from '../lib/platform.js'
  import { tr, trh } from '../lib/i18n.js'

  let { id } = $props()
  const MODES = [{ value: 'inherit', label: tr('Ikuti global') }, { value: 'custom', label: tr('Nilai sendiri') }, { value: 'off', label: tr('Matikan') }]
  const data = paged(() => '/tenants/' + encodeURIComponent(id), ['tenants', 'jobs'])
  let form = $state(null)
  let formErr = $state('')
  let saved = $state(false)
  let busy = $state(false)
  const t = $derived(String(data.d?.installation_id) === id ? data.d : null)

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
      await data.reload()
    } catch (x) {
      formErr = x.message
    } finally {
      busy = false
    }
  }
</script>

{#if t && form}
  <div class="body">
    <Head title={t.login} sub={tr('{type}, {platform}. {active_vms} VM sedang berjalan.', { type: t.type === 'Organization' ? tr('Organisasi') : tr('Akun pribadi'), platform: platformName(t.provider), active_vms: t.active_vms })} back={['#/tenants', tr('Semua tenant')]}>
      {#if t.suspended}<Status kind="rej" label={tr('Ditangguhkan')} />{:else}<Status kind="ok" label={tr('Aktif')} />{/if}
    </Head>
    {#if data.err}<p class="error" role="alert">{data.err}</p>{/if}
    <section>
      <div class="sec"><h2>{tr('Pemakaian hari ini')}</h2></div>
      <div class="cols" style="--min: 200px">
        <Meter label={tr('VM bersamaan')} used={t.active_vms} max={t.max_parallel} />
        <Meter label={tr('Job')} used={t.jobs_today} max={t.max_jobs} />
        <Meter label={tr('Menit VM')} used={Math.round(t.minutes_today)} max={t.max_minutes} />
      </div>
    </section>
    {#if t.unlimited}<div class="note"><p>{@html trh('<b>Tenant ini milik admin.</b> Semua limit dilewati, apa pun nilai di bawah.')}</p></div>{/if}
    <form class="stack" style="gap: 36px" onsubmit={save}>
      <section>
        <div class="sec" style="margin-bottom: 6px"><h2>{tr('Limit')}</h2></div>
        <p class="soft" style="margin-bottom: 16px">{@html trh('Ikuti global memakai nilai di halaman <a href="#/limits">Limit</a>. Matikan berarti tanpa batas untuk tenant ini.')}</p>
        {#each LIMITS as [key, label, unit, , div]}
          <div class="tr fold" style="--cols: minmax(200px, 1fr) 190px 140px 60px">
            <span class="full"><b>{label}</b><small>{tr('Berlaku: {limit}', { limit: showLimit(t.limits[key], unit, div) })}</small></span>
            <span style="flex: 1 1 140px"><Select bind:value={form.modes[key].mode} label={tr('Mode {label}', { label })} options={MODES} /></span>
            <span style="flex: 0 1 110px"><input class="input" type="number" min={div ? 0.5 : 1} step={div ? 'any' : 1} bind:value={() => toUnit(form.modes[key].value, div), (v) => (form.modes[key].value = fromUnit(v, div))} disabled={form.modes[key].mode !== 'custom'} required={form.modes[key].mode === 'custom'} aria-label="{label} ({unit})" /></span>
            <span class="soft">{unit}</span>
          </div>
        {/each}
      </section>
      <section>
        <div class="sec"><h2>{tr('Akses')}</h2></div>
        <p>{t.repo_mode === 'selected' ? tr('Pemilik akun mengizinkan {repo_count} repo memakai runner.', { repo_count: t.repo_count }) : tr('Pemilik akun mengizinkan semua reponya memakai runner.')}</p>
        <label class="check"><input type="checkbox" bind:checked={form.fork} /><span>{tr('Izinkan job dari fork')}<small>{tr('Berisiko untuk repo publik, karena kode orang lain ikut berjalan di VM Anda.')}</small></span></label>
        <label class="check"><input type="checkbox" bind:checked={form.suspended} /><span>{tr('Tangguhkan tenant')}<small>{tr('Job baru tidak diterima. VM yang sedang berjalan dibiarkan selesai.')}</small></span></label>
      </section>
      {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
      <div class="acts"><button class="btn main" disabled={busy}>{busy ? tr('Menyimpan…') : tr('Simpan perubahan')}</button><span role="status">{saved ? tr('Perubahan disimpan.') : ''}</span></div>
    </form>
  </div>
{:else if data.missing}
  <NotFound title={tr('Tenant tidak ditemukan')} text={tr('Tidak ada tenant dengan ID {id}.', { id })} back={['#/tenants', tr('Semua tenant')]} />
{:else}<div class="body {data.err ? 'error' : 'soft wait'}">{data.err || tr('Memuat…')}</div>{/if}
