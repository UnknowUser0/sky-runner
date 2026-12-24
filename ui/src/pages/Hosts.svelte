<script>
  import { agentStale, ago, gib } from '../lib/format.js'
  import { route, href, replaceQuery } from '../lib/router.svelte.js'
  import { pageNo, paged, qs } from '../lib/paged.svelte.js'
  import { hostState } from '../lib/state.js'
  import AddHost from '../lib/AddHost.svelte'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Icon from '../lib/Icon.svelte'
  import Pager from '../lib/Pager.svelte'
  import Search from '../lib/Search.svelte'
  import Mini from '../lib/Mini.svelte'
  import Meter from '../lib/Meter.svelte'
  import Select from '../lib/Select.svelte'
  import { flow } from '../lib/motion.js'
  import { tr } from '../lib/i18n.js'

  let { fleet, want, reload } = $props()
  const q = $derived(route.q.q ?? '')
  const sort = $derived(route.q.sort ?? '')
  const list = paged(() => '/hosts' + qs({ q, sort, page: pageNo() }), ['hosts', 'jobs'])
  const f = $derived(fleet.o?.fleet)
</script>

<div class="body">
  <Head title={tr('Host')} sub={f?.total ? tr('{n} host, {n2} di antaranya hidup. {live} dari {live2} vCPU terpakai.', { n: f.total, n2: f.up, live: f.used_vcpu, live2: f.vcpu }) : tr('Mesin yang menjalankan VM untuk job.')}>
    <a class="btn main" href={href('/hosts', { add: 1 })}><Icon name="plus" />{tr('Tambah host')}</a>
  </Head>
  {#if list.err}<p class="error" role="alert">{list.err}</p>{/if}

  {#if list.d && !list.d.all}
    <Empty title={tr('Belum ada host')} text={tr('Siapkan mesin Linux yang mendukung KVM, lalu jalankan satu perintah di sana.')} />
  {:else if list.d}
    <section>
      <div class="acts" style="margin-bottom: 20px">
        <Search value={q} width="260px" label={tr('Cari host')} onsearch={(q) => replaceQuery({ q, page: '' })} />
        <div style="width: 220px"><Select value={sort} onchange={(sort) => replaceQuery({ sort, page: '' })} label={tr('Urutkan')} options={[{ value: '', label: tr('Urut nama') }, { value: 'load', label: tr('Urut beban') }, { value: 'beat', label: tr('Urut kabar terakhir') }]} /></div>
      </div>
      <div use:flow style="--cols: 56px minmax(120px, 170px) minmax(150px, 1fr) 60px 130px 120px">
        <div class="tr th"><span></span><span>{tr('Nama')}</span><span>{tr('Beban')}</span><span>{tr('VM')}</span><span>RAM</span><span>{tr('Kabar terakhir')}</span></div>
        {#each list.d.items as h (h.id)}
          {@const w = hostState(h)}
          <a class="tr fold" href={'#/hosts/' + h.id}>
            <span style="flex: none"><Mini load={h.vcpu ? h.used_vcpu / h.vcpu : 0} off={w.kind === 'bad'} size={44} /></span>
            <span class="lead"><b>{h.name}</b><small class:bad={w.kind === 'bad'}>{w.text}</small>{#if agentStale(h, want) && !h.upgrading}<small>{tr('Agent lama')}</small>{/if}</span>
            <span class="full"><Meter used={h.used_vcpu} max={h.vcpu} unit="vCPU" /></span>
            <span class="opt">{tr('{n} VM', { n: h.active_vms })}</span>
            <span class="opt">{gib(h.used_memory_mib)} / {gib(h.memory_mib)} GiB</span>
            <span class="soft opt">{ago(h.last_heartbeat)}</span>
          </a>
        {:else}<p class="soft">{tr('Tidak ada host bernama “{q}”.', { q })}</p>{/each}
      </div>
      <Pager d={list.d} label={tr('Halaman daftar host')} link={(page) => href('/hosts', { q, sort, page })} />
    </section>
  {:else if !list.err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>

{#if route.q.add}<AddHost onclose={() => replaceQuery({ add: '' })} onadded={() => (list.reload(), reload())} />{/if}

<style>
  small.bad { color: var(--bad); font-weight: 700; }
</style>
