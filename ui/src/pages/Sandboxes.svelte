<script>
  import { tick } from 'svelte'
  // Admin: jatah semua sandbox dan siapa yang sedang memakainya.
  import { api } from '../lib/api.js'
  import { gibs, size } from '../lib/format.js'
  import { clock } from '../lib/clock.svelte.js'
  import { boxState, left, parseHours, sizeLabel, sizeName } from '../lib/sandbox.js'
  import { fromUnit, toUnit } from '../lib/limits.js'
  import { pageNo, paged, qs } from '../lib/paged.svelte.js'
  import { href, replaceQuery, route } from '../lib/router.svelte.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import Icon from '../lib/Icon.svelte'
  import Head from '../lib/Head.svelte'
  import Meter from '../lib/Meter.svelte'
  import Modal from '../lib/Modal.svelte'
  import Pager from '../lib/Pager.svelte'
  import Search from '../lib/Search.svelte'
  import Status from '../lib/Status.svelte'
  import { list as join, num, tr } from '../lib/i18n.js'

  const list = paged(() => '/sandboxes' + qs({ q: route.q.q, page: pageNo() }), ['sandboxes', 'settings', 'hosts'], 30000)
  const d = $derived(list.d)
  const on = $derived(d && d.settings.vcpu && d.settings.memory_mib && d.settings.disk_gib)
  let err = $state('')
  let f = $state(null)
  let ferr = $state('')
  let busy = $state(false)

  const PARTS = [['vcpu', 'vCPU', 1], ['memory_mib', tr('RAM (GiB)'), 1024], ['disk_gib', tr('Disk (GiB)'), 1]]
  const edit = () => ((ferr = ''), (f = { ...d.settings }))
  // Ukuran dan durasi diubah langsung di daftarnya, satu per satu. o.old: nama ukuran yang diubah,
  // '' untuk ukuran baru, null untuk pilihan durasi.
  let o = $state(null)
  let sec = $state()
  async function open(draft) {
    ferr = ''
    o = draft
    await tick()
    sec.querySelector('form input')?.focus()
  }
  async function shut() {
    const old = o.old
    o = null
    await tick()
    ;[...sec.querySelectorAll('[data-row]')].find((b) => b.dataset.row === String(old))?.focus()
  }
  function saveQuota(e) {
    e.preventDefault()
    const hours = d.settings.hours.filter((h) => h <= f.max_hours)
    save({ ...f, hours: hours.length ? hours : [f.max_hours] })
  }
  // Yang dikirim selalu setelan terbaru dengan satu perubahan.
  const saveSizes = (sizes) => save({ ...d.settings, sizes })
  async function saveSize(e) {
    e.preventDefault()
    const s = { name: sizeName(o.name), vcpu: o.vcpu, memory_mib: Math.round(o.memory_mib), disk_gib: o.disk_gib, off: o.off }
    const all = d.settings.sizes
    if (all.some((x) => x.name !== o.old && x.name.toLowerCase() === s.name.toLowerCase())) return (ferr = tr('Dua ukuran tidak boleh bernama sama.'))
    if (await saveSizes(o.old ? all.map((x) => (x.name === o.old ? s : x)) : [...all, s])) (o.old = s.name), shut()
  }
  async function saveHours(e) {
    e.preventDefault()
    const hours = parseHours(o.hours, d.settings.max_hours)
    if (!hours) return (ferr = tr('Isi satu sampai delapan pilihan, masing-masing 1 sampai {n} jam.', { n: d.settings.max_hours }))
    if (await save({ ...d.settings, hours })) shut()
  }
  async function toggle(s, el) {
    if (!(await saveSizes(d.settings.sizes.map((x) => (x.name === s.name ? { ...x, off: !el.checked } : x))))) el.checked = !s.off
  }
  async function removeSize(s) {
    if (await confirmDialog({ title: tr('Hapus ukuran {name}?', { name: sizeLabel(s.name) }), message: tr('Ukuran ini tidak bisa dipilih lagi. Sandbox yang sudah menyala tidak terpengaruh.'), action: tr('Hapus ukuran'), danger: true })) saveSizes(d.settings.sizes.filter((x) => x.name !== s.name))
  }
  async function save(next) {
    ferr = ''
    busy = true
    try {
      await api('PUT', '/sandboxes/settings', { ...next, memory_mib: Math.round(next.memory_mib) })
      f = null
      await list.reload()
      return true
    } catch (x) {
      ferr = x.message
    } finally {
      busy = false
    }
  }
  async function remove(b) {
    if (!(await confirmDialog({ title: tr('Hapus sandbox {name}?', { name: b.name }), message: tr('Milik {owner}. Semua berkas dan proses di dalamnya hilang permanen.', { owner: b.owner || '-' }), action: tr('Hapus sandbox'), danger: true }))) return
    err = ''
    try {
      await api('DELETE', '/sandboxes/' + b.id)
      await list.reload()
    } catch (x) {
      err = x.message
    }
  }
</script>

