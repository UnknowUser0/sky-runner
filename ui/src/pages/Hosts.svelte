<script>
  import { get, post } from '../lib/api.js'
  import { ago, clock, duration, gib } from '../lib/format.js'
  import { route, go, href, replaceQuery } from '../lib/router.svelte.js'
  import Status from '../lib/Status.svelte'
  import SlotMap from '../lib/SlotMap.svelte'
  import Drawer from '../lib/Drawer.svelte'
  import Modal from '../lib/Modal.svelte'
  import CopyField from '../lib/CopyField.svelte'

  let hosts = $state([])
  let jobs = $state([])
  let loaded = $state(false)
  let err = $state('')
  let q = $state('')
  let sort = $state('name')
  let add = $state(null) // { command, id, state, name }
  let revoke = $state(null)
  let confirmText = $state('')

  async function load() {
    try {
      ;[hosts, jobs] = await Promise.all([get('/hosts'), get('/jobs')])
      err = ''
    } catch (e) {
      err = e.message
    }
    loaded = true
  }
  $effect(() => {
    load()
    const t = setInterval(load, 10000)
    return () => clearInterval(t)
  })

  const shown = $derived(
    hosts
      .filter((h) => h.name.toLowerCase().includes(q.toLowerCase()))
      .toSorted((a, b) =>
        sort === 'load' ? b.used_vcpu / (b.vcpu || 1) - a.used_vcpu / (a.vcpu || 1)
        : sort === 'beat' ? new Date(b.last_heartbeat ?? 0) - new Date(a.last_heartbeat ?? 0)
        : a.name.localeCompare(b.name)),
  )
  const totals = $derived({ v: hosts.reduce((n, h) => n + h.vcpu, 0), u: hosts.reduce((n, h) => n + h.used_vcpu, 0) })
  const current = $derived(route.seg[1] ? hosts.find((h) => h.id === route.seg[1]) : null)
  const hostJobs = $derived(current ? jobs.filter((j) => j.host === current.name).slice(0, 8) : [])

  async function act(h, what) {
    try {
      await post(`/hosts/${h.id}/${what}`)
      await load()
    } catch (e) {
      err = e.message
    }
  }

  // Tambah host: modal terbuka dari ?add=1 (tombol, palet, atau tautan).
  $effect(() => {
    if (route.q.add && !add) newHost()
  })
  async function newHost() {
    try {
      const r = await post('/hosts')
      add = { command: r.command, id: r.id, state: 'waiting', name: '' }
      poll(r.id)
    } catch (e) {
      err = e.message
      replaceQuery({ add: '' })
    }
  }
  function closeAdd() {
    add = null
    replaceQuery({ add: '' })
  }
  async function poll(id) {
    while (add && add.id === id && !['online', 'expired', 'revoked'].includes(add.state)) {
      await new Promise((r) => setTimeout(r, 3000))
      if (!add || add.id !== id) return
      try {
        const s = await get('/hosts/join/' + id)
        add = { ...add, state: s.state, name: s.host_name ?? '' }
      } catch {}
    }
    if (add?.state === 'online') load()
  }
  const stateText = {
    waiting: 'Menunggu perintah dijalankan di mesin host.',
    registered: 'Agent terdaftar dan mengunduh base image. Ini bisa beberapa menit.',
    online: 'Host online dan siap menerima job.',
    expired: 'Token kedaluwarsa. Tutup jendela ini lalu klik Tambah host lagi.',
    revoked: 'Host dicabut.',
  }
  const stateTone = { waiting: 'queued', registered: 'queued', online: 'active', expired: 'failed', revoked: 'failed' }

  async function doRevoke() {
    try {
      await post(`/hosts/${revoke.id}/revoke`)
      revoke = null
      confirmText = ''
      await load()
    } catch (e) {
      err = e.message
    }
  }
</script>

