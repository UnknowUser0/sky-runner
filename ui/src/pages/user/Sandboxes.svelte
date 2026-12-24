<script>
  // Sandbox milik pengguna: VM Linux sekali pakai dengan terminal di browser.
  import { api, get, post } from '../../lib/api.js'
  import { live } from '../../lib/live.js'
  import { gibs, imageName, size } from '../../lib/format.js'
  import { clock } from '../../lib/clock.svelte.js'
  import { boxState, FOREVER, hoursFor, hoursLeft, left, sizeLabel } from '../../lib/sandbox.js'
  import { confirmDialog } from '../../lib/confirm.svelte.js'
  import CopyField from '../../lib/CopyField.svelte'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import Icon from '../../lib/Icon.svelte'
  import Modal from '../../lib/Modal.svelte'
  import SandboxPorts from '../../lib/SandboxPorts.svelte'
  import Status from '../../lib/Status.svelte'
  import Usage from '../../lib/Usage.svelte'
  import { tr, trh } from '../../lib/i18n.js'

  let { id = undefined, me = null } = $props()
  let d = $state(null)
  let err = $state('')
  let f = $state(null) // null = tertutup; { box } = perpanjang, tanpa box = buat baru
  let ferr = $state('')
  let busy = $state(false)

  async function load() {
    try {
      d = await get('/me/sandboxes')
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['sandboxes', 'settings'], load, 15000)
  })
  const box = $derived(id && d?.items.find((b) => b.id === id))
  const full = $derived(!!d && d.items.filter((b) => b.status !== 'stopping').length >= d.per_user)
  const hours = $derived(f ? hoursFor(d.hours, f.box ? hoursLeft(f.box, d.max_hours) : d.max_hours) : [])

  function create() {
    ferr = ''
    const names = d.items.map((b) => b.name)
    let n = 1
    while (names.includes('coba-' + n)) n++
    f = { name: 'coba-' + n, size: (d.sizes.find((s) => s.name === 'medium' && !s.off) ?? d.sizes.find((s) => !s.off) ?? d.sizes[0]).name, hours: d.hours.findLast((h) => h <= 4) ?? d.hours[0] }
  }
  const extend = (b) => ((ferr = ''), (f = { box: b, hours: hoursFor(d.hours, hoursLeft(b, d.max_hours))[0] }))
  async function submit(e) {
    e.preventDefault()
    ferr = ''
    busy = true
    try {
      await (f.box ? post(`/me/sandboxes/${f.box.id}/extend`, { hours: f.hours }) : post('/me/sandboxes', f))
      f = null
      await load()
    } catch (x) {
      ferr = x.message
    } finally {
      busy = false
    }
  }
  async function remove(b) {
    if (!(await confirmDialog({ title: tr('Hapus sandbox {name}?', { name: b.name }), message: tr('Semua berkas dan proses di dalamnya hilang permanen.'), action: tr('Hapus sandbox'), danger: true }))) return
    try {
      await api('DELETE', '/me/sandboxes/' + b.id)
      location.hash = '#/sandboxes'
      await load()
    } catch (x) {
      err = x.message
    }
  }
</script>

