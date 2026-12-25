<script>
  import { hhmm } from '../lib/clock.svelte.js'
  import { post, api } from '../lib/api.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import { agentStale, ago, clock, duration, gib, imageName, jobName, jobState } from '../lib/format.js'
  import { paged } from '../lib/paged.svelte.js'
  import { go } from '../lib/router.svelte.js'
  import { hostState } from '../lib/state.js'
  import Head from '../lib/Head.svelte'
  import MachineUsage from '../lib/MachineUsage.svelte'
  import Meter from '../lib/Meter.svelte'
  import Modal from '../lib/Modal.svelte'
  import NotFound from '../lib/NotFound.svelte'
  import Status from '../lib/Status.svelte'
  import { num, tr, trh, trs } from '../lib/i18n.js'

  let { id, want, reload } = $props()
  const data = paged(() => '/hosts/' + encodeURIComponent(id), ['hosts', 'jobs'])
  let err = $state('')
  let revoking = $state(false)
  let typed = $state('')
  const h = $derived(data.d?.host.id === id ? data.d.host : null)
  const w = $derived(h && hostState(h))
  const i = $derived(h?.info?.cpu_model !== undefined ? h.info : null)

  // Blok selebar vCPU tiap VM. VM tanpa job (sedang disiapkan atau baru selesai) digabung.
  const blocks = $derived.by(() => {
    if (!h) return []
    let left = h.used_vcpu
    const out = []
    for (const j of data.d.active.filter((j) => j.vcpu > 0).toSorted((a, b) => b.vcpu - a.vcpu)) {
      if (j.vcpu > left) continue
      left -= j.vcpu
      out.push({ key: j.id, n: j.vcpu, j })
    }
    if (left > 0) out.push({ key: 'other', n: left })
    return out
  })
  let picked = $state(null)
  const sel = $derived(blocks.find((b) => b.key === picked) ?? blocks[0]) // blok yang dipilih bisa hilang saat job selesai
  const since = (j) => (j.started_at ? tr('berjalan {started_at}', { started_at: duration(j.started_at) }) : tr('VM sedang disiapkan'))
  const free = $derived(h ? Math.max(0, h.vcpu - h.used_vcpu) : 0)

  async function act(fn) {
    err = ''
    try {
      await fn()
      await Promise.all([data.reload(), reload()])
      return true
    } catch (e) {
      err = e.message
    }
  }
  // Image langsung disimpan saat dicentang; agent menjemputnya dalam belasan detik.
  let saving = $state(false)
  async function pickImage(img, el) {
    const on = el.checked
    saving = true
    const ok = await act(() => api('PUT', `/hosts/${id}/images`, { images: h.images.filter((x) => (x.id === img.id ? on : x.selected)).map((x) => x.id) }))
    saving = false
    if (!ok) el.checked = !on
  }
  function imageState(x) {
    if (x.error && x.selected) return ['bad', x.version ? tr('Pembaruan gagal') : tr('Unduhan gagal')]
    if (x.downloading) return ['prep', x.version ? tr('Memperbarui') : tr('Mengunduh')]
    if (x.selected) return x.version ? ['ok', tr('Siap')] : ['prep', tr('Menunggu agent')]
    if (x.remove_at) return ['off', tr('Dihapus pukul {remove_at}', { remove_at: hhmm(x.remove_at) })]
    return x.version ? ['off', tr('Akan dihapus')] : null
  }
  async function pickDisk(disk, el) {
    const on = el.checked
    saving = true
    const ok = await act(() => api('PUT', `/hosts/${id}/disks`, { disks: h.disks.filter((x) => (x.path === disk.path ? on : x.selected)).map((x) => x.path) }))
    saving = false
    if (!ok) el.checked = !on
  }
  function diskState(x) {
    if (x.missing) return ['bad', tr('Tidak terpasang')]
    if (x.problem) return [x.selected ? 'bad' : 'off', tr('Tidak bisa dipakai')]
    if (x.selected) return x.ready ? ['ok', tr('Dipakai VM')] : ['prep', tr('Menyalin image')]
    return x.used_gib ? ['off', tr('Menunggu VM selesai')] : null
  }
  async function remove() {
    if (!(await confirmDialog({ title: tr('Hapus host?'), message: tr('{name} dihapus beserta riwayat VM-nya. Nama ini bisa dipakai host baru.', { name: h.name }), action: tr('Hapus host'), danger: true }))) return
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
    <Head title={h.name} sub={tr('{text}. {used_vcpu} dari {vcpu} vCPU dipakai oleh {active_vms} VM, kabar terakhir {last_heartbeat}.', { text: w.text, used_vcpu: h.used_vcpu, vcpu: h.vcpu, active_vms: h.active_vms, last_heartbeat: ago(h.last_heartbeat) })} back={['#/hosts', tr('Semua host')]}>
      {#if h.status === 'revoked'}
        <button class="btn danger" onclick={remove}>{tr('Hapus host')}</button>
      {:else}
        {#if h.status === 'draining'}<button class="btn" onclick={() => act(() => post(`/hosts/${id}/undrain`))}>{tr('Buka kembali')}</button>
        {:else}<button class="btn" onclick={() => act(() => post(`/hosts/${id}/drain`))}>{tr('Kosongkan')}</button>{/if}
        <button class="btn danger" onclick={() => (revoking = true)}>{tr('Cabut host')}</button>
      {/if}
    </Head>
    {#if err || data.err}<p class="error" role="alert">{err || data.err}</p>{/if}
    {#if h.status === 'unhealthy'}<div class="note bad"><p>{@html trh('<b>Tidak ada kabar sejak {last_heartbeat}.</b> Periksa daya dan jaringannya, lalu cek layanan <code>sky-agent</code> di mesin itu.', { last_heartbeat: clock(h.last_heartbeat) })}</p></div>{/if}
    {#if h.upgrading}<div class="note"><p><b>{h.active_vms ? tr('Upgrade agent ke {want} menunggu {active_vms} VM selesai.', { want, active_vms: h.active_vms }) : tr('Upgrade agent ke {want} sedang dipasang.', { want })}</b> {tr('Job baru tidak dikirim ke sini. Host terputus sebentar saat agent dijalankan ulang.')}</p>{#if h.active_vms}<button class="btn sm" onclick={() => act(() => api('DELETE', `/hosts/${id}/upgrade`))}>{tr('Batalkan')}</button>{/if}</div>
    {:else if agentStale(h, want)}
      {#if h.upgrade_error}<div class="note bad"><p><b>{tr('Upgrade agent gagal.')}</b> {trs(h.upgrade_error)}</p></div>{/if}
      {#if !h.can_upgrade}<div class="note"><p>{@html trh('<b>Agent {agent_version} perlu di-upgrade ke {want}.</b> Versi ini belum bisa meng-upgrade dirinya. Kosongkan host, lalu jalankan sekali di mesinnya: <code>curl -fsSL {origin}/install/agent.sh | sudo bash</code>', { agent_version: h.agent_version, want, origin: location.origin })}</p></div>
      {:else if h.status !== 'unhealthy'}<div class="note"><p>{@html trh('<b>Agent {want} tersedia.</b> Host berhenti menerima job baru, menunggu VM yang berjalan selesai, lalu memasang versi itu sendiri.', { want })}</p><button class="btn main sm" onclick={() => act(() => post(`/hosts/${id}/upgrade`))}>{tr('Upgrade agent')}</button></div>{/if}
    {/if}
    {#if h.status === 'draining'}<div class="note"><p>{@html trh('<b>Host ini sedang dikosongkan.</b> Job baru tidak dikirim ke sini. VM yang berjalan dibiarkan selesai.')}</p></div>{/if}

    {#if h.status !== 'revoked'}{#key id}<MachineUsage {id} />{/key}{/if}

    {#if h.status !== 'revoked'}
      <section>
        <div class="sec"><h2>{tr('Image')}</h2></div>
        <p class="soft" style="margin-bottom: 12px">{tr('Pilih image yang boleh dijalankan di host ini. Image yang dilepas dihapus dari disk satu jam kemudian; pilih lagi sebelum itu untuk membatalkannya.')}</p>
        {#each h.images ?? [] as x (x.id)}
          {@const st = imageState(x)}
          <div class="tr fold" style="--cols: minmax(0, 1fr) auto">
            <label class="check image" class:blocked={x.blocked}>
              <input type="checkbox" checked={x.selected} disabled={saving || (x.blocked && !x.selected)} onchange={(e) => pickImage(x, e.currentTarget)} />
              <span>{imageName(x.id)}<small>{trs(x.blocked) || (x.emulated ? tr('CPU ARM diemulasi, jadi jauh lebih lambat daripada host ARM.') : tr('Berjalan langsung di CPU host ini.'))}{#if x.selected && x.error}&nbsp;{trs(x.error)}. {tr('Dicoba lagi tiap menit.')}{/if}</small></span>
            </label>
            {#if st}<Status kind={st[0]} label={st[1]} />{/if}
          </div>
        {/each}
      </section>
    {/if}

    {#if h.status !== 'revoked'}
      <section>
        <div class="sec"><h2>{tr('Disk')}</h2></div>
        {#if h.disks?.length}
          <p class="soft" style="margin-bottom: 12px">{tr('Pilih disk yang boleh dipakai VM. Satu VM berada utuh di satu disk, yaitu yang paling lega. VM di disk yang dilepas tetap berjalan sampai selesai.')}</p>
          {#each h.disks as x (x.path)}
            {@const st = diskState(x)}
            <div class="tr fold disk">
              <label class="check image" class:blocked={x.problem && !x.selected}>
                <input type="checkbox" checked={x.selected} disabled={saving || (x.problem && !x.selected) || (x.selected && h.disks.filter((y) => y.selected).length < 2)} onchange={(e) => pickDisk(x, e.currentTarget)} />
                <span>{x.mount}<small>{#if x.missing}{tr('Disk ini tidak ditemukan lagi di host. Periksa kabel atau mount-nya.')}{:else}{x.device}, {tr('{free} GiB kosong dari {size} GiB', { free: num(x.free_gib), size: num(x.size_gib) })}{x.path ? '' : ', ' + tr('disk utama')}{/if}{#if x.problem}. {trs(x.problem)}{/if}</small></span>
              </label>
              {#if !x.missing}<span class="use"><Meter used={x.used_gib} max={x.vm_gib} unit="GiB" /></span>{/if}
              {#if st}<Status kind={st[0]} label={st[1]} />{/if}
            </div>
          {/each}
          <p class="hint" style="margin-top: 12px">{@html trh('Disk yang sudah di-mount muncul sendiri di sini. Untuk disk yang masih kosong, jalankan di mesinnya: <code>sudo sky-agent disk add /dev/sdX</code>')}</p>
        {:else}<p class="soft">{tr('Agent di host ini hanya mengenal satu disk. Upgrade agent untuk memakai lebih dari satu.')}</p>{/if}
      </section>
    {/if}

    <section>
      <div class="sec"><h2>{tr('Isi host')}</h2></div>
      <div class="scroll"><div class="slots" style:--n={h.vcpu}>
        {#each blocks as b (b.key)}
          <button class:other={!b.j} style:--w={b.n} aria-pressed={b === sel} aria-label={b.j ? `${b.j.repo}, ${b.n} vCPU, ${since(b.j)}` : tr('VM lain, {n} vCPU', { n: b.n })} onclick={() => (picked = b.key)} onfocus={() => (picked = b.key)} onpointerenter={(e) => e.pointerType === 'mouse' && (picked = b.key)}>
            <span class="in"><b>{b.j ? b.j.repo.split('/').at(-1) : tr('VM lain')}</b><span>{b.j?.started_at ? duration(b.j.started_at) : b.n + ' vCPU'}</span></span>
          </button>
        {/each}
        {#each { length: free }}<i></i>{/each}
      </div></div>
      {#if sel}
        <div class="note detail">
          {#if sel.j}<p><b>{sel.j.repo}</b><small>{jobName(sel.j)}, {sel.n} vCPU, {since(sel.j)}</small></p><a class="btn sm" href={'#/jobs/' + sel.j.id}>{tr('Buka job')}</a>
          {:else}<p><b>{tr('VM lain, {n} vCPU', { n: sel.n })}</b><small>{tr('VM yang sedang disiapkan atau baru selesai, jadi belum tercatat dengan job.')}</small></p>{/if}
        </div>
      {/if}
      <p class="soft" style="margin-top: 12px">{tr('Lebar blok sesuai jumlah vCPU, blok pucat masih kosong.')} {blocks.length ? tr('Tunjuk atau ketuk sebuah blok untuk rinciannya.') : ''}</p>
    </section>

    <div class="cols" style="--min: 360px">
      <section>
        <div class="sec"><h2>{tr('Mesin')}</h2></div>
        <dl class="defs">
          <dt>{tr('RAM untuk VM')}</dt><dd>{tr('{used} dari {total} GiB', { used: gib(h.used_memory_mib), total: gib(h.memory_mib) })}</dd>
          <dt>{tr('Disk untuk VM')}</dt><dd>{tr('{used} dari {total} GiB', { used: h.used_disk_gib, total: h.disk_gib })}</dd>
          {#if i?.disk_total_gib}<dt>{tr('Disk fisik')}</dt><dd>{tr('{disk_free_gib} GiB kosong dari {disk_total_gib} GiB', { disk_free_gib: i.disk_free_gib, disk_total_gib: i.disk_total_gib })}</dd>{/if}
          {#if i}
            {#if i.hostname}<dt>Hostname</dt><dd>{i.hostname}</dd>{/if}
            {#if i.cpu_model}<dt>CPU</dt><dd>{tr('{cpu_model}, {cpu_threads} thread', { cpu_model: i.cpu_model, cpu_threads: i.cpu_threads })}</dd>{/if}
            {#if i.memory_total_mib}<dt>{tr('RAM fisik')}</dt><dd>{gib(i.memory_total_mib)} GiB</dd>{/if}
            {#if i.os}<dt>{tr('Sistem')}</dt><dd>{i.os}</dd>{/if}
            {#if i.kernel}<dt>Kernel</dt><dd>{i.kernel}</dd>{/if}
            <dt>KVM</dt><dd>{i.kvm ? tr('Tersedia') : tr('Tidak ada, VM tidak bisa berjalan')}</dd>
            {#if i.uptime_sec}<dt>{tr('Menyala')}</dt><dd>{duration(new Date(Date.now() - i.uptime_sec * 1000))}</dd>{/if}
          {/if}
          <dt>{tr('Agent')}</dt><dd>{agentStale(h, want) ? tr('{agent_version}, tersedia {want}', { agent_version: h.agent_version, want }) : h.agent_version || '-'}</dd>
          <dt>ID</dt><dd><code>{h.id}</code></dd>
        </dl>
      </section>
      <section>
        <div class="sec"><h2>{tr('Job terbaru di sini')}</h2><a href="#/jobs?q={encodeURIComponent(h.name)}">{tr('Semua job')}</a></div>
        {#each data.d.recent as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr" style="--cols: minmax(0, 1fr) auto" href={'#/jobs/' + j.id}><span><b>{j.repo}</b><small>#{j.id}</small></span><Status {kind} {label} /></a>
        {:else}<p class="soft">{tr('Belum ada job terbaru di host ini.')}</p>{/each}
      </section>
    </div>
    {#if i?.memory_total_mib}
      <div class="note"><p>{@html trh('{n} vCPU dan {n2} GiB RAM disisihkan untuk sistem host, begitu juga sebagian disk kosong. Ubah <code>SKY_RESERVED_VCPU</code>, <code>SKY_RESERVED_MEMORY_MIB</code>, dan <code>SKY_RESERVED_DISK_GIB</code> di <code>/etc/sky-runner/agent.env</code>, lalu jalankan <code>sky-agent restart</code>.', { n: i.cpu_threads - h.vcpu, n2: gib(i.memory_total_mib - h.memory_mib) })}</p></div>
    {/if}
  </div>

  {#if revoking}
    <Modal title={tr('Cabut {name}?', { name: h.name })} onclose={() => ((revoking = false), (typed = ''))}>
      <p>{h.active_vms ? tr('{active_vms} VM yang masih berjalan di host ini akan ditandai gagal, dan host tidak bisa terhubung lagi.', { active_vms: h.active_vms }) : tr('Host tidak bisa terhubung lagi.')}</p>
      <p>{@html trh('Setelah itu, jalankan <code>sudo sky-agent unregister</code> di mesinnya untuk mematikan layanan dan menghapus kredensial.')}</p>
      <label class="field">{tr('Ketik {name} untuk melanjutkan', { name: h.name })}<input class="input mono" bind:value={typed} autocomplete="off" /></label>
      <div class="acts end"><button class="btn" onclick={() => ((revoking = false), (typed = ''))}>{tr('Batal')}</button><button class="btn main danger" disabled={typed !== h.name} onclick={revoke}>{tr('Cabut host')}</button></div>
    </Modal>
  {/if}
{:else if data.missing}
  <NotFound title={tr('Host tidak ditemukan')} text={tr('Tidak ada host dengan ID {id}. Mungkin sudah dicabut dan dihapus.', { id })} back={['#/hosts', tr('Semua host')]} />
{:else}<div class="body {data.err ? 'error' : 'soft wait'}">{data.err || tr('Memuat…')}</div>{/if}

<style>
  .scroll { overflow-x: auto; }
  .slots { min-width: min(calc(var(--n) * 24px), 2400px); display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 4px; padding: 3px; }
  .slots > * { height: 74px; background: var(--track); }
  .slots button { container-type: inline-size; grid-column: span var(--w); padding: 0; border: 0; background: var(--run); color: var(--bg); }
  .slots .other { background: var(--soft); }
  .slots [aria-pressed='true'] { box-shadow: inset 0 -8px var(--sun); }
  .slots button:focus-visible { outline-offset: -3px; outline-color: var(--sun); }
  .in { display: none; padding: 0 10px; text-align: left; font-size: 15px; line-height: 1.25; white-space: nowrap; }
  .in > * { overflow: hidden; text-overflow: ellipsis; }
  @container (min-width: 84px) { .in { display: grid; } } /* di bawah ini teks pasti terpotong; rinciannya ada di bawah blok */
  .note :global(code) { overflow-wrap: anywhere; }
  .tr .image { flex-basis: 240px; }
  .disk { --cols: minmax(0, 1fr) minmax(130px, 190px) 170px; }
  .use { flex: 1 1 130px; }
  .blocked { color: var(--soft); cursor: not-allowed; }
  .check small { overflow-wrap: anywhere; }
  .detail { margin-top: 12px; }
  .detail small { color: var(--soft); }
</style>
