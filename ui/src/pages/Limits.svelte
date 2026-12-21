<script>
  import { get, api } from '../lib/api.js'
  import { LIMITS } from '../lib/limits.js'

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
      ok = 'Limit global disimpan. Berlaku untuk job berikutnya.'
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

<div class="page">
  <div class="pagehead">
    <div><h1>Limit</h1><p class="soft">Batas bawaan untuk semua tenant. Setiap limit bisa dimatikan sendiri-sendiri. Tenant tertentu bisa menimpanya di halaman Tenant.</p></div>
  </div>
  {#if limits}
    <form onsubmit={save} class="list">
      {#each LIMITS as [key, label, unit, hint]}
        <div class="lim" class:off={!limits[key].enabled}>
          <label class="check">
            <input type="checkbox" bind:checked={limits[key].enabled} />
            <span><b>{label}</b><span class="hint" style="display:block">{hint}</span></span>
          </label>
          <span class="val">
            <input class="input" type="number" min="1" bind:value={limits[key].value} disabled={!limits[key].enabled} required={limits[key].enabled} aria-label="{label} ({unit})" />
            <span class="soft">{unit}</span>
          </span>
          <span class="soft state">{limits[key].enabled ? 'aktif' : 'tanpa batas'}</span>
        </div>
      {/each}
      {#if err}<p class="error" role="alert">{err}</p>{/if}
      {#if ok}<p role="status">{ok}</p>{/if}
      <button class="btn primary" disabled={busy} style="justify-self:start">{busy ? 'Menyimpan…' : 'Simpan limit'}</button>
    </form>
    <p class="hint note">Batas VM bersamaan tidak menolak job: job berlebih tetap antre dan jalan begitu ada slot. Batas lain menolak job di awal dengan alasan yang tercatat.</p>
  {:else if err}<p class="error">{err}</p>{:else}<p class="soft">Memuat…</p>{/if}
</div>

<style>
  .list { display: grid; border-top: 1px solid var(--ink); max-width: 780px; }
  .lim { display: grid; grid-template-columns: 1fr 190px 90px; gap: 16px; align-items: center; padding: 14px 4px; border-bottom: 1px solid var(--rule); }
  .lim.off b { color: var(--soft); }
  .val { display: flex; align-items: center; gap: 8px; }
  .state { text-align: right; font-size: 13px; }
  form > :nth-last-child(-n + 3) { margin-top: 16px; }
  .note { margin-top: 20px; max-width: 70ch; }
  @media (max-width: 720px) {
    .lim { grid-template-columns: 1fr; gap: 8px; }
    .state { text-align: left; }
  }
</style>
