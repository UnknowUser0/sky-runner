<script>
  // Admin: jatah semua sandbox dan siapa yang sedang memakainya.
  import { api } from '../lib/api.js'
  import { size } from '../lib/format.js'
  import { clock } from '../lib/clock.svelte.js'
  import { boxState, left } from '../lib/sandbox.js'
  import { fromUnit, toUnit } from '../lib/limits.js'
  import { pageNo, paged, qs } from '../lib/paged.svelte.js'
  import { href, replaceQuery, route } from '../lib/router.svelte.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import Head from '../lib/Head.svelte'
  import Meter from '../lib/Meter.svelte'
  import Modal from '../lib/Modal.svelte'
  import Pager from '../lib/Pager.svelte'
  import Search from '../lib/Search.svelte'
  import Status from '../lib/Status.svelte'
  import { num, tr } from '../lib/i18n.js'

  const list = paged(() => '/sandboxes' + qs({ q: route.q.q, page: pageNo() }), ['sandboxes', 'settings', 'hosts'], 30000)
  const d = $derived(list.d)
  const on = $derived(d && d.settings.vcpu && d.settings.memory_mib && d.settings.disk_gib)
  let err = $state('')
  let f = $state(null)
  let ferr = $state('')
  let busy = $state(false)

  const PARTS = [['vcpu', 'vCPU', 1], ['memory_mib', tr('RAM (GiB)'), 1024], ['disk_gib', tr('Disk (GiB)'), 1]]
  const edit = () => ((ferr = ''), (f = { ...d.settings }))
  async function save(e) {
    e.preventDefault()
    ferr = ''
    busy = true
    try {
      await api('PUT', '/sandboxes/settings', Object.fromEntries(Object.entries(f).map(([k, v]) => [k, Math.round(+v)])))
      f = null
      await list.reload()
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
  {:else if !list.err}<p class="soft">{tr('Memuat…')}</p>{/if}
</div>

{#if f}
  <Modal title={tr('Atur jatah')} onclose={() => (f = null)}>
    <form class="stack" onsubmit={save}>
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

<style>
  .m { display: grid; gap: 4px; align-content: start; }
</style>
