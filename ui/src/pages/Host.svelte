<script>
  import { live } from '../lib/live.js'
  import { get, post, api } from '../lib/api.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import { ago, clock, duration, gib, jobState } from '../lib/format.js'
  import { go } from '../lib/router.svelte.js'
  import { hostWeather } from '../lib/weather.js'
  import Head from '../lib/Head.svelte'
  import Modal from '../lib/Modal.svelte'
  import NotFound from '../lib/NotFound.svelte'
  import Status from '../lib/Status.svelte'

  let { id, fleet, reload } = $props()
  let jobs = $state([])
  let err = $state('')
  let revoking = $state(false)
  let typed = $state('')
  const h = $derived(fleet.hosts?.find((x) => x.id === id))
  const w = $derived(h && hostWeather(h))
  const i = $derived(h?.info?.cpu_model !== undefined ? h.info : null)

  async function load() {
    try {
      jobs = await get('/jobs?limit=500')
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['jobs'], load, 30000)
  })
  const mine = $derived(h ? jobs.filter((j) => j.host === h.name) : [])

  // Blok selebar vCPU tiap VM. VM tanpa job (sedang disiapkan atau baru selesai) digabung.
  const blocks = $derived.by(() => {
    if (!h) return []
    let left = h.used_vcpu
    const out = []
    for (const j of mine.filter((j) => ['running', 'queued'].includes(j.status) && j.vcpu > 0).toSorted((a, b) => b.vcpu - a.vcpu)) {
      if (j.vcpu > left) continue
      left -= j.vcpu
      out.push({ n: j.vcpu, j })
    }
    if (left > 0) out.push({ n: left })
    return out
  })
  const free = $derived(h ? Math.max(0, h.vcpu - h.used_vcpu) : 0)

  async function act(fn) {
    err = ''
    try {
      await fn()
      await reload()
      return true
    } catch (e) {
      err = e.message
    }
  }
  async function remove() {
    if (!(await confirmDialog({ title: 'Hapus host?', message: `${h.name} dihapus beserta riwayat VM-nya. Nama ini bisa dipakai host baru.`, action: 'Hapus host', danger: true }))) return
    if (await act(() => api('DELETE', '/hosts/' + id))) go('/hosts')
  }
  async function revoke() {
    revoking = false
    typed = ''
    await act(() => post(`/hosts/${id}/revoke`))
  }
</script>