<div class="body">
  <Head title="Sandbox" sub={tr('VM sekali pakai milik pengguna. Jatah yang sedang tidak dipakai tetap bisa dipakai runner.')}>
    {#if d}<button class="btn main" onclick={edit}>{tr('Atur jatah')}</button>{/if}
  </Head>
  {#if err || list.err}<p class="error" role="alert">{err || list.err}</p>{/if}
  {#if d}
    {#if !on}<div class="note warn"><p><b>{tr('Sandbox mati.')}</b> {tr('Isi jatah vCPU, RAM, dan disk supaya pengguna bisa membuat sandbox.')}</p><button class="btn" onclick={edit}>{tr('Atur jatah')}</button></div>
    {:else if !d.ready_hosts}<div class="note warn"><p><b>{tr('Belum ada host yang bisa menjalankan sandbox.')}</b> {tr('Host butuh agent v0.6.0 dan image v0.6.0 atau lebih baru, dengan image sesuai arsitekturnya.')}</p><a class="btn" href="#/hosts">{tr('Lihat host')}</a></div>{/if}
    <section>
      <div class="sec"><h2>{tr('Jatah terpakai')}</h2><span class="soft">{tr('{n} dari {hosts} host mendukung sandbox', { n: d.ready_hosts, hosts: d.hosts })}</span></div>
      <div class="cols" style="--min: 200px">
        {#each PARTS as [k, label, div] (k)}
          <div class="m">
            {#if d.settings[k]}<Meter used={d.used[k] / div} max={d.settings[k] / div} {label} />{:else}<span class="soft">{label}</span><span>{tr('Belum ada jatah')}</span>{/if}
            <span class="hint">{tr('Semua host: {n}', { n: num(d.capacity[k] / div) })}</span>
          </div>
        {/each}
      </div>
      <p class="soft" style="margin-top: 16px">{tr('Tiap pengguna paling banyak {n} sandbox, masing-masing sampai {hours} jam.', { n: d.settings.per_user, hours: d.settings.max_hours })}</p>
    </section>
    <section bind:this={sec}>
      <div class="sec"><h2>{tr('Ukuran dan durasi')}</h2></div>
      <p class="soft" style="margin-bottom: 12px">{tr('Yang bisa dipilih saat membuat sandbox. Ukuran yang nonaktif hanya bisa dipakai admin. Perubahan tidak menyentuh sandbox yang sudah menyala.')}</p>
      {#if ferr && !o && !f}<p class="error" role="alert">{ferr}</p>{/if}
      {#each d.settings.sizes as s (s.name)}
        {@const name = sizeLabel(s.name)}
        {#if o?.old === s.name}{@render sizeForm()}
        {:else}
          <div class="tr fold" style="--cols: minmax(0, 1fr) auto auto">
            <span class="lead"><b>{name}</b><small>{s.vcpu} vCPU, {gibs(s.memory_mib)} RAM, {s.disk_gib} GiB disk</small></span>
            <label class="check"><input type="checkbox" checked={!s.off} disabled={busy} onchange={(e) => toggle(s, e.currentTarget)} /><span>{tr('Aktif untuk pengguna')}<span class="sr">, {name}</span></span></label>
            <span class="end">
              <button class="btn text sm" data-row={s.name} onclick={() => open({ ...s, old: s.name, name })} aria-label={tr('Ubah {name}', { name })}>{tr('Ubah')}</button>
              <button class="btn text sm danger" disabled={busy || d.settings.sizes.length < 2} onclick={() => removeSize(s)} aria-label={tr('Hapus {name}', { name })}>{tr('Hapus')}</button>
            </span>
          </div>
        {/if}
      {/each}
      {#if o?.old === ''}{@render sizeForm()}
      {:else if d.settings.sizes.length < 20}<div class="tr" style="--cols: auto"><button class="btn sm add" data-row="" onclick={() => open({ old: '', name: '', vcpu: 2, memory_mib: 4096, disk_gib: 20, off: false })}><Icon name="plus" />{tr('Tambah ukuran')}</button></div>{/if}
      {#if o?.old === null}
        <form class="edit" onsubmit={saveHours} onkeydown={(e) => e.key === 'Escape' && shut()}>
          <label class="field all">{tr('Pilihan durasi (jam)')}<input class="input" bind:value={o.hours} required autocomplete="off" /><span class="hint">{tr('Pisahkan dengan koma, misalnya 1, 4, 12. Paling lama {n} jam, mengikuti lama maksimum di Atur jatah.', { n: d.settings.max_hours })}</span></label>
          {@render formEnd()}
        </form>
      {:else}
        <div class="tr" style="--cols: minmax(0, 1fr) auto"><span><b>{tr('Pilihan durasi')}</b><small>{join(d.settings.hours.map((h) => tr('{n} jam', { n: h })))}</small></span><button class="btn text sm" data-row="null" onclick={() => open({ old: null, hours: d.settings.hours.join(', ') })} aria-label={tr('Ubah {name}', { name: tr('Pilihan durasi') })}>{tr('Ubah')}</button></div>
      {/if}
    </section>
    {#if d.all}
      <Search value={route.q.q ?? ''} label={tr('Cari nama, pemilik, atau host')} onsearch={(q) => replaceQuery({ q, page: '' })} />
      <section style="--cols: minmax(200px, 1fr) minmax(150px, 0.7fr) 190px 150px 90px">
        <div class="tr th"><span>{tr('Nama dan pemilik')}</span><span>{tr('Host')}</span><span>{tr('Keadaan')}</span><span>{tr('Waktu')}</span><span></span></div>
        {#each d.items as b (b.id)}
          <div class="tr fold">
            <span class="lead"><b>{b.name}</b><small>{b.owner || tr('akun sudah dihapus')}</small></span>
            <span><a href="#/hosts/{b.host_id}">{b.host}</a><small>{size(b)}</small></span>
            <Status kind={boxState(b)[0]} label={boxState(b)[1]} />
            <span>{left(b, clock.t)}{#if b.ports}<small>{tr('{n} port dibagikan', { n: b.ports })}</small>{/if}</span>
            <span class="end">{#if b.status !== 'stopping'}<button class="btn text sm danger" onclick={() => remove(b)} aria-label={tr('Hapus {name}', { name: b.name })}>{tr('Hapus')}</button>{/if}</span>
          </div>
        {:else}<p class="soft" style="padding-top: 14px">{tr('Tidak ada yang cocok dengan “{q}”.', { q: route.q.q })}</p>{/each}
        <Pager {d} label={tr('Halaman daftar sandbox')} link={(page) => href('/sandboxes', { ...route.q, page })} />
      </section>
    {:else if on}<p class="soft">{tr('Belum ada sandbox yang menyala.')}</p>{/if}
  {:else if !list.err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>

{#if f}
  <Modal title={tr('Atur jatah')} onclose={() => (f = null)}>
    <form class="stack" onsubmit={saveQuota}>
      <p>{tr('Batas untuk semua sandbox bersama-sama. Ini bukan ruang yang dikunci: runner tetap memakainya selama tidak ada sandbox. Isi 0 untuk mematikan sandbox.')}</p>
      <div class="cols" style="--min: 130px; gap: 16px">
        {#each PARTS as [k, label, div] (k)}
          <label class="field">{label}<input class="input" type="number" min="0" step={div > 1 ? 'any' : 1} bind:value={() => toUnit(f[k], div), (v) => (f[k] = fromUnit(v, div))} required /><span class="hint">{tr('Semua host: {n}', { n: num(d.capacity[k] / div) })}</span></label>
        {/each}
      </div>
      <div class="cols" style="--min: 200px; gap: 16px">
        <label class="field">{tr('Sandbox per pengguna')}<input class="input" type="number" min="1" max="100" bind:value={f.per_user} required /></label>
        <label class="field">{tr('Lama maksimum (jam)')}<input class="input" type="number" min="1" max="24" bind:value={f.max_hours} required /></label>
      </div>
      <p class="hint">{tr('Menurunkan jatah tidak menghentikan sandbox yang sudah menyala.')}</p>
      {#if ferr}<p class="error" role="alert">{ferr}</p>{/if}
      <div class="acts end"><button type="button" class="btn" onclick={() => (f = null)}>{tr('Batal')}</button><button class="btn main" disabled={busy}>{busy ? tr('Menyimpan…') : tr('Simpan jatah')}</button></div>
    </form>
  </Modal>
{/if}

{#snippet sizeForm()}
  <form class="edit" aria-label={o.old ? tr('Ubah {name}', { name: sizeLabel(o.old) }) : tr('Ukuran baru')} onsubmit={saveSize} onkeydown={(e) => e.key === 'Escape' && shut()}>
    <label class="field name">{tr('Nama')}<input class="input" bind:value={o.name} maxlength="24" pattern=".*\S.*" required autocomplete="off" /></label>
    <label class="field">vCPU<input class="input" type="number" min="1" max="32" bind:value={o.vcpu} required /></label>
    <label class="field">{tr('RAM (GiB)')}<input class="input" type="number" min="0.5" step="any" bind:value={() => toUnit(o.memory_mib, 1024), (v) => (o.memory_mib = fromUnit(v, 1024))} required /></label>
    <label class="field">{tr('Disk (GiB)')}<input class="input" type="number" min="5" bind:value={o.disk_gib} required /></label>
    {@render formEnd()}
  </form>
{/snippet}
{#snippet formEnd()}
  {#if ferr}<p class="error all" role="alert">{ferr}</p>{/if}
  <div class="acts all"><button class="btn main sm" disabled={busy}>{busy ? tr('Menyimpan…') : tr('Simpan')}</button><button type="button" class="btn sm" onclick={shut}>{tr('Batal')}</button></div>
{/snippet}

<style>
  .edit { display: grid; grid-template-columns: minmax(0, 2fr) repeat(3, minmax(0, 1fr)); gap: 14px; margin: 0 -22px; padding: 18px 22px 20px; background: var(--fill); }
  .edit .all { grid-column: 1 / -1; }
  .add { justify-self: start; }
  @container main (max-width: 760px) {
    .edit { grid-template-columns: repeat(3, minmax(0, 1fr)); margin: 0 -16px; padding: 16px; }
    .edit .name { grid-column: 1 / -1; }
  }
  .m { display: grid; gap: 4px; align-content: start; }
</style>
