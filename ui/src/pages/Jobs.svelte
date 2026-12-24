<script>
  import { ago, cap, duration, jobName, jobState } from '../lib/format.js'
  import { pageNo, paged, qs } from '../lib/paged.svelte.js'
  import { route, href, replaceQuery } from '../lib/router.svelte.js'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Pager from '../lib/Pager.svelte'
  import Search from '../lib/Search.svelte'
  import Status from '../lib/Status.svelte'
  import { flow } from '../lib/motion.js'
  import { num, tr, trs } from '../lib/i18n.js'

  const status = $derived(route.q.status ?? '')
  const q = $derived(route.q.q ?? '')
  const list = paged(() => '/jobs' + qs({ status, q, page: pageNo() }), ['jobs'])
  const d = $derived(list.d)
  const filters = [['', tr('Semua')], ['running', tr('Berjalan')], ['queued', tr('Antre')], ['completed', tr('Berhasil')], ['failed', tr('Gagal')], ['rejected', tr('Ditolak')]]
</script>

<div class="body">
  <Head title={tr('Job')} sub={d?.all ? tr('{count} job tercatat, {running} berjalan dan {queued} menunggu VM.', { n: d.all, count: num(d.all), running: num(d.counts.running), queued: num(d.counts.queued) }) : ''}>
    <Search value={q} label={tr('Cari repo, label, atau host')} onsearch={(q) => replaceQuery({ q, page: '' })} />
  </Head>
  {#if list.err}<p class="error" role="alert">{list.err}</p>{/if}
  {#if d && !d.all}
    <Empty title={tr('Belum ada job')} text={tr('Job muncul di sini setelah workflow memakai salah satu label sky-runner.')}><a class="btn" href="#/labels">{tr('Lihat label')}</a></Empty>
  {:else if d}
    <section>
      <div class="chips" role="group" aria-label={tr('Filter status')} style="margin-bottom: 22px">
        {#each filters as [key, label]}<a class="chip" href={href('/jobs', { status: key, q })} aria-current={status === key ? 'true' : undefined}>{label} {num(key ? d.counts[key] : d.all)}</a>{/each}
      </div>
      <div use:flow style="--cols: minmax(200px, 1fr) 180px 120px 110px 110px">
        <div class="tr th"><span>{tr('Job')}</span><span>{tr('Status')}</span><span>{tr('Host')}</span><span>{tr('Durasi')}</span><span>{tr('Diterima')}</span></div>
        {#each d.items as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr fold" href={'#/jobs/' + j.id}>
            <span><b>{j.repo}</b><small>{jobName(j)}, {j.label}</small></span>
            <span><Status {kind} {label} />{#if j.reject_reason}<small class="opt">{cap(trs(j.reject_reason))}</small>{/if}</span>
            <span class="soft opt">{j.host || '-'}</span>
            <span class="opt">{duration(j.started_at, j.completed_at)}</span>
            <span class="soft opt">{ago(j.queued_at)}</span>
          </a>
        {:else}<p class="soft">{tr('Tidak ada job yang cocok dengan filter ini.')}</p>{/each}
      </div>
      <Pager {d} label={tr('Halaman riwayat job')} link={(page) => href('/jobs', { status, q, page })} />
    </section>
  {:else if !list.err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>
