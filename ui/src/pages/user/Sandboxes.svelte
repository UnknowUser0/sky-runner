<script>
  // Sandbox milik pengguna: VM Linux dengan terminal di browser.
  import { api, get, post } from '../../lib/api.js'
  import { live } from '../../lib/live.js'
  import { clock as when, gibs, imageName, OSES, size } from '../../lib/format.js'
  import { clock } from '../../lib/clock.svelte.js'
  import { backedUp, boxState, FOREVER, left, lost, sizeLabel } from '../../lib/sandbox.js'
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
  let f = $state(null) // null = tertutup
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
  // Membuka halaman sandbox berarti ingin memakainya: bangunkan sekali, lalu ulangi permintaannya
  // selama menunggu. Yang tidur lagi atau gagal selagi halaman terbuka menunggu tombolnya ditekan.
  let asked = $state('')
  const asleep = $derived(['suspending', 'sleeping'].includes(box?.status))
  $effect(() => {
    if (box?.status === 'running') asked = box.id
    if (asleep && !lost(box) && (box.waking || asked !== box.id)) wake(box.id)
  })
  async function wake(id) {
    const first = asked !== id
    asked = id
    try {
      await post(`/me/sandboxes/${id}/wake`)
      if (first) await load()
    } catch (e) {
      err = e.message
    }
  }

  async function restore(b) {
    if (!(await confirmDialog({ title: tr('Pulihkan {name} dari cadangan?', { name: b.name }), message: tr('Isinya kembali ke keadaan {time}. Perubahan setelah itu hilang permanen begitu sandbox menyala di host lain.', { time: when(b.backup_at) }), action: tr('Pulihkan cadangan'), danger: true }))) return
    try {
      await post(`/me/sandboxes/${b.id}/restore`)
      await load()
    } catch (x) {
      err = x.message
    }
  }

  function create() {
    ferr = ''
    const names = d.items.map((b) => b.name)
    let n = 1
    while (names.includes('coba-' + n)) n++
    f = { name: 'coba-' + n, os: (d.oses.find((o) => o.ready) ?? d.oses[0]).id, size: (d.sizes.find((s) => s.name === 'medium' && !s.off) ?? d.sizes.find((s) => !s.off) ?? d.sizes[0]).name, hours: d.hours.findLast((h) => h <= 4) ?? d.hours[0] }
  }
  async function submit(e) {
    e.preventDefault()
    ferr = ''
    busy = true
    try {
      await post('/me/sandboxes', f)
      f = null
      await load()
    } catch (x) {
      ferr = x.message
    } finally {
      busy = false
    }
  }
  async function pause(b) {
    if (!(await confirmDialog({ title: tr('Jeda sandbox {name}?', { name: b.name }), message: tr('Program di dalamnya berhenti dan port yang dibagikan mati. Berkasnya tetap ada.'), action: tr('Jeda sandbox') }))) return
    try {
      await post(`/me/sandboxes/${b.id}/pause`)
      await load()
    } catch (x) {
      err = x.message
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

<div class="body">
  {#if id && d}
    <Head title={box?.name ?? 'Sandbox'} sub={box ? [left(box, clock.t), size(box), backedUp(box)].filter(Boolean).join('. ') : ''} back={['#/sandboxes', tr('Semua sandbox')]}>
      {#if box?.status === 'running'}<button class="btn" onclick={() => pause(box)}>{tr('Jeda')}</button>{/if}
      {#if box && box.status !== 'stopping'}<button class="btn danger" onclick={() => remove(box)}>{tr('Hapus')}</button>{/if}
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
    {:else if asleep}
      <section>
        <p role="status"><Status kind={boxState(box)[0]} label={boxState(box)[1]} /></p>
        {#if lost(box)}
          {#if box.backup_at}
            <p>{tr('Host yang menyimpan sandbox ini mati. Tunggu host kembali untuk melanjutkan dari keadaan terakhir, atau pulihkan cadangan {time} di host lain. Perubahan setelah cadangan itu tidak ikut.', { time: when(box.backup_at) })}</p>
            <div class="acts"><button class="btn main" onclick={() => restore(box)}>{tr('Pulihkan cadangan')}</button></div>
          {:else}<p>{tr('Host yang menyimpan sandbox ini mati dan belum ada cadangannya. Sandbox bisa dibuka lagi setelah host kembali.')}</p>{/if}
        {:else if box.waking && box.host_gone}<p>{tr('Host lamanya mati, jadi isinya dipulihkan dari cadangan di host lain. Ini bisa beberapa menit, tergantung isinya. Biarkan halaman ini terbuka.')}</p>
        {:else if box.waking}<p>{tr('Biasanya beberapa detik. Bila host-nya penuh, ini menunggu sampai ada tempat, jadi biarkan halaman ini terbuka.')}</p>
        {:else}
          {#if box.wake_fail}<p class="error" role="alert">{tr('Gagal dibangunkan. Berkasnya masih ada. Bila terus gagal, hubungi admin.')}</p>
          {:else}<p>{tr('Programnya sudah berhenti, tetapi berkas, paket, dan image Docker-nya masih ada.')}</p>{/if}
          <div class="acts"><button class="btn main" onclick={() => ((asked = ''), wake(box.id))}>{tr('Bangunkan')}</button></div>
        {/if}
      </section>
    {:else if box}<p role="status"><Status kind={boxState(box)[0]} label={boxState(box)[1]} /></p>
    {:else}<Empty title={tr('Sandbox ini sudah tidak ada')} text={tr('Sudah dihapus, atau bukan milik Anda.')}><a class="btn main" href="#/sandboxes">{tr('Semua sandbox')}</a></Empty>{/if}
  {:else}
    <Head title="Sandbox" sub={tr('VM Linux dengan terminal di browser. Tidur sendiri saat tidak dipakai, dan berkasnya tetap ada.')}>
      {#if d?.enabled && d.items.length}<button class="btn main" onclick={create} disabled={full}><Icon name="plus" />{tr('Buat sandbox')}</button>{/if}
    </Head>
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    {#if d}<Usage {me} sandboxes={d} />{/if}
    {#if d && !d.items.length}
      {#if d.enabled}<Empty title={tr('Belum ada sandbox')} text={tr('Siap dalam beberapa detik, lengkap dengan Docker, Git, dan sudo.')}><button class="btn main" onclick={create}><Icon name="plus" />{tr('Buat sandbox')}</button></Empty>
      {:else}<Empty title={tr('Sandbox belum diaktifkan')} text={tr('Sandbox belum dibuka untuk pengguna. Hubungi admin Anda.')} />{/if}
    {/if}
    {#each d?.items ?? [] as b (b.id)}
      {@const time = left(b, clock.t)}
      <section>
        <div class="top">
          <div><h2>{b.name}</h2><span class="soft">{imageName(b.image)}, {size(b)}</span>{#if b.backup_at}<br /><span class="soft">{backedUp(b)}</span>{/if}</div>
          <Status kind={boxState(b)[0]} label={boxState(b)[1]} />
        </div>
        {#if b.status !== 'stopping'}
          {#if time}<p class="time"><b>{time}</b>{#if b.sleep_at}<span class="bar" aria-hidden="true"><i style="width: {Math.max(0, Math.min(100, (new Date(b.sleep_at) - clock.t) / 36e3 / b.idle_hours))}%"></i></span>{/if}</p>{/if}
          {#if b.ports.length}<ul>{#each b.ports as p (p.port)}<li><b>{p.port}</b> <a href={p.url} target="_blank" rel="noreferrer noopener">{p.url.replace('https://', '')}</a></li>{/each}</ul>{/if}
          <div class="acts">{#if ['running', 'suspending', 'sleeping'].includes(b.status)}<a class="btn main" href="#/sandboxes/{b.id}">{b.status === 'running' ? tr('Buka terminal') : lost(b) ? tr('Lihat pilihan') : tr('Bangunkan dan buka')}</a>{/if}{#if b.status === 'running'}<button class="btn" onclick={() => pause(b)}>{tr('Jeda')}</button>{/if}<button class="btn danger" onclick={() => remove(b)}>{tr('Hapus')}</button></div>
        {/if}
      </section>
    {/each}
    {#if d?.items.length && full}<p class="soft">{tr('Batas {n} sandbox per pengguna sudah terpakai.', { n: d.per_user })}</p>{/if}
    {#if !d && !err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
  {/if}
</div>

{#if f}
  <Modal title={tr('Buat sandbox')} onclose={() => (f = null)}>
    <form class="stack" onsubmit={submit}>
      <label class="field">{tr('Nama')}<input class="input mono" bind:value={f.name} required pattern="[a-z0-9][a-z0-9\-]*" maxlength="32" autocomplete="off" /><span class="hint">{tr('Huruf kecil, angka, dan tanda minus.')}</span></label>
      <fieldset>
        <legend>{tr('Sistem operasi')}</legend>
        {#each d.oses as o (o.id)}
          <label class="check"><input type="radio" bind:group={f.os} value={o.id} disabled={!o.ready} /><span>{OSES[o.id] ?? o.id}{#if !o.ready}<small>{tr('Belum siap di host mana pun')}</small>{/if}</span></label>
        {/each}
      </fieldset>
      <fieldset>
        <legend>{tr('Ukuran')}</legend>
        {#each d.sizes as s (s.name)}
          <label class="check"><input type="radio" bind:group={f.size} value={s.name} /><span>{sizeLabel(s.name)}<small>{s.vcpu} vCPU, {gibs(s.memory_mib)} RAM, {s.disk_gib} GiB disk{#if s.off}. {tr('Hanya admin')}{/if}</small></span></label>
        {/each}
      </fieldset>
      <fieldset>
        <legend>{tr('Tidur setelah tidak dipakai selama')}</legend>
        <div class="chips">{#each d.hours as h (h)}<button type="button" class="chip" aria-pressed={f.hours === h} onclick={() => (f.hours = h)}>{tr('{n} jam', { n: h })}</button>{/each}{#if d.forever}<button type="button" class="chip" aria-pressed={f.hours === FOREVER} onclick={() => (f.hours = FOREVER)}>{tr('Tidak pernah tidur')}</button>{/if}</div>
        <p class="hint" style="margin-top: 10px">{f.hours === FOREVER ? tr('Menyala dan memakai jatah sampai Anda menghapusnya. Setelah host-nya di-restart, ia menyala lagi sendiri.') : tr('Dihitung sejak terminal atau SSH terakhir ditutup. Saat tidur, programnya berhenti tetapi berkasnya tetap ada. Dihapus bila tidur {n} hari tanpa dibuka.', { n: d.sleep_days })}</p>
      </fieldset>
      {#if ferr}<p class="error" role="alert">{ferr}</p>{/if}
      <div class="acts end"><button type="button" class="btn" onclick={() => (f = null)}>{tr('Batal')}</button><button class="btn main" disabled={busy}>{busy ? tr('Memproses…') : tr('Buat sandbox')}</button></div>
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