{#snippet actions(b)}
  {#if hoursLeft(b, d.max_hours)}<button class="btn" onclick={() => extend(b)}>{tr('Perpanjang')}</button>{/if}
  <button class="btn danger" onclick={() => remove(b)}>{tr('Hapus')}</button>
{/snippet}

<div class="body">
  {#if id && d}
    <Head title={box?.name ?? 'Sandbox'} sub={box ? `${left(box, clock.t)}. ${size(box)}` : ''} back={['#/sandboxes', tr('Semua sandbox')]}>
      {#if box && box.status !== 'stopping'}{@render actions(box)}{/if}
    </Head>
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    {#if box?.status === 'running'}
      {#await import('./Terminal.svelte') then T}{#key id}<T.default {id} />{/key}{:catch}<p class="error" role="alert">{tr('Terminal gagal dimuat. Muat ulang halaman ini.')}</p>{/await}
      <div class="cols">
        <section><div class="sec"><h2>{tr('Port HTTP')}</h2></div><SandboxPorts {box} max={d.max_ports} reload={load} /></section>
        <section><div class="sec"><h2>{tr('Dari komputer Anda')}</h2></div>
          <div class="stack">
            <CopyField label={tr('Masuk lewat SSH')} value="ssh {box.id.replace(/^sb-/, 'sbx_')}@sky-sbx" hint={tr('Juga untuk scp dan VS Code Remote SSH.')} />
            <CopyField label={tr('Teruskan port 3000 ke komputer Anda')} value="sky-sbx forward {box.name} 3000" />
            <p class="hint">{@html trh('Butuh <code>sky-sbx</code>. <a href="/#/docs/sandbox">Cara memasangnya</a>')}</p>
          </div>
        </section>
      </div>
    {:else if box}<p role="status"><Status kind={boxState(box)[0]} label={boxState(box)[1]} /></p>
    {:else}<Empty title={tr('Sandbox ini sudah tidak ada')} text={tr('Waktunya habis, sudah dihapus, atau bukan milik Anda.')}><a class="btn main" href="#/sandboxes">{tr('Semua sandbox')}</a></Empty>{/if}
  {:else}
    <Head title="Sandbox" sub={tr('VM Linux sekali pakai dengan terminal di browser. Isinya hilang saat waktunya habis.')}>
      {#if d?.enabled && d.items.length}<button class="btn main" onclick={create} disabled={full}><Icon name="plus" />{tr('Buat sandbox')}</button>{/if}
    </Head>
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    {#if d}<Usage {me} sandboxes={d} />{/if}
    {#if d && !d.items.length}
      {#if d.enabled}<Empty title={tr('Belum ada sandbox')} text={tr('Siap dalam beberapa detik, lengkap dengan Docker, Git, dan sudo.')}><button class="btn main" onclick={create}><Icon name="plus" />{tr('Buat sandbox')}</button></Empty>
      {:else}<Empty title={tr('Sandbox belum diaktifkan')} text={tr('Sandbox belum dibuka untuk pengguna. Hubungi admin Anda.')} />{/if}
    {/if}
    {#each d?.items ?? [] as b (b.id)}
      {@const on = b.status === 'running'}
      {@const span = new Date(b.expires_at) - new Date(b.created_at)}
      <section>
        <div class="top">
          <div><h2>{b.name}</h2><span class="soft">{imageName(b.image)}, {size(b)}</span></div>
          <Status kind={boxState(b)[0]} label={boxState(b)[1]} />
        </div>
        {#if b.status !== 'stopping'}
          <p class="time"><b>{left(b, clock.t)}</b>{#if b.expires_at}<span class="bar" aria-hidden="true"><i style="width: {Math.max(0, Math.min(100, ((new Date(b.expires_at) - clock.t) / span) * 100))}%"></i></span>{/if}</p>
          {#if b.ports.length}<ul>{#each b.ports as p (p.port)}<li><b>{p.port}</b> <a href={p.url} target="_blank" rel="noreferrer noopener">{p.url.replace('https://', '')}</a></li>{/each}</ul>{/if}
          <div class="acts">{#if on}<a class="btn main" href="#/sandboxes/{b.id}">{tr('Buka terminal')}</a>{/if}{@render actions(b)}</div>
        {/if}
      </section>
    {/each}
    {#if d?.items.length && full}<p class="soft">{tr('Batas {n} sandbox per pengguna sudah terpakai.', { n: d.per_user })}</p>{/if}
    {#if !d && !err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
  {/if}
</div>

{#if f}
  <Modal title={f.box ? tr('Perpanjang {name}', { name: f.box.name }) : tr('Buat sandbox')} onclose={() => (f = null)}>
    <form class="stack" onsubmit={submit}>
      {#if !f.box}
        <label class="field">{tr('Nama')}<input class="input mono" bind:value={f.name} required pattern="[a-z0-9][a-z0-9\-]*" maxlength="32" autocomplete="off" /><span class="hint">{tr('Huruf kecil, angka, dan tanda minus.')}</span></label>
        <fieldset>
          <legend>{tr('Ukuran')}</legend>
          {#each d.sizes as s (s.name)}
            <label class="check"><input type="radio" bind:group={f.size} value={s.name} /><span>{sizeLabel(s.name)}<small>{s.vcpu} vCPU, {gibs(s.memory_mib)} RAM, {s.disk_gib} GiB disk{#if s.off}. {tr('Hanya admin')}{/if}</small></span></label>
          {/each}
        </fieldset>
      {/if}
      <fieldset>
        <legend>{f.box ? tr('Tambah waktu') : tr('Lama')}</legend>
        <div class="chips">{#each hours as h (h)}<button type="button" class="chip" aria-pressed={f.hours === h} onclick={() => (f.hours = h)}>{tr('{n} jam', { n: h })}</button>{/each}{#if d.forever && !f.box}<button type="button" class="chip" aria-pressed={f.hours === FOREVER} onclick={() => (f.hours = FOREVER)}>{tr('Tanpa batas')}</button>{/if}</div>
        <p class="hint" style="margin-top: 10px">{f.hours === FOREVER ? tr('Menyala sampai Anda menghapusnya, dan memakai jatah selama itu. Isinya tetap hilang bila agent atau host-nya di-restart. Upgrade agent menunggu sandbox ini dihapus.') : tr('Paling lama {n} jam sejak dibuat, lalu dihapus otomatis.', { n: d.max_hours })}</p>
      </fieldset>
      {#if ferr}<p class="error" role="alert">{ferr}</p>{/if}
      <div class="acts end"><button type="button" class="btn" onclick={() => (f = null)}>{tr('Batal')}</button><button class="btn main" disabled={busy}>{busy ? tr('Memproses…') : f.box ? tr('Perpanjang') : tr('Buat sandbox')}</button></div>
    </form>
  </Modal>
{/if}

<style>
  section { display: grid; gap: 16px; align-content: start; }
  .sec { margin: 0; }
  .top { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 6px 20px; }
  .top h2 { font-size: 26px; overflow-wrap: anywhere; }
  .time { display: grid; gap: 6px; }
  .bar { height: 12px; background: var(--track); }
  .bar i { display: block; height: 100%; background: var(--run); }
  ul { display: grid; gap: 4px; }
  li b { display: inline-block; min-width: 60px; }
  li a { overflow-wrap: anywhere; }
</style>
