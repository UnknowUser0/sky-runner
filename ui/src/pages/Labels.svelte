<script>
  import { live } from '../lib/live.js'
  import { get, api } from '../lib/api.js'
  import { gibs, IMAGES, imageName } from '../lib/format.js'
  import { fromUnit, toUnit } from '../lib/limits.js'
  import Head from '../lib/Head.svelte'
  import Icon from '../lib/Icon.svelte'
  import Status from '../lib/Status.svelte'
  import Modal from '../lib/Modal.svelte'
  import Select from '../lib/Select.svelte'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import { tr } from '../lib/i18n.js'

  let { fleet } = $props()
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

  // Label tanpa host yang dipilih untuk image-nya: job-nya antre terus.
  const served = (image) => !fleet.o || fleet.o.fleet.images.includes(image)

  const add = () => ((formErr = ''), (f = { old: '', name: 'sky-runner-', vcpu: 2, memory_mib: 4096, disk_gib: 20, enabled: true, image: 'linux-x64' }))
  const edit = (r) => ((formErr = ''), (f = { old: r.name, ...r }))

  async function save(e) {
    e.preventDefault()
    formErr = ''
    busy = true
    const body = { name: f.name.trim(), vcpu: +f.vcpu, memory_mib: Math.round(+f.memory_mib), disk_gib: +f.disk_gib, enabled: f.enabled, image: f.image }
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
    if (!(await confirmDialog({ title: tr('Hapus label?'), message: tr('Workflow dengan runs-on: {name} akan ditolak. Job yang sudah berjalan tidak terpengaruh.', { name: r.name }), action: tr('Hapus label'), danger: true }))) return
    err = ''
    try {
      await api('DELETE', '/labels/' + encodeURIComponent(r.name))
      await load()
    } catch (x) {
      err = x.message
    }
  }
</script>

<div class="body">
  <Head title={tr('Label')} sub={tr('Nama yang ditulis di runs-on, dengan image dan ukuran VM untuk tiap nama.')}><button class="btn main" onclick={add}><Icon name="plus" />{tr('Tambah label')}</button></Head>
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if rows}
    <section style="--cols: minmax(200px, 1fr) 60px 90px 90px 290px">
      <div class="tr th"><span>{tr('Nama dan image')}</span><span>vCPU</span><span>RAM</span><span>{tr('Disk')}</span><span></span></div>
      {#each rows as r (r.name)}
        <div class="tr fold">
          <span class="full"><code style="font-size: 18px">{r.name}</code><small>{imageName(r.image)}</small>{#if !r.enabled}<Status kind="off" label={tr('Nonaktif')} />{:else if !served(r.image)}<Status kind="rej" label={tr('Belum ada host untuk image ini')} />{/if}</span>
          <span>{r.vcpu}<span class="unit">&nbsp;vCPU</span></span><span>{gibs(r.memory_mib)}<span class="unit">&nbsp;RAM</span></span><span>{r.disk_gib} GiB<span class="unit">&nbsp;disk</span></span>
          <span class="end full">
            <button class="btn text sm" onclick={() => toggle(r)} aria-label={r.enabled ? tr('Nonaktifkan {name}', { name: r.name }) : tr('Aktifkan {name}', { name: r.name })}>{r.enabled ? tr('Nonaktifkan') : tr('Aktifkan')}</button>
            <button class="btn text sm" onclick={() => edit(r)} aria-label={tr('Ubah {name}', { name: r.name })}>{tr('Ubah')}</button>
            <button class="btn text sm danger" onclick={() => remove(r)} aria-label={tr('Hapus {name}', { name: r.name })}>{tr('Hapus')}</button>
          </span>
        </div>
      {/each}
    </section>
    <div class="note"><p>{tr('Perubahan berlaku untuk job berikutnya. Workflow yang memakai label nonaktif akan ditolak, kecuali dari tenant milik akun admin.')}</p></div>
  {:else if !err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>

{#if f}
  <Modal title={f.old ? tr('Ubah label') : tr('Tambah label')} onclose={() => (f = null)}>
    <form class="stack" onsubmit={save}>
      <label class="field">{tr('Nama')}<input class="input mono" bind:value={f.name} required pattern="sky-runner[a-z0-9\-]*" maxlength="64" autocomplete="off" /><span class="hint">{tr('Diawali sky-runner, huruf kecil.')} {f.old ? tr('Kalau nama diganti, workflow yang memakai nama lama akan ditolak.') : ''}</span></label>
      <div class="field"><span>{tr('Image')}</span><Select bind:value={f.image} label={tr('Image')} options={Object.entries(IMAGES).map(([value, label]) => ({ value, label }))} />
        <span class="hint">{served(f.image) ? tr('Job dengan label ini hanya dikirim ke host yang dipilih untuk image ini.') : tr('Belum ada host yang dipilih untuk image ini. Job akan antre sampai Anda memilihnya di halaman host.')}</span></div>
      <div class="cols" style="--min: 130px; gap: 16px">
        <label class="field">vCPU<input class="input" type="number" min="1" max="64" bind:value={f.vcpu} required /></label>
        <label class="field">{tr('RAM (GiB)')}<input class="input" type="number" min="0.5" step="0.25" bind:value={() => toUnit(f.memory_mib, 1024), (v) => (f.memory_mib = fromUnit(v, 1024))} required /></label>
        <label class="field">{tr('Disk (GiB)')}<input class="input" type="number" min="5" bind:value={f.disk_gib} required /></label>
      </div>
      {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
      <div class="acts end"><button type="button" class="btn" onclick={() => (f = null)}>{tr('Batal')}</button><button class="btn main" disabled={busy}>{busy ? tr('Menyimpan…') : tr('Simpan label')}</button></div>
    </form>
  </Modal>
{/if}

<style>
  .unit { display: none; }
  @container main (max-width: 760px) { .unit { display: inline; } }
</style>