{#if h}
  <div class="body">
    <Head title={h.name} sub="{w.text}. {h.used_vcpu} dari {h.vcpu} vCPU dipakai oleh {h.active_vms} VM, kabar terakhir {ago(h.last_heartbeat)}." back={['#/hosts', 'Semua host']}>
      {#if h.status === 'revoked'}
        <button class="btn danger" onclick={remove}>Hapus host</button>
      {:else}
        {#if h.status === 'draining'}<button class="btn" onclick={() => act(() => post(`/hosts/${id}/undrain`))}>Buka kembali</button>
        {:else}<button class="btn" onclick={() => act(() => post(`/hosts/${id}/drain`))}>Kosongkan</button>{/if}
        <button class="btn danger" onclick={() => (revoking = true)}>Cabut host</button>
      {/if}
    </Head>
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    {#if h.status === 'unhealthy'}<div class="note bad"><p><b>Tidak ada kabar sejak {clock(h.last_heartbeat)}.</b> Periksa daya dan jaringannya, lalu cek layanan <code>sky-agent</code> di mesin itu.</p></div>{/if}
    {#if h.status === 'draining'}<div class="note"><p><b>Host ini sedang dikosongkan.</b> Job baru tidak dikirim ke sini. VM yang berjalan dibiarkan selesai.</p></div>{/if}

    <section>
      <div class="sec"><h2>Isi host</h2></div>
      <div class="scroll"><div class="slots" style:--n={h.vcpu}>
        {#each blocks as b}
          {#if b.j}
            <a href={'#/jobs/' + b.j.id} style:--w={b.n} aria-label="{b.j.repo}, {b.n} vCPU"><b>{b.j.repo.split('/').at(-1)}</b><span>{b.j.started_at ? duration(b.j.started_at) : 'disiapkan'}</span></a>
          {:else}<span class="other" style:--w={b.n}><b>VM lain</b><span>{b.n} vCPU</span></span>{/if}
        {/each}
        {#each { length: free }}<i></i>{/each}
      </div></div>
      <p class="soft" style="margin-top: 12px">Lebar blok sesuai jumlah vCPU. Blok pucat masih kosong.</p>
    </section>

    <div class="cols" style="--min: 360px">
      <section>
        <div class="sec"><h2>Mesin</h2></div>
        <dl class="defs">
          <dt>RAM untuk VM</dt><dd>{gib(h.used_memory_mib)} dari {gib(h.memory_mib)} GiB</dd>
          <dt>Disk</dt><dd>{i?.disk_total_gib ? `${i.disk_free_gib} GiB kosong dari ${i.disk_total_gib} GiB` : h.disk_gib + ' GiB'}</dd>
          {#if i}
            {#if i.hostname}<dt>Hostname</dt><dd>{i.hostname}</dd>{/if}
            {#if i.cpu_model}<dt>CPU</dt><dd>{i.cpu_model}, {i.cpu_threads} thread</dd>{/if}
            {#if i.memory_total_mib}<dt>RAM fisik</dt><dd>{gib(i.memory_total_mib)} GiB</dd>{/if}
            {#if i.os}<dt>Sistem</dt><dd>{i.os}</dd>{/if}
            {#if i.kernel}<dt>Kernel</dt><dd>{i.kernel}</dd>{/if}
            <dt>KVM</dt><dd>{i.kvm ? 'Tersedia' : 'Tidak ada, VM tidak bisa berjalan'}</dd>
            {#if i.uptime_sec}<dt>Menyala</dt><dd>{duration(new Date(Date.now() - i.uptime_sec * 1000))}</dd>{/if}
          {/if}
          <dt>Agent</dt><dd>{h.agent_version || '-'}</dd>
          <dt>ID</dt><dd><code>{h.id}</code></dd>
        </dl>
      </section>
      <section>
        <div class="sec"><h2>Job terbaru di sini</h2><a href="#/jobs?q={encodeURIComponent(h.name)}">Semua job</a></div>
        {#each mine.slice(0, 6) as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr" style="--cols: minmax(0, 1fr) auto" href={'#/jobs/' + j.id}><span><b>{j.repo}</b><small>#{j.id}</small></span><Status {kind} {label} /></a>
        {:else}<p class="soft">Belum ada job terbaru di host ini.</p>{/each}
      </section>
    </div>
    {#if i?.memory_total_mib}
      <div class="note"><p>{i.cpu_threads - h.vcpu} vCPU dan {gib(i.memory_total_mib - h.memory_mib)} GiB RAM disisihkan untuk sistem host. Ubah <code>SKY_RESERVED_VCPU</code> dan <code>SKY_RESERVED_MEMORY_MIB</code> di <code>/etc/sky-runner/agent.env</code>, lalu jalankan <code>sky-agent restart</code>.</p></div>
    {/if}
  </div>

  {#if revoking}
    <Modal title="Cabut {h.name}?" onclose={() => ((revoking = false), (typed = ''))}>
      <p>{h.active_vms ? `${h.active_vms} VM yang masih berjalan di host ini akan ditandai gagal, dan host` : 'Host'} tidak bisa terhubung lagi.</p>
      <p>Setelah itu, jalankan <code>sudo sky-agent unregister</code> di mesinnya untuk mematikan layanan dan menghapus kredensial.</p>
      <label class="field">Ketik {h.name} untuk melanjutkan<input class="input mono" bind:value={typed} autocomplete="off" /></label>
      <div class="acts end"><button class="btn" onclick={() => ((revoking = false), (typed = ''))}>Batal</button><button class="btn main danger" disabled={typed !== h.name} onclick={revoke}>Cabut host</button></div>
    </Modal>
  {/if}
{:else if fleet.hosts}
  <NotFound title="Host tidak ditemukan" text="Tidak ada host dengan ID {id}. Mungkin sudah dicabut dan dihapus." back={['#/hosts', 'Semua host']} />
{:else}<div class="body soft">Memuat…</div>{/if}

<style>
  .scroll { overflow-x: auto; }
  .slots { min-width: min(calc(var(--n) * 24px), 2400px); display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 4px; padding: 3px; }
  .slots > * { height: 74px; border-radius: 14px; background: var(--track); }
  .slots a, .other { grid-column: span var(--w); display: grid; align-content: start; padding: 9px 7px; overflow: hidden; background: var(--h2); color: #fff; font-size: 15px; line-height: 1.25; text-decoration: none; white-space: nowrap; }
  .slots a:hover { background: color-mix(in srgb, var(--h2) 82%, #000); }
  .other { background: var(--storm); }
  .slots a > *, .other > * { overflow: hidden; text-overflow: ellipsis; }
</style>
