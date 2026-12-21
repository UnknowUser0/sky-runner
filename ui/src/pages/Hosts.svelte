<script>
  import { get, post } from '../lib/api.js'
  import { ago, tone } from '../lib/format.js'
  import Header from '../lib/Header.svelte'
  import Toolbar from '../lib/Toolbar.svelte'
  import Search from '../lib/Search.svelte'
  import Icon from '../lib/Icon.svelte'
  import Modal from '../lib/Modal.svelte'
  import CopyField from '../lib/CopyField.svelte'

  let hosts = $state([])
  let q = $state('')
  let sort = $state('name')
  let view = $state('grid')
  let err = $state('')
  let menu = $state(null)
  let add = $state(null) // { command, id, state }
  let revoke = $state(null)
  let confirmText = $state('')

  async function load() {
    try {
      hosts = await get('/hosts')
      err = ''
    } catch (e) {
      err = e.message
    }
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
        sort === 'load'
          ? b.used_vcpu / (b.vcpu || 1) - a.used_vcpu / (a.vcpu || 1)
          : sort === 'beat'
            ? new Date(b.last_heartbeat ?? 0) - new Date(a.last_heartbeat ?? 0)
            : a.name.localeCompare(b.name),
      ),
  )
  const totalV = $derived(hosts.reduce((n, h) => n + h.vcpu, 0))

  async function act(h, what) {
    menu = null
    try {
      await post(`/hosts/${h.id}/${what}`)
      await load()
    } catch (e) {
      err = e.message
    }
  }

  async function newHost() {
    try {
      const r = await post('/hosts')
      add = { command: r.command, id: r.id, state: 'waiting', name: '' }
      poll(r.id)
    } catch (e) {
      err = e.message
    }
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
    waiting: 'Menunggu perintah dijalankan di mesin host…',
    registered: 'Agent terdaftar, mengunduh base image (bisa beberapa menit)…',
    online: 'Host online dan siap menerima job.',
    expired: 'Token kedaluwarsa. Buat perintah baru.',
    revoked: 'Host dicabut.',
  }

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

<svelte:window onclick={() => (menu = null)} />

<Header title="Hosts">
  <Search bind:value={q} placeholder="Cari host…" />
  <button class="btn primary" onclick={newHost}><Icon name="plus" size={14} />Tambah</button>
