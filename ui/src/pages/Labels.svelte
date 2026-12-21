<script>
  import { live } from '../lib/live.js'
  import { get, api } from '../lib/api.js'
  import Modal from '../lib/Modal.svelte'
  import { confirmDialog } from '../lib/confirm.svelte.js'

  let rows = $state(null)
  let err = $state('')
  let f = $state(null) // null = tertutup; { old, name, vcpu, memory_mib, disk_gib, enabled }
  let busy = $state(false)
  let formErr = $state('')

  async function load() {
    try {
      rows = await get('/labels')
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['labels'], load, 60000)
  })

  const add = () => ((formErr = ''), (f = { old: '', name: 'sky-runner-', vcpu: 2, memory_mib: 4096, disk_gib: 20, enabled: true }))
  const edit = (r) => ((formErr = ''), (f = { old: r.name, ...r }))
  const gib = (m) => (m % 1024 ? m + ' MiB' : m / 1024 + ' GiB')

  async function save(e) {
    e.preventDefault()
    formErr = ''
    busy = true
    const body = { name: f.name.trim(), vcpu: +f.vcpu, memory_mib: +f.memory_mib, disk_gib: +f.disk_gib, enabled: f.enabled }
    try {
      await (f.old ? api('PUT', '/labels/' + encodeURIComponent(f.old), body) : api('POST', '/labels', body))
      f = null
      await load()
    } catch (x) {
      formErr = x.message
    } finally {
      busy = false
    }
  }

  async function toggle(r) {
    err = ''
    try {
      await api('PUT', '/labels/' + encodeURIComponent(r.name), { ...r, enabled: !r.enabled })
      await load()
    } catch (x) {
      err = x.message
    }
  }

  async function remove(r) {
    if (!(await confirmDialog({ title: 'Hapus label?', message: `Workflow dengan runs-on: ${r.name} akan ditolak. Job yang sudah berjalan tidak terpengaruh.`, action: 'Hapus', danger: true }))) return
    err = ''
    try {
      await api('DELETE', '/labels/' + encodeURIComponent(r.name))
      await load()
    } catch (x) {
      err = x.message
    }
  }
</script>

<div class="page">
<div class="pagehead">
  <div>
    <h1>Label runs-on</h1>
    <p class="soft">Nama yang dipakai workflow di <code>runs-on</code>, dan ukuran VM untuk tiap nama. Perubahan berlaku untuk job berikutnya.</p>
  </div>
  <button class="btn primary" onclick={add}>Tambah label</button>
</div>

{#if err}<p class="error" role="alert">{err}</p>{/if}
{#if rows}
  <div class="rows">
    {#each rows as r (r.name)}
      <div class="row" class:off={!r.enabled}>
        <code class="nm">{r.name}{#if !r.enabled} <span class="tag">nonaktif</span>{/if}</code>
        <span class="soft spec">{r.vcpu} vCPU · {gib(r.memory_mib)} RAM · {r.disk_gib} GiB disk</span>
        <span class="acts">
          <button class="btn quiet" onclick={() => toggle(r)}>{r.enabled ? 'Nonaktifkan' : 'Aktifkan'}</button>
          <button class="btn quiet" onclick={() => edit(r)}>Ubah</button>
          <button class="btn quiet danger" onclick={() => remove(r)}>Hapus</button>
        </span>
      </div>
    {/each}
  </div>
{:else if !err}<p class="soft">Memuat…</p>{/if}
</div>

{#if f}
  <Modal title={f.old ? 'Ubah label' : 'Tambah label'} onclose={() => (f = null)}>
    <form onsubmit={save} class="form">
      <label class="field">Nama<input class="input mono" bind:value={f.name} required pattern="sky-runner[a-z0-9\-]*" maxlength="64" autocomplete="off" /><span class="hint">Huruf kecil, diawali <code>sky-runner</code>. Mengganti nama membuat workflow lama dengan nama itu ditolak.</span></label>
      <div class="three">
        <label class="field">vCPU<input class="input" type="number" min="1" max="64" bind:value={f.vcpu} required /></label>
        <label class="field">RAM (MiB)<input class="input" type="number" min="512" step="256" bind:value={f.memory_mib} required /></label>
        <label class="field">Disk (GiB)<input class="input" type="number" min="5" bind:value={f.disk_gib} required /></label>
      </div>
      {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
      <div class="foot">
        <button type="button" class="btn" onclick={() => (f = null)}>Batal</button>
        <button class="btn primary" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan'}</button>
      </div>
    </form>
  </Modal>
{/if}

<style>
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: 16px; align-items: center; padding: 12px 4px; border-bottom: 1px solid var(--rule); }
  .nm { overflow-wrap: anywhere; }
  .off .nm, .off .spec { opacity: 0.55; }
  .tag { font-size: 12px; color: var(--soft); border: 1px solid var(--rule); padding: 1px 6px; margin-left: 6px; }
  .acts { display: flex; gap: 4px; }
  .form { display: grid; gap: 16px; }
  .three { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
  .foot { display: flex; justify-content: flex-end; gap: 8px; }
  @media (max-width: 720px) {
    .row { grid-template-columns: 1fr auto; }
    .spec { grid-column: 1; grid-row: 2; }
    .acts { grid-row: 1 / span 2; grid-column: 2; }
    .three { grid-template-columns: 1fr; }
  }
</style>
