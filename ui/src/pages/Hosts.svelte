<script>
  import { agentStale, ago, gib } from '../lib/format.js'
  import { route, href, replaceQuery } from '../lib/router.svelte.js'
  import { hostWeather } from '../lib/weather.js'
  import AddHost from '../lib/AddHost.svelte'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Icon from '../lib/Icon.svelte'
  import Meter from '../lib/Meter.svelte'
  import Select from '../lib/Select.svelte'
  import { flow } from '../lib/motion.js'
  import Weather from '../lib/Weather.svelte'

  let { fleet, want, reload } = $props()
  let q = $state('')
  let sort = $state('name')
  const hosts = $derived(fleet.hosts ?? [])
  const shown = $derived(
    hosts
      .filter((h) => h.name.toLowerCase().includes(q.toLowerCase()))
      .toSorted((a, b) =>
        sort === 'load' ? b.used_vcpu / (b.vcpu || 1) - a.used_vcpu / (a.vcpu || 1)
        : sort === 'beat' ? new Date(b.last_heartbeat ?? 0) - new Date(a.last_heartbeat ?? 0)
        : a.name.localeCompare(b.name)),
  )
  const live = $derived(hosts.filter((h) => ['active', 'draining'].includes(h.status)))
  const sum = (l, k) => l.reduce((n, h) => n + h[k], 0)
</script>

<div class="body">
  <Head title="Host" sub={hosts.length ? `${hosts.length} host, ${live.length} di antaranya hidup. ${sum(live, 'used_vcpu')} dari ${sum(live, 'vcpu')} vCPU terpakai.` : 'Mesin yang menjalankan VM untuk job.'}>
    <a class="btn main" href={href('/hosts', { add: 1 })}><Icon name="plus" />Tambah host</a>
  </Head>
  {#if fleet.err}<p class="error" role="alert">{fleet.err}</p>{/if}

  {#if fleet.hosts && !hosts.length}
    <Empty kind="sunny" title="Belum ada host" text="Siapkan mesin Linux yang mendukung KVM, lalu jalankan satu perintah di sana." />
  {:else if fleet.hosts}
    <section>
      <div class="acts" style="margin-bottom: 20px">
        <input class="input" style="width: 260px; max-width: 100%" type="search" bind:value={q} placeholder="Cari host" aria-label="Cari host" />
        <div style="width: 220px"><Select bind:value={sort} label="Urutkan" options={[{ value: 'name', label: 'Urut nama' }, { value: 'load', label: 'Urut beban' }, { value: 'beat', label: 'Urut kabar terakhir' }]} /></div>
      </div>
      <div use:flow style="--cols: 56px minmax(120px, 170px) minmax(150px, 1fr) 60px 130px 120px">
        <div class="tr th"><span></span><span>Nama</span><span>Beban</span><span>VM</span><span>RAM</span><span>Kabar terakhir</span></div>
        {#each shown as h (h.id)}
          {@const w = hostWeather(h)}
          <a class="tr fold" href={'#/hosts/' + h.id}>
            <span style="flex: none"><Weather kind={w.kind} width={52} /></span>
            <span class="lead"><b>{h.name}</b><small class:bad={w.kind === 'storm'}>{w.text}</small>{#if agentStale(h, want) && !h.upgrading}<small>Agent lama</small>{/if}</span>
            <span class="full"><Meter used={h.used_vcpu} max={h.vcpu} unit="vCPU" /></span>
            <span class="opt">{h.active_vms} VM</span>
            <span class="opt">{gib(h.used_memory_mib)} / {gib(h.memory_mib)} GiB</span>
            <span class="soft opt">{ago(h.last_heartbeat)}</span>
          </a>
        {:else}<p class="soft">Tidak ada host bernama “{q}”.</p>{/each}
      </div>
    </section>
  {:else if !fleet.err}<p class="soft">Memuat…</p>{/if}
</div>

{#if route.q.add}<AddHost onclose={() => replaceQuery({ add: '' })} onadded={reload} />{/if}

<style>
  small.bad { color: var(--bad); font-weight: 600; }
</style>
