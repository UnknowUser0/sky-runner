<script>
  import { live } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import { ago, cap, duration, jobName, jobState } from '../lib/format.js'
  import { route, href, replaceQuery } from '../lib/router.svelte.js'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Status from '../lib/Status.svelte'
  import { flow } from '../lib/motion.js'

  let jobs = $state(null)
  let err = $state('')
  async function load() {
    try {
      jobs = await get('/jobs')
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['jobs'], load, 30000)
  })

  const filters = [['', 'Semua', null], ['running', 'Berjalan', 'run'], ['queued', 'Antre', 'prep'], ['completed', 'Berhasil', 'ok'], ['failed', 'Gagal', 'bad'], ['rejected', 'Ditolak', 'rej']]
  const status = $derived(route.q.status ?? '')
  const text = $derived(route.q.q ?? '')
  const want = $derived(filters.find((f) => f[0] === status)?.[2])
  const all = $derived(jobs ?? [])
  const count = (k) => (k ? all.filter((j) => jobState(j)[0] === k).length : all.length)
  const shown = $derived(all.filter((j) => (!want || jobState(j)[0] === want) && `${j.id} ${j.repo} ${j.label} ${j.host} ${jobName(j)}`.toLowerCase().includes(text.toLowerCase())))
</script>

<div class="body">
  <Head title="Job" sub="{count('run')} berjalan, {count('prep')} menunggu VM. Menampilkan {all.length} job terbaru.">
    <input class="input" style="width: 300px; max-width: 100%" type="search" value={text} oninput={(e) => replaceQuery({ q: e.currentTarget.value })} placeholder="Cari repo, label, atau host" aria-label="Cari job" />
  </Head>
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if jobs && !jobs.length}
    <Empty title="Belum ada job" text="Job muncul di sini setelah workflow memakai salah satu label sky-runner."><a class="btn" href="#/labels">Lihat label</a></Empty>
  {:else if jobs}
    <section>
      <div class="chips" role="group" aria-label="Filter status" style="margin-bottom: 22px">
        {#each filters as [key, label, kind]}<a class="chip" href={href('/jobs', { status: key, q: text })} aria-current={status === key ? 'true' : undefined}>{label} {count(kind)}</a>{/each}
      </div>
      <div use:flow style="--cols: minmax(200px, 1fr) 180px 120px 110px 110px">
        <div class="tr th"><span>Job</span><span>Status</span><span>Host</span><span>Durasi</span><span>Masuk</span></div>
        {#each shown as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr fold" href={'#/jobs/' + j.id}>
            <span><b>{j.repo}</b><small>{jobName(j)}, {j.label}</small></span>
            <span><Status {kind} {label} />{#if j.reject_reason}<small class="opt">{cap(j.reject_reason)}</small>{/if}</span>
            <span class="soft opt">{j.host || '-'}</span>
            <span class="opt">{duration(j.started_at, j.completed_at)}</span>
            <span class="soft opt">{ago(j.queued_at)}</span>
          </a>
        {:else}<p class="soft">Tidak ada job yang cocok dengan filter ini.</p>{/each}
      </div>
    </section>
  {:else if !err}<p class="soft">Memuat…</p>{/if}
</div>
