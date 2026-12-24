<script>
  // Gabungan CPU, RAM, dan disk semua host yang menerima job. Halaman publik, jadi tanpa nama atau jumlah host.
  import { live } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import Board from '../lib/Board.svelte'
  import Num from '../lib/Num.svelte'
  import { num, tr, trh } from '../lib/i18n.js'
  let c = $state(null)
  let { authed } = $props()
  let err = $state('')
  $effect(() => {
    const load = () => get('/capacity').then((r) => ((c = r), (err = '')), (e) => (err = e.message))
    load()
    return live(authed ? ['hosts', 'jobs'] : [], load, authed ? 30000 : 15000)
  })
  const TONES = ['#ffc61a', '#ffffff', '#ff7a45']
  const rows = $derived(!c ? [] : [['CPU', 'vcpu', 'vCPU', 1], ['RAM', 'memory_mib', 'GiB', 1024], [tr('Disk'), 'disk_gib', 'GiB', 1]].map(([name, k, unit, div], i) => {
    if (unit === 'GiB' && c.total[k] / div >= 10240) (unit = 'TiB', div *= 1024)
    const total = c.total[k], used = Math.min(total, c.used[k])
    return { name, unit, total: total / div, used: used / div, free: (total - used) / div, part: total ? used / total : 0, tone: TONES[i] }
  }))
  const none = $derived(c && !c.total.vcpu)
  const pct = (p) => Math.round(p * 100) + '%'
</script>

{#if c}
  <Board title={none ? tr('Belum ada kapasitas') : tr('{free} vCPU siap dipakai', { free: rows[0].free })}
    text={none ? tr('Saat ini tidak ada mesin yang menerima job. Job baru menunggu di antrean.') : tr('Gabungan semua mesin yang sedang menerima job. Busur di jam menunjukkan bagian yang sudah terpakai.')}
    gauges={rows} big={num(c.running)} small={tr('runner hidup')} label={rows.map((r) => tr('{name} terpakai {part}', { name: r.name, part: pct(r.part) })).join(', ')}>
    {#snippet side()}
      <p class="wait">{#if c.queued}{@html trh('<b>{queued} job menunggu</b> sampai ada tempat kosong.', { queued: c.queued })}{:else}<b>{tr('Tidak ada antrean.')}</b>{/if} <a href="#/">{tr('Lihat runner aktif')}</a></p>
    {/snippet}
    {#each rows as r (r.name)}
      <section>
        <h2><i style:background={r.tone} aria-hidden="true"></i>{r.name}</h2>
        <p class="free"><Num value={r.free} fmt={num} /> <span>{tr('{unit} tersedia', { unit: r.unit })}</span></p>
        <p>{tr('dari total {total} {unit}, terpakai {used} {unit} ({part})', { total: r.total, unit: r.unit, used: r.used, part: pct(r.part) })}</p>
      </section>
    {/each}
    {#if err}<p class="error" role="alert">{err}</p>{/if}
  </Board>
{:else}<div class="body {err ? 'error' : 'soft wait'}" role={err ? 'alert' : undefined}>{err || tr('Memuat…')}</div>{/if}

<style>
  h2 { display: flex; align-items: center; gap: 12px; padding-bottom: 6px; border-bottom: 3px solid var(--ink); }
  i { width: 18px; height: 18px; border-radius: 50%; border: 3px solid light-dark(#17150f, #8f8872); }
  .free { margin-top: 10px; font-size: 46px; line-height: 1.05; font-weight: 800; letter-spacing: -0.04em; }
  .free span { font-size: 20px; font-weight: 700; letter-spacing: -0.01em; }
  .wait { font-size: 18px; }
</style>
