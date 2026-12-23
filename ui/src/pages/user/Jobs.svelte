<script>
  // Riwayat job milik pengguna, 10 per halaman. Filter dan halaman tersimpan di alamat.
  import { live } from '../../lib/live.js'
  import { get } from '../../lib/api.js'
  import { ago, cap, duration, jobName, jobState } from '../../lib/format.js'
  import { route, href, go } from '../../lib/router.svelte.js'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import Icon from '../../lib/Icon.svelte'
  import Select from '../../lib/Select.svelte'
  import Status from '../../lib/Status.svelte'
  import { flow } from '../../lib/motion.js'

  let d = $state(null)
  let err = $state('')
  const status = $derived(route.q.status ?? '')
  const repo = $derived(route.q.repo ?? '')
  const page = $derived(Math.max(1, parseInt(route.q.page) || 1))
  const link = (p) => href('/jobs', { status, repo, page: p > 1 ? p : '' })

  $effect(() => {
    const path = '/me/jobs?' + new URLSearchParams({ status, repo, page })
    let alive = true // abaikan jawaban lama bila filter sudah berganti
    const load = () => get(path).then((r) => alive && ((d = r), (err = '')), (e) => alive && (err = e.message))
    load()
    const stop = live(['jobs'], load, 30000)
    return () => ((alive = false), stop())
  })
  const pages = $derived(d ? Math.max(1, Math.ceil(d.total / d.per_page)) : 1)
  // Halaman yang ditampilkan: pertama, terakhir, dan tetangga halaman ini. 0 = celah.
  const nums = $derived.by(() => {
    const l = [...new Set([1, page - 1, page, page + 1, pages])].filter((n) => n >= 1 && n <= pages).sort((a, b) => a - b)
    return l.flatMap((n, i) => (i && n - l[i - 1] > 1 ? [0, n] : [n]))
  })
</script>

<div class="body">
  <Head title="Job" sub={d?.all ? `${d.all} job dalam riwayat Anda, ${d.running} sedang berjalan atau antre.` : ''} />
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if d && !d.all}
    <Empty title="Belum ada job" text="Tulis salah satu label di baris runs-on, lalu push. Job muncul di sini beberapa detik kemudian."><a class="btn main" href="#/labels">Pilih label</a></Empty>
  {:else if d}
    <section>
      <div class="filters">
        <div class="chips" role="group" aria-label="Filter status">
          {#each [['', 'Semua'], ['running', 'Berjalan'], ['success', 'Berhasil'], ['failed', 'Gagal'], ['rejected', 'Ditolak']] as [k, label]}<a class="chip" href={href('/jobs', { status: k, repo })} aria-current={status === k ? 'true' : undefined}>{label}</a>{/each}
        </div>
        <div class="repo"><Select value={repo} label="Repo" onchange={(v) => go('/jobs', { status, repo: v })} options={[{ value: '', label: 'Semua repo' }, ...d.repos.map((r) => ({ value: r, label: r }))]} /></div>
      </div>
      <div use:flow style="--cols: minmax(190px, 1fr) 180px 170px 110px 110px">
        <div class="tr th"><span>Job</span><span>Label</span><span>Status</span><span>Durasi</span><span>Masuk</span></div>
        {#each d.jobs as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr fold" href={'#/jobs/' + j.id}>
            <span><b>{j.repo}</b><small>{jobName(j)}<span class="when">, {ago(j.queued_at)}</span></small></span>
            <code class="opt">{j.label}</code>
            <span><Status {kind} {label} />{#if j.reject_reason}<small class="opt">{cap(j.reject_reason)}</small>{/if}</span>
            <span class="opt">{duration(j.started_at, j.completed_at)}</span>
            <span class="soft opt">{ago(j.queued_at)}</span>
          </a>
        {:else}<p class="soft">Tidak ada job yang cocok dengan filter ini.</p>{/each}
      </div>
      {#if d.total > d.per_page}
        <nav aria-label="Halaman riwayat job">
          <span class="soft">Job {(page - 1) * d.per_page + 1} sampai {Math.min(page * d.per_page, d.total)} dari {d.total}</span>
          <div>
            {#if page > 1}<a class="btn sm" href={link(page - 1)} aria-label="Halaman sebelumnya"><span class="flip"><Icon name="next" /></span><span class="w">Sebelumnya</span></a>{/if}
            <span class="nums">{#each nums as n}{#if n}<a class="num" href={link(n)} aria-label="Halaman {n}" aria-current={n === page ? 'page' : undefined}>{n}</a>{:else}<span aria-hidden="true">…</span>{/if}{/each}</span>
            <span class="of">Halaman {page} dari {pages}</span>
            {#if page < pages}<a class="btn sm" href={link(page + 1)} aria-label="Halaman berikutnya"><span class="w">Berikutnya</span><Icon name="next" /></a>{/if}
          </div>
        </nav>
      {/if}
    </section>
  {:else if !err}<p class="soft">Memuat…</p>{/if}
</div>

<style>
  .filters { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 22px; }
  .repo { width: 240px; max-width: 100%; }
  nav { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px; margin-top: 22px; }
  nav div, .nums { display: flex; align-items: center; gap: 6px; }
  .num { min-width: 44px; height: 44px; display: grid; place-items: center; border-radius: 50%; font-weight: 600; text-decoration: none; }
  .num:hover { background: var(--fill); }
  .num[aria-current] { background: var(--btn); color: var(--btn-t); }
  .flip { display: grid; transform: scaleX(-1); }
  .when, .of { display: none; }
  @container main (max-width: 760px) { .nums, .w { display: none; } .when, .of { display: inline; } nav > span { display: none; } nav div { width: 100%; justify-content: space-between; } }
</style>
