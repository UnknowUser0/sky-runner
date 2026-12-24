<script>
  // Riwayat job milik pengguna, 10 per halaman. Filter dan halaman tersimpan di alamat.
  import { pageNo, paged, qs } from '../../lib/paged.svelte.js'
  import { ago, cap, duration, jobName, jobState } from '../../lib/format.js'
  import { route, href, go } from '../../lib/router.svelte.js'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import Pager from '../../lib/Pager.svelte'
  import Select from '../../lib/Select.svelte'
  import Status from '../../lib/Status.svelte'
  import { flow } from '../../lib/motion.js'
  import { tr, trs } from '../../lib/i18n.js'

  const status = $derived(route.q.status ?? '')
  const repo = $derived(route.q.repo ?? '')
  const list = paged(() => '/me/jobs' + qs({ status, repo, page: pageNo() }), ['jobs'])
  const d = $derived(list.d)
</script>

<div class="body">
  <Head title={tr('Job')} sub={d?.all ? tr('{all} job dalam riwayat Anda, {running} sedang berjalan atau antre.', { all: d.all, running: d.running }) : ''} />
  {#if list.err}<p class="error" role="alert">{list.err}</p>{/if}
  {#if d && !d.all}
    <Empty title={tr('Belum ada job')} text={tr('Tulis salah satu label di baris runs-on, lalu push. Job muncul di sini beberapa detik kemudian.')}><a class="btn main" href="#/labels">{tr('Pilih label')}</a></Empty>
  {:else if d}
    <section>
      <div class="filters">
        <div class="chips" role="group" aria-label={tr('Filter status')}>
          {#each [['', tr('Semua')], ['running', tr('Berjalan')], ['success', tr('Berhasil')], ['failed', tr('Gagal')], ['rejected', tr('Ditolak')]] as [k, label]}<a class="chip" href={href('/jobs', { status: k, repo })} aria-current={status === k ? 'true' : undefined}>{label}</a>{/each}
        </div>
        <div class="repo"><Select value={repo} label={tr('Repo')} onchange={(v) => go('/jobs', { status, repo: v })} options={[{ value: '', label: tr('Semua repo') }, ...d.repos.map((r) => ({ value: r, label: r }))]} /></div>
      </div>
      <div use:flow style="--cols: minmax(190px, 1fr) 180px 170px 110px 110px">
        <div class="tr th"><span>{tr('Job')}</span><span>{tr('Label')}</span><span>{tr('Status')}</span><span>{tr('Durasi')}</span><span>{tr('Diterima')}</span></div>
        {#each d.jobs as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr fold" href={'#/jobs/' + j.id}>
            <span><b>{j.repo}</b><small>{jobName(j)}<span class="when">, {ago(j.queued_at)}</span></small></span>
            <code class="opt">{j.label}</code>
            <span><Status {kind} {label} />{#if j.reject_reason}<small class="opt">{cap(trs(j.reject_reason))}</small>{/if}</span>
            <span class="opt">{duration(j.started_at, j.completed_at)}</span>
            <span class="soft opt">{ago(j.queued_at)}</span>
          </a>
        {:else}<p class="soft">{tr('Tidak ada job yang cocok dengan filter ini.')}</p>{/each}
      </div>
      <Pager {d} label={tr('Halaman riwayat job')} link={(page) => href('/jobs', { status, repo, page })} />
    </section>
  {:else if !list.err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>

<style>
  .filters { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 22px; }
  .repo { width: 240px; max-width: 100%; }
  .when { display: none; }
  @container main (max-width: 760px) { .when { display: inline; } }
</style>