<div class="page">
  <div class="pagehead">
    <div><h1>Host</h1><p class="soft">{hosts.length} host, {totals.u} dari {totals.v} vCPU terpakai.</p></div>
    <div class="tools">
      <input class="input" style="width:200px" type="search" bind:value={q} placeholder="Cari host" aria-label="Cari host" />
      <select class="select" style="width:auto" bind:value={sort} aria-label="Urutkan">
        <option value="name">Urut nama</option><option value="load">Urut beban</option><option value="beat">Urut heartbeat</option>
      </select>
      <a class="btn primary" href={href('/hosts', { add: 1 })}>Tambah host</a>
    </div>
  </div>
  {#if err}<p class="error" role="alert">{err}</p>{/if}

  {#if loaded && shown.length === 0}
    <p class="empty">{hosts.length ? `Tidak ada host bernama “${q}”.` : 'Belum ada host. Klik Tambah host untuk mendapat satu perintah yang dijalankan di mesin ber-KVM.'}</p>
  {:else}
    <div class="rows">
      <div class="row head hostrow"><span>Nama</span><span>vCPU terpakai</span><span class="r">VM</span><span class="r">RAM</span><span class="r">Heartbeat</span></div>
      {#each shown as h (h.id)}
        <a class="row hostrow" href={'#/hosts/' + h.id} aria-current={route.seg[1] === h.id ? 'true' : undefined}>
          <span class="name"><b>{h.name}</b><Status status={h.status} /></span>
          <span class="cap"><SlotMap total={h.vcpu} used={h.used_vcpu} state={h.status} /><small class="soft">{h.used_vcpu} dari {h.vcpu}</small></span>
          <span class="r">{h.active_vms}</span>
          <span class="r">{gib(h.memory_mib)} GiB</span>
          <span class="r soft">{ago(h.last_heartbeat)}</span>
        </a>
      {/each}
    </div>
  {/if}
</div>

{#if route.seg[1] && loaded}
  {#if current}
    <Drawer title={current.name} sub="{current.id}, agent {current.agent_version}" onclose={() => go('/hosts')}>
      <section class="blk">
        <Status status={current.status} />
        <SlotMap total={current.vcpu} used={current.used_vcpu} state={current.status} size={16} />
        <p class="soft">{current.used_vcpu} dari {current.vcpu} vCPU dipakai oleh {current.active_vms} VM.</p>
        {#if current.status === 'draining'}<p class="soft">Host ini tidak menerima job baru. VM yang berjalan dibiarkan selesai.</p>{/if}
        {#if current.status === 'unhealthy'}<p class="error">Tidak ada heartbeat sejak {clock(current.last_heartbeat)}. Cek service <code>sky-agent</code> di mesinnya.</p>{/if}
      </section>
      <dl class="defs">
        <dt>RAM</dt><dd>{gib(current.memory_mib)} GiB</dd>
        <dt>Disk</dt><dd>{current.disk_gib} GiB</dd>
        <dt>Heartbeat</dt><dd>{ago(current.last_heartbeat)}</dd>
        <dt>ID</dt><dd class="mono">{current.id}</dd>
      </dl>
      {#if current.info && current.info.cpu_model !== undefined}
        {@const i = current.info}
        <section>
          <h3>Mesin</h3>
          <dl class="defs" style="margin-top:10px">
            {#if i.hostname}<dt>Hostname</dt><dd>{i.hostname}</dd>{/if}
            {#if i.os}<dt>Sistem operasi</dt><dd>{i.os}</dd>{/if}
            {#if i.kernel}<dt>Kernel</dt><dd class="mono">{i.kernel}</dd>{/if}
            {#if i.cpu_model}<dt>CPU</dt><dd>{i.cpu_model}, {i.cpu_threads} thread ({i.arch})</dd>{/if}
            {#if i.memory_total_mib}<dt>RAM fisik</dt><dd>{gib(i.memory_total_mib)} GiB</dd>{/if}
            {#if i.disk_total_gib}<dt>Disk</dt><dd>{i.disk_free_gib} GiB kosong dari {i.disk_total_gib} GiB</dd>{/if}
            <dt>KVM</dt><dd>{i.kvm ? 'tersedia' : 'tidak ada, VM tidak bisa jalan'}</dd>
            {#if i.uptime_sec}<dt>Menyala</dt><dd>{duration(new Date(Date.now() - i.uptime_sec * 1000))}</dd>{/if}
          </dl>
          <p class="hint" style="margin-top:8px">Kapasitas VM di atas sudah dikurangi cadangan host. Angka ini diperbarui otomatis tiap heartbeat.</p>
        </section>
      {/if}
      {#if current.status !== 'revoked'}
        <div class="tools">
          {#if current.status === 'draining'}
            <button class="btn" onclick={() => act(current, 'undrain')}>Buka kembali</button>
          {:else}
            <button class="btn" onclick={() => act(current, 'drain')}>Kosongkan host</button>
          {/if}
          <button class="btn danger" onclick={() => (revoke = current)}>Cabut host</button>
        </div>
      {/if}
      <section>
        <h3>Job terbaru di host ini</h3>
        {#if hostJobs.length === 0}
          <p class="empty" style="padding-block:12px">Belum ada job di antara 100 job terakhir.</p>
        {:else}
          <div class="rows" style="margin-top:10px">
            {#each hostJobs as j}
              <a class="row jr" href={'#/jobs/' + j.id}><span><span class="mono">#{j.id}</span> {j.repo}</span><Status status={j.conclusion || j.status} /></a>
            {/each}
          </div>
        {/if}
      </section>
    </Drawer>
  {:else}
    <Drawer title="Host tidak ditemukan" onclose={() => go('/hosts')}><p>Tidak ada host dengan ID <code>{route.seg[1]}</code>. Mungkin sudah dicabut dan dihapus.</p></Drawer>
  {/if}
{/if}

{#if add}
  <Modal title="Tambah host" onclose={closeAdd}>
    <p class="soft">Jalankan sebagai root di mesin Linux ber-KVM. Token berlaku 1 jam dan hanya bisa dipakai sekali. Biarkan jendela ini terbuka sampai host online.</p>
    <CopyField label="Perintah pemasangan" value={add.command} multiline />
    <p class="state" aria-live="polite"><Status status={stateTone[add.state] ?? 'queued'} bare />{stateText[add.state] ?? add.state}{add.name ? ` (${add.name})` : ''}</p>
    {#if add.state === 'online'}<button class="btn primary" onclick={closeAdd}>Selesai</button>{/if}
  </Modal>
{/if}

{#if revoke}
  <Modal title="Cabut host {revoke.name}" onclose={() => { revoke = null; confirmText = '' }}>
    <p class="soft">VM yang masih berjalan di host ini ditandai gagal dan tokennya dicabut. Hentikan service <code>sky-agent</code> di mesinnya setelah ini. Ketik nama host untuk mengonfirmasi.</p>
    <input class="input" bind:value={confirmText} placeholder={revoke.name} aria-label="Ketik nama host untuk konfirmasi" />
    <button class="btn danger" disabled={confirmText !== revoke.name} onclick={doRevoke}>Cabut {revoke.name}</button>
  </Modal>
{/if}

<style>
  .hostrow { grid-template-columns: minmax(150px, 1.2fr) 2fr 60px 90px 110px; }
  .name { display: grid; gap: 2px; }
  .cap { display: grid; gap: 4px; }
  .cap small { font-size: 13px; }
  .r { text-align: right; }
  a.row[aria-current='true'] { background: color-mix(in srgb, var(--cobalt) 9%, transparent); }
  .blk { display: grid; gap: 12px; }
  h3 { font-size: 15px; }
  .jr { grid-template-columns: 1fr auto; }
  .state { display: flex; align-items: center; gap: 10px; }
  @media (max-width: 720px) {
    .hostrow { grid-template-columns: 1fr auto; gap: 6px 12px; }
    .hostrow.head { display: none; }
    .hostrow .cap { grid-column: 1 / -1; grid-row: 2; }
    .hostrow > :nth-child(n + 3) { display: none; }
  }
</style>
