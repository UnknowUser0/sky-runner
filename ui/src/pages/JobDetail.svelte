<script>
  import { get } from '../lib/api.js'
  import { route } from '../lib/router.svelte.js'
  import { ago, duration, tone } from '../lib/format.js'
  import Header from '../lib/Header.svelte'

  let d = $state(null)
  let err = $state('')
  $effect(() => {
    const id = route.params[0]
    get('/jobs/' + id).then((r) => (d = r), (e) => (err = e.message))
  })
  const t = (x) => (x ? new Date(x).toLocaleString() : '-')
</script>

<Header title={'Job ' + route.params[0]}><a class="btn" href="#/jobs">← Semua job</a></Header>
{#if err}<p class="error">{err}</p>{/if}
{#if d}
  <div class="card info">
    <div><span class="muted">Repo</span><br />{d.job.repo}</div>
    <div><span class="muted">Label</span><br /><span class="mono">{d.job.label}</span></div>
    <div><span class="muted">Status</span><br /><span class="badge {tone(d.job.status)}">{d.job.conclusion || d.job.status}</span></div>
    <div><span class="muted">Masuk antrean</span><br />{t(d.job.queued_at)} <span class="muted">({ago(d.job.queued_at)})</span></div>
    <div><span class="muted">Durasi</span><br />{duration(d.job.started_at, d.job.completed_at)}</div>
    {#if d.job.reject_reason}<div><span class="muted">Alasan ditolak</span><br />{d.job.reject_reason}</div>{/if}
  </div>
  <h2>VM untuk job ini</h2>
  <div class="card table-wrap">
    {#if d.vms.length === 0}
      <p class="empty">Belum ada VM.</p>
    {:else}
      <table>
        <thead><tr><th>VM</th><th>Host</th><th>Status</th><th>Dibuat</th><th>Boot</th><th>Mulai</th><th>Berhenti</th><th>Alasan</th></tr></thead>
        <tbody>
          {#each d.vms as v (v.id)}
            <tr>
              <td class="mono">{v.id}</td><td>{v.host}</td>
              <td><span class="badge {tone(v.status)}">{v.status}</span></td>
              <td class="muted">{t(v.created_at)}</td><td class="muted">{t(v.booted_at)}</td>
              <td class="muted">{t(v.started_at)}</td><td class="muted">{t(v.stopped_at)}</td>
              <td>{v.failure_reason || '-'}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>
{/if}

<style>
  .info { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 16px; padding: 16px; margin-bottom: 28px; font-size: 14px; }
  h2 { font-size: 16px; font-weight: 600; margin-bottom: 12px; }
  .btn { text-decoration: none; }
</style>
