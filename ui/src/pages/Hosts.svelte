<script>
  import { live } from '../lib/live.js'
  import Select from '../lib/Select.svelte'
  import { get, post, api } from '../lib/api.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import { ago, clock, copy, duration, gib } from '../lib/format.js'
  import { route, go, href, replaceQuery } from '../lib/router.svelte.js'
  import Status from '../lib/Status.svelte'
  import SlotMap from '../lib/SlotMap.svelte'
  import Drawer from '../lib/Drawer.svelte'
  import Modal from '../lib/Modal.svelte'

  let hosts = $state([])
  let jobs = $state([])
  let loaded = $state(false)
  let err = $state('')
  let q = $state('')
  let sort = $state('name')
  let add = $state(null) // { stage: 'name' } lalu { command, id, state, name }
  let newName = $state('')
  let nameErr = $state('')
  let creating = $state(false)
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
    return live(['hosts', 'jobs'], load, 30000)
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
  function newHost() {
    newName = ''
    nameErr = ''
    add = { stage: 'name' }
  }
  async function createToken(e) {
    e.preventDefault()
    nameErr = ''
    creating = true
    try {
      const r = await post('/hosts', { name: newName.trim() })
      add = { command: r.command, register: r.register_command, id: r.id, state: 'waiting', name: newName.trim(), until: Date.now() + (r.expires_in ?? 3600) * 1000 }
      poll(r.id)
    } catch (x) {
      nameErr = x.message
    } finally {
      creating = false
    }
  }
  async function removeHost(h) {
    if (!(await confirmDialog({ title: 'Hapus host?', message: `${h.name} dihapus sepenuhnya beserta riwayat VM-nya. Nama ini bisa dipakai host baru.`, action: 'Hapus', danger: true }))) return
    try {
      await api('DELETE', '/hosts/' + h.id)
      go('/hosts')
      await load()
    } catch (e) {
      err = e.message
    }
  }
  let now = $state(Date.now())
  $effect(() => {
    if (!add) return
    const t = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(t)
  })
  const left = $derived.by(() => {
    const sec = Math.max(0, Math.floor(((add?.until ?? 0) - now) / 1000))
    return String(Math.floor(sec / 60)).padStart(2, '0') + ':' + String(sec % 60).padStart(2, '0')
  })
  let copied = $state(false)
  let mode = $state('install') // 'install' mesin baru, 'register' mesin yang sudah punya sky-agent
  const cmd = $derived(mode === 'register' ? add?.register : add?.command)
  async function copyCmd() {
    await copy(cmd)
    copied = true
    setTimeout(() => (copied = false), 1500)
  }
  // Langkah aktif: 1 salin, 2 jalankan, 3 tunggu agent online.
  const step = $derived(add?.state === 'online' ? 4 : add?.state === 'registered' ? 3 : 2)
  const failed = $derived(add && ['expired', 'revoked'].includes(add.state))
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
      <Select auto bind:value={sort} label="Urutkan" options={[{ value: 'name', label: 'Urut nama' }, { value: 'load', label: 'Urut beban' }, { value: 'beat', label: 'Urut heartbeat' }]} />
      <a class="btn primary" href={href('/hosts', { add: 1 })}>Tambah host</a>
    </div>
  </div>
  {#if err}<p class="error" role="alert">{err}</p>{/if}

  {#if loaded && shown.length === 0}
    <p class="empty">{hosts.length ? `Tidak ada host bernama “${q}”.` : 'Belum ada host. Klik Tambah host untuk mendapat satu perintah yang dijalankan di mesin ber-KVM.'}</p>
  {:else}
    <div class="rows">
      <div class="row head hostrow"><span>Nama</span><span>vCPU terpakai</span><span class="r">VM</span><span class="r">RAM terpakai</span><span class="r">Heartbeat</span></div>
      {#each shown as h (h.id)}
        <a class="row hostrow" href={'#/hosts/' + h.id} aria-current={route.seg[1] === h.id ? 'true' : undefined}>
          <span class="name"><b>{h.name}</b><Status status={h.status} /></span>
          <span class="cap"><SlotMap total={h.vcpu} used={h.used_vcpu} state={h.status} /><small class="soft">{h.used_vcpu} dari {h.vcpu}</small></span>
          <span class="r">{h.active_vms}</span>
          <span class="r">{gib(h.used_memory_mib)} / {gib(h.memory_mib)} GiB</span>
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
        <dt>RAM untuk VM</dt><dd>{gib(current.used_memory_mib)} GiB terpakai dari {gib(current.memory_mib)} GiB</dd>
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
          {#if i.memory_total_mib}
            <p class="hint" style="margin-top:8px">Dari {i.cpu_threads} vCPU dan {gib(i.memory_total_mib)} GiB RAM fisik, {i.cpu_threads - current.vcpu} vCPU dan {gib(i.memory_total_mib - current.memory_mib)} GiB disisihkan untuk sistem host (<code>SKY_RESERVED_VCPU</code> dan <code>SKY_RESERVED_MEMORY_MIB</code> di <code>/etc/sky-runner/agent.env</code>, lalu <code>sky-agent restart</code>). Kapasitas VM diperbarui tiap heartbeat.</p>
          {/if}
        </section>
      {/if}
      {#if current.status === 'revoked'}
        <div class="tools"><button class="btn danger" onclick={() => removeHost(current)}>Hapus host</button></div>
      {:else}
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

{#if add?.stage === 'name'}
  <Modal title="Tambah host" onclose={closeAdd}>
    <form onsubmit={createToken} class="nameform">
      <label class="field">Nama host
        <input class="input mono" bind:value={newName} required maxlength="63" pattern="[a-z0-9][a-z0-9._\-]*" placeholder="kvm-sg-01" autocomplete="off" />
        <span class="hint">Nama ini yang tampil di konsol, apa pun nama mesinnya. Huruf kecil, angka, titik, minus, garis bawah.</span>
      </label>
      {#if nameErr}<p class="error" role="alert">{nameErr}</p>{/if}
      <div class="foot"><button type="button" class="btn" onclick={closeAdd}>Batal</button><button class="btn primary" disabled={creating}>{creating ? 'Membuat…' : 'Buat perintah'}</button></div>
    </form>
  </Modal>
{:else if add}
  <Modal title="Tambah host" onclose={closeAdd}>
    <p class="soft lead">Pasang agent di satu mesin Linux. Perintah ini sekali pakai dan mendaftarkan mesin ke controller.</p>
    <div class="chips" role="group" aria-label="Cara pemasangan">
      <button class="chip" aria-pressed={mode === 'install'} onclick={() => (mode = 'install')}>Mesin baru</button>
      <button class="chip" aria-pressed={mode === 'register'} onclick={() => (mode = 'register')}>Sudah ada sky-agent</button>
    </div>
    {#if mode === 'register'}<p class="hint reg">Hanya mendaftarkan mesin ini ke controller lalu me-restart service <code>sky-agent</code>. Tidak mengunduh atau memasang ulang apa pun.</p>{/if}
    <ul class="reqs" aria-label="Syarat mesin"><li>Linux x86_64</li><li>KVM aktif (<code>/dev/kvm</code>)</li><li>Akses root</li></ul>

    <div class="term">
      <div class="tbar">
        <span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>
        <span class="tname">root@mesin-anda</span>
        <button class="tcopy" onclick={copyCmd} aria-label="Salin perintah pemasangan">{copied ? 'Tersalin' : 'Salin'}</button>
      </div>
      <pre class="tbody"><span class="ps" aria-hidden="true">$ </span>{cmd}</pre>
    </div>

    <ol class="steps" aria-label="Langkah pemasangan">
      <li class:done={step > 1} class:on={step === 1}><span class="n">{step > 1 ? '✓' : '1'}</span>Salin perintah</li>
      <li class:done={step > 2} class:on={step === 2}><span class="n">{step > 2 ? '✓' : '2'}</span>Jalankan di mesin</li>
      <li class:done={step > 3} class:on={step === 3}><span class="n">{step > 3 ? '✓' : '3'}</span>Host online</li>
    </ol>

    <div class="status" class:ok={add.state === 'online'} class:bad={failed} aria-live="polite">
      {#if add.state === 'online'}<Status status="active" bare />
      {:else if failed}<Status status="failed" bare />
      {:else}<span class="pulse" aria-hidden="true"></span>{/if}
      <span>{stateText[add.state] ?? add.state}{add.name ? ` (${add.name})` : ''}</span>
    </div>

    <div class="foot">
      <span class="hint">{failed ? 'Token tidak berlaku lagi.' : add.state === 'online' ? '' : `Token berlaku ${left} lagi. Biarkan jendela ini terbuka.`}</span>
      {#if add.state === 'online'}<button class="btn primary" onclick={closeAdd}>Selesai</button>{:else}<button class="btn" onclick={closeAdd}>Tutup</button>{/if}
    </div>
  </Modal>
{/if}

{#if revoke}
  <Modal title="Cabut host {revoke.name}" onclose={() => { revoke = null; confirmText = '' }}>
    <p class="soft">VM yang masih berjalan di host ini ditandai gagal dan tokennya dicabut. Di mesinnya, jalankan <code>sudo sky-agent unregister</code> untuk mematikan service dan menghapus kredensial. Ketik nama host untuk mengonfirmasi.</p>
    <input class="input" bind:value={confirmText} placeholder={revoke.name} aria-label="Ketik nama host untuk konfirmasi" />
    <button class="btn danger" disabled={confirmText !== revoke.name} onclick={doRevoke}>Cabut {revoke.name}</button>
  </Modal>
{/if}

<style>
  .nameform { display: grid; gap: 16px; }
  .hostrow { grid-template-columns: minmax(150px, 1.2fr) 2fr 60px 130px 110px; }
  .name { display: grid; gap: 2px; }
  .cap { display: grid; gap: 4px; }
  .cap small { font-size: 13px; }
  .r { text-align: right; }
  a.row[aria-current='true'] { background: color-mix(in srgb, var(--cobalt) 9%, transparent); }
  .blk { display: grid; gap: 12px; }
  h3 { font-size: 15px; }
  .jr { grid-template-columns: 1fr auto; }
  .lead, .reg { margin: 0; }
  .reqs { display: flex; gap: 8px; flex-wrap: wrap; list-style: none; margin: 0; padding: 0; }
  .reqs li { padding: 3px 10px; border: 1px solid var(--rule-strong); border-radius: 99px; font-size: 13px; }
  .term { border: 1px solid var(--ink); background: #0b100d; color: #dfe8dc; }
  .tbar { display: flex; align-items: center; gap: 10px; padding: 8px 10px; border-bottom: 1px solid #26332b; }
  .dots { display: flex; gap: 5px; }
  .dots i { width: 9px; height: 9px; border-radius: 50%; background: #3a4a40; }
  .tname { flex: 1; font: 12.5px 'IBM Plex Mono', monospace; color: #8fa196; }
  .tcopy { background: transparent; color: #dfe8dc; border: 1px solid #46544a; border-radius: 4px; padding: 3px 12px; font: inherit; font-size: 13px; cursor: pointer; }
  .tcopy:hover { border-color: #dfe8dc; }
  .tbody { margin: 0; padding: 14px 14px 16px; font: 13px/1.6 'IBM Plex Mono', monospace; white-space: pre-wrap; overflow-wrap: anywhere; }
  .ps { color: #8399ff; user-select: none; }
  .steps { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; list-style: none; margin: 0; padding: 0; counter-reset: x; }
  .steps li { display: flex; align-items: center; gap: 8px; padding-top: 10px; border-top: 3px solid var(--rule); color: var(--soft); font-size: 13.5px; transition: color 200ms, border-color 200ms; }
  .steps li.on { color: var(--ink); border-top-color: var(--cobalt); font-weight: 600; }
  .steps li.done { color: var(--ink); border-top-color: var(--cobalt); }
  .n { width: 22px; height: 22px; flex: none; display: grid; place-items: center; border: 1.5px solid currentColor; border-radius: 50%; font-size: 12px; }
  .done .n { background: var(--cobalt); border-color: var(--cobalt); color: var(--cobalt-ink); }
  .status { display: flex; align-items: center; gap: 12px; padding: 12px 14px; background: color-mix(in srgb, var(--ink) 5%, transparent); border-left: 3px solid var(--amber); }
  .status.ok { border-left-color: var(--cobalt); }
  .status.bad { border-left-color: var(--red); }
  .pulse { width: 10px; height: 10px; flex: none; border-radius: 50%; background: var(--amber); animation: pulse 1.4s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: 0.25; transform: scale(0.7); } }
  .foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  @media (prefers-reduced-motion: reduce) { .pulse { animation: none; } }
  @media (max-width: 720px) {
    .hostrow { grid-template-columns: 1fr auto; gap: 6px 12px; }
    .hostrow.head { display: none; }
    .hostrow .cap { grid-column: 1 / -1; grid-row: 2; }
    .hostrow > :nth-child(n + 3) { display: none; }
  }
</style>
