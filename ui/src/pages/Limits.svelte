<script>
  import { get, api } from '../lib/api.js'
  import { LIMITS, fromUnit, toUnit } from '../lib/limits.js'
  import Head from '../lib/Head.svelte'
  import Status from '../lib/Status.svelte'
  import { tr } from '../lib/i18n.js'

  let limits = $state(null)
  let err = $state('')
  let ok = $state('')
  let busy = $state(false)

  async function load() {
    try {
      limits = (await get('/limits')).limits
    } catch (e) {
      err = e.message
    }
  }
  load()

  async function save(e) {
    e.preventDefault()
    err = ok = ''
    busy = true
    try {
      const body = Object.fromEntries(Object.entries(limits).map(([k, l]) => [k, { enabled: !!l.enabled, value: Math.round(Number(l.value) || 0) }]))
      limits = (await api('PUT', '/limits', { limits: body })).limits
      ok = tr('Limit disimpan. Berlaku untuk job berikutnya.')
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

<div class="body">
  <Head title={tr('Limit')} sub={tr('Batas bawaan untuk semua tenant. Tenant tertentu bisa punya nilai sendiri.')} />
  {#if limits}
    <form class="stack" onsubmit={save}>
      <div>
        {#each LIMITS as [key, label, unit, hint, div]}
          <div class="tr fold" style="--cols: minmax(260px, 1fr) 150px 70px 135px">
            <span class="full"><label class="check"><input type="checkbox" bind:checked={limits[key].enabled} /><span>{label}<small>{hint}</small></span></label></span>
            <span style="flex: 0 1 150px"><input class="input" type="number" min={div ? 0.5 : 1} step={div ? 'any' : 1} bind:value={() => toUnit(limits[key].value, div), (v) => (limits[key].value = fromUnit(v, div))} disabled={!limits[key].enabled} required={limits[key].enabled} aria-label="{label} ({unit})" /></span>
            <span class="soft">{unit}</span>
            {#if limits[key].enabled}<Status kind="ok" label={tr('Aktif')} />{:else}<Status kind="off" label={tr('Tanpa batas')} />{/if}
          </div>
        {/each}
      </div>
      {#if err}<p class="error" role="alert">{err}</p>{/if}
      <div class="acts"><button class="btn main" disabled={busy}>{busy ? tr('Menyimpan…') : tr('Simpan limit')}</button><span role="status">{ok}</span></div>
    </form>
  {:else if err}<p class="error" role="alert">{err}</p>{:else}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>
