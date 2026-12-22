<script>
  import { live } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Meter from '../lib/Meter.svelte'
  import Status from '../lib/Status.svelte'

  let tenants = $state(null)
  let q = $state('')
  let err = $state('')
  async function load() {
    try {
      tenants = await get('/tenants')
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['tenants', 'jobs'], load, 30000)
  })
  const shown = $derived((tenants ?? []).filter((t) => t.login.toLowerCase().includes(q.toLowerCase())))
</script>

<div class="body">
  <Head title="Tenant" sub="Akun dan organisasi yang memasang GitHub App. Pemakaian dihitung per hari (UTC).">
    <input class="input" style="width: 260px; max-width: 100%" type="search" bind:value={q} placeholder="Cari tenant" aria-label="Cari tenant" />
  </Head>
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if tenants && !tenants.length}
    <Empty kind="dusk" title="Belum ada tenant" text="Tenant muncul saat sebuah akun atau organisasi memasang GitHub App."><a class="btn" href="#/users">Undang pengguna</a></Empty>
  {:else if tenants}
    <section style="--cols: minmax(130px, 1fr) repeat(3, minmax(110px, 1fr)) 140px">
      <div class="tr th"><span>Nama</span><span>VM bersamaan</span><span>Job hari ini</span><span>Menit VM hari ini</span><span>Status</span></div>
      {#each shown as t (t.installation_id)}
        <a class="tr fold" href={'#/tenants/' + t.installation_id}>
          <span><b>{t.login}</b><small>{t.type === 'Organization' ? 'Organisasi' : 'Pribadi'}{t.unlimited ? ', milik admin' : ''}</small></span>
          <span class="opt"><Meter used={t.active_vms} max={t.max_parallel} /></span>
          <span class="opt"><Meter used={t.jobs_today} max={t.max_jobs} /></span>
          <span class="opt"><Meter used={Math.round(t.minutes_today)} max={t.max_minutes} /></span>
          {#if t.suspended}<Status kind="rej" label="Ditangguhkan" />{:else}<Status kind="ok" label="Aktif" />{/if}
        </a>
      {:else}<p class="soft">Tidak ada tenant bernama “{q}”.</p>{/each}
    </section>
  {:else if !err}<p class="soft">Memuat…</p>{/if}
</div>
