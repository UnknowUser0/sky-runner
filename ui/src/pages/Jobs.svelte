<script>
  import { get } from '../lib/api.js'
  import { ago, duration, tone } from '../lib/format.js'
  import Header from '../lib/Header.svelte'
  import Toolbar from '../lib/Toolbar.svelte'
  import Search from '../lib/Search.svelte'

  let jobs = $state([])
  let q = $state('')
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
    const t = setInterval(load, 15000)
    return () => clearInterval(t)
  })
  const shown = $derived(jobs.filter((j) => `${j.repo} ${j.label} ${j.status} ${j.host}`.toLowerCase().includes(q.toLowerCase())))
</script>

<Header title="Jobs"><Search bind:value={q} placeholder="Cari job…" /></Header>
{#if err}<p class="error" role="alert">{err}</p>{/if}
<Toolbar count={shown.length} noun="Jobs" />
<div class="card table-wrap">
  {#if shown.length === 0}
    <p class="empty">Tidak ada job.</p>
  {:else}
    <table>
      <thead><tr><th>ID</th><th>Repo</th><th>Label</th><th>Status</th><th>Host</th><th>Durasi</th><th>Masuk</th></tr></thead>
      <tbody>
        {#each shown as j (j.id)}
          <tr>
            <td><a href={'#/jobs/' + j.id}>{j.id}</a></td>
            <td>{j.repo}</td>
            <td class="mono">{j.label}</td>
            <td>
              <span class="badge {tone(j.status)}"><span class="dot {tone(j.status)}"></span>{j.conclusion || j.status}</span>
              {#if j.reject_reason}<div class="hint">{j.reject_reason}</div>{/if}
            </td>
            <td class="muted">{j.host || '-'}</td>
            <td class="muted">{duration(j.started_at, j.completed_at)}</td>
            <td class="muted">{ago(j.queued_at)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>