</Header>
{#if err}<p class="error" role="alert">{err}</p>{/if}

<Toolbar count={shown.length} noun={hosts.length === 1 ? 'Host' : 'Hosts'} sorts={[['name', 'Nama'], ['load', 'Beban'], ['beat', 'Aktivitas terakhir']]} bind:sort bind:view />
<p class="hint cap" aria-live="polite">{totalV} vCPU terdaftar</p>

{#if shown.length === 0}
  <div class="card empty">
    {hosts.length ? 'Tidak ada host yang cocok.' : 'Belum ada host. Klik “Tambah” untuk mendapatkan perintah pemasangan satu baris.'}
  </div>
{:else if view === 'grid'}
  <div class="grid">
    {#each shown as h (h.id)}
      <article class="card hcard">
        <header>
          <h3>{h.name}</h3>
          <div class="mwrap">
            <button class="btn small ghost" aria-label="Aksi host" aria-haspopup="menu" aria-expanded={menu === h.id} onclick={(e) => { e.stopPropagation(); menu = menu === h.id ? null : h.id }}><Icon name="more" /></button>
            {#if menu === h.id}
              <div class="menu card" role="menu">
                {#if h.status === 'draining'}
                  <button role="menuitem" onclick={() => act(h, 'undrain')}>Buka kembali (undrain)</button>
                {:else if h.status !== 'revoked'}
                  <button role="menuitem" onclick={() => act(h, 'drain')}>Kosongkan (drain)</button>
                {/if}
                {#if h.status !== 'revoked'}<button role="menuitem" class="bad" onclick={() => { revoke = h; menu = null }}>Cabut host</button>{/if}
              </div>
            {/if}
          </div>
        </header>
        <div class="preview">
          <span class="tile" title="{h.active_vms} VM"><Icon name="server" size={16} /></span>
          <span class="tile t2"><b>{h.active_vms}</b><small>VM</small></span>
          <span class="tile t2"><b>{h.used_vcpu}/{h.vcpu}</b><small>vCPU</small></span>
        </div>
        <footer>
          <span class="dot {tone(h.status)}"></span>{h.status}<span class="sepd">·</span>{Math.round(h.memory_mib / 1024)} GiB RAM<span class="sepd">·</span>{ago(h.last_heartbeat)}
        </footer>
      </article>
    {/each}
  </div>
{:else}
  <div class="card table-wrap">
    <table>
      <thead><tr><th>Nama</th><th>Status</th><th>VM</th><th>vCPU</th><th>RAM</th><th>Agent</th><th>Heartbeat</th></tr></thead>
      <tbody>
        {#each shown as h (h.id)}
          <tr>
            <td>{h.name}</td>
            <td><span class="badge {tone(h.status)}"><span class="dot {tone(h.status)}"></span>{h.status}</span></td>
            <td>{h.active_vms}</td><td>{h.used_vcpu}/{h.vcpu}</td><td>{Math.round(h.memory_mib / 1024)} GiB</td>
            <td class="mono muted">{h.agent_version}</td><td class="muted">{ago(h.last_heartbeat)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

{#if add}
  <Modal title="Tambah host" onclose={() => (add = null)}>
    <p class="muted">Jalankan di mesin Linux ber-KVM sebagai root. Token berlaku 1 jam dan hanya bisa dipakai sekali.</p>
    <CopyField label="Perintah pemasangan" value={add.command} multiline />
    <p class="status" aria-live="polite"><span class="dot {tone(add.state)}"></span>{stateText[add.state] ?? add.state}{add.name ? ` (${add.name})` : ''}</p>
  </Modal>
{/if}

{#if revoke}
  <Modal title="Cabut host {revoke.name}" onclose={() => { revoke = null; confirmText = '' }}>
    <p class="muted">VM yang berjalan di host ini ditandai gagal dan token dicabut. Hentikan service <code>sky-agent</code> di mesinnya setelah ini. Ketik nama host untuk konfirmasi.</p>
    <input class="input" bind:value={confirmText} placeholder={revoke.name} aria-label="Konfirmasi nama host" />
    <button class="btn danger" disabled={confirmText !== revoke.name} onclick={doRevoke}>Cabut host</button>
  </Modal>
{/if}

<style>
  .cap { margin: -8px 0 12px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 14px; }
  .hcard { display: flex; flex-direction: column; height: 287px; padding: 14px; gap: 12px; transition: border-color 120ms; }
  .hcard:hover { border-color: rgba(255, 255, 255, 0.2); }
  .hcard header { display: flex; justify-content: space-between; align-items: center; }
  h3 { font-size: 14px; font-weight: 600; }
  .ghost { border-color: transparent; color: var(--muted); }
  .mwrap { position: relative; }
  .menu { position: absolute; right: 0; top: 30px; z-index: 5; min-width: 200px; padding: 4px; display: grid; }
  .menu button { background: transparent; border: 0; color: var(--text); font: inherit; font-size: 13px; text-align: left; padding: 7px 10px; border-radius: 4px; cursor: pointer; }
  .menu button:hover { background: rgba(255, 255, 255, 0.06); }
  .menu .bad { color: var(--danger); }
  .preview {
    flex: 1; border-radius: 6px; background-color: #15131f;
    background-image: radial-gradient(rgba(255, 255, 255, 0.08) 1px, transparent 1px); background-size: 12px 12px;
    display: flex; align-items: center; justify-content: center; gap: 10px;
  }
  .tile { width: 36px; height: 36px; border-radius: 6px; background: var(--surface-2); border: 1px solid var(--border); display: grid; place-items: center; color: var(--muted); }
  .tile.t2 { width: auto; min-width: 64px; padding: 0 10px; display: flex; flex-direction: column; justify-content: center; align-items: center; height: 44px; line-height: 1.1; }
  .tile b { font-size: 14px; font-weight: 600; color: var(--text); }
  .tile small { font-size: 10px; color: var(--muted); }
  footer { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--muted); }
  .sepd { opacity: 0.6; }
  .status { display: flex; align-items: center; gap: 8px; font-size: 14px; }
</style>
