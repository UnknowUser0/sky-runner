<script>
  import { get, api } from '../lib/api.js'
  import { LIMITS } from '../lib/limits.js'
  import Head from '../lib/Head.svelte'
  import Status from '../lib/Status.svelte'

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
      const body = Object.fromEntries(Object.entries(limits).map(([k, l]) => [k, { enabled: !!l.enabled, value: Number(l.value) || 0 }]))
      limits = (await api('PUT', '/limits', { limits: body })).limits
      ok = 'Limit disimpan. Berlaku untuk job berikutnya.'
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

<div class="body">
  <Head title="Limit" sub="Batas bawaan untuk semua tenant. Tenant tertentu bisa punya nilai sendiri." />
  {#if limits}
    <form class="stack" onsubmit={save}>
      <div>
        {#each LIMITS as [key, label, unit, hint]}
          <div class="tr fold" style="--cols: minmax(260px, 1fr) 150px 70px 135px">
            <span class="full"><label class="check"><input type="checkbox" bind:checked={limits[key].enabled} /><span>{label}<small>{hint}</small></span></label></span>
            <span style="flex: 0 1 150px"><input class="input" type="number" min="1" bind:value={limits[key].value} disabled={!limits[key].enabled} required={limits[key].enabled} aria-label="{label} ({unit})" /></span>
            <span class="soft">{unit}</span>
            {#if limits[key].enabled}<Status kind="ok" label="Aktif" />{:else}<Status kind="off" label="Tanpa batas" />{/if}
          </div>
        {/each}
      </div>
      {#if err}<p class="error" role="alert">{err}</p>{/if}
      <div class="acts"><button class="btn main" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan limit'}</button><span role="status">{ok}</span></div>
    </form>
  {:else if err}<p class="error" role="alert">{err}</p>{:else}<p class="soft">Memuat…</p>{/if}
</div>
