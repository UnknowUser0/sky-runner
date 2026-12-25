<script>
  import { pageNo, paged, qs } from '../lib/paged.svelte.js'
  import { href, replaceQuery, route } from '../lib/router.svelte.js'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Meter from '../lib/Meter.svelte'
  import Pager from '../lib/Pager.svelte'
  import Search from '../lib/Search.svelte'
  import Status from '../lib/Status.svelte'
  import { platformName } from '../lib/platform.js'
  import { tr } from '../lib/i18n.js'

  const q = $derived(route.q.q ?? '')
  const list = paged(() => '/tenants' + qs({ q, page: pageNo() }), ['tenants', 'jobs'])
</script>

<div class="body">
  <Head title={tr('Tenant')} sub={tr('Akun dan organisasi yang terhubung dari GitHub, Gitea, atau GitLab. Pemakaian dihitung per hari (UTC).')}>
    <Search value={q} width="260px" label={tr('Cari tenant')} onsearch={(q) => replaceQuery({ q, page: '' })} />
  </Head>
  {#if list.err}<p class="error" role="alert">{list.err}</p>{/if}
  {#if list.d && !list.d.all}
    <Empty title={tr('Belum ada tenant')} text={tr('Tenant muncul saat pengguna memasang GitHub App, atau mengaitkan GitLab dan Gitea.')}><a class="btn" href="#/users">{tr('Undang pengguna')}</a></Empty>
  {:else if list.d}
    <section style="--cols: minmax(130px, 1fr) repeat(3, minmax(110px, 1fr)) 140px">
      <div class="tr th"><span>{tr('Nama')}</span><span>{tr('VM bersamaan')}</span><span>{tr('Job hari ini')}</span><span>{tr('Menit VM hari ini')}</span><span>{tr('Status')}</span></div>
      {#each list.d.items as t (t.installation_id)}
        <a class="tr fold" href={'#/tenants/' + t.installation_id}>
          <span><b>{t.login}</b><small>{platformName(t.provider)}, {t.type === 'Organization' ? tr('Organisasi') : tr('Pribadi')}{t.unlimited ? ', ' + tr('milik admin') : ''}</small></span>
          <span class="opt"><Meter used={t.active_vms} max={t.max_parallel} /></span>
          <span class="opt"><Meter used={t.jobs_today} max={t.max_jobs} /></span>
          <span class="opt"><Meter used={Math.round(t.minutes_today)} max={t.max_minutes} /></span>
          {#if t.suspended}<Status kind="rej" label={tr('Ditangguhkan')} />{:else}<Status kind="ok" label={tr('Aktif')} />{/if}
        </a>
      {:else}<p class="soft">{tr('Tidak ada tenant bernama “{q}”.', { q })}</p>{/each}
      <Pager d={list.d} label={tr('Halaman daftar tenant')} link={(page) => href('/tenants', { q, page })} />
    </section>
  {:else if !list.err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>
