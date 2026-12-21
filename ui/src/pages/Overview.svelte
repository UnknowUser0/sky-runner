<script>
  import { get } from '../lib/api.js'
  import { ago, tone } from '../lib/format.js'
  import Header from '../lib/Header.svelte'

  let o = $state(null)
  let jobs = $state([])
  let err = $state('')

  async function load() {
    try {
      ;[o, jobs] = await Promise.all([get('/overview'), get('/jobs')])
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
  const sum = (m) => Object.values(m ?? {}).reduce((a, b) => a + b, 0)
  const cards = $derived(
    o && [
      ['Host aktif', o.hosts_by_status?.active ?? 0, `${sum(o.hosts_by_status)} terdaftar`],
      ['VM berjalan', sum(o.vms_by_status), `${o.pending_requests} request menunggu`],
      ['vCPU terpakai', `${o.used_vcpu}/${o.capacity_vcpu}`, o.capacity_vcpu ? `${Math.round((o.used_vcpu * 100) / o.capacity_vcpu)}%` : 'belum ada host'],
      ['Job 24 jam', sum(o.jobs_by_status24h), `${o.jobs_by_status24h?.rejected ?? 0} ditolak`],
      ['Boot rata-rata', o.avg_boot_sec1h ? `${o.avg_boot_sec1h.toFixed(1)} dtk` : '-', 'VM 1 jam terakhir'],
      ['VM gagal (1 jam)', o.failed_vms1h, o.oldest_pending_sec > 0 ? `antrean tertua ${Math.round(o.oldest_pending_sec)} dtk` : 'antrean kosong'],
    ]
  )
</script>

<Header title="Overview" />
{#if err}<p class="error">{err}</p>{/if}
<div class="stats">
  {#each cards ?? [] as [label, value, sub]}
    <div class="card stat"><span class="muted label">{label}</span><span class="val">{value}</span><span class="hint">{sub}</span></div>
  {/each}
</div>

<h2>Job terbaru</h2>
<div class="card table-wrap">
  {#if jobs.length === 0}
    <p class="empty">Belum ada job. Pasang GitHub App di repo, lalu jalankan workflow dengan <code>runs-on: sky-runner-medium</code>.</p>
  {:else}
    <table>
      <thead><tr><th>Job</th><th>Repo</th><th>Label</th><th>Status</th><th>Masuk</th></tr></thead>
      <tbody>
        {#each jobs.slice(0, 8) as j}
          <tr>
            <td><a href={'#/jobs/' + j.id}>{j.id}</a></td>
            <td>{j.repo}</td>
            <td class="mono">{j.label}</td>
            <td><span class="badge {tone(j.status)}"><span class="dot {tone(j.status)}"></span>{j.status}</span></td>
            <td class="muted">{ago(j.queued_at)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>

<style>
  .stats { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 14px; margin-bottom: 36px; }
  .stat { padding: 14px; display: grid; gap: 2px; }
  .label { font-size: 13px; }
  .val { font-size: 26px; line-height: 1.3; }
  h2 { font-size: 16px; font-weight: 600; margin-bottom: 12px; }
</style>
