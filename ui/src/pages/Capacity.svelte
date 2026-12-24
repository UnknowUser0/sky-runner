<script>
  // Kapasitas semua host: datacenter 3D (World), atau angka lewat ?view=angka dan bila WebGL tidak ada.
  // Halaman publik: jumlah, keadaan, dan beban server terlihat, tetapi server tidak mengirim namanya.
  import { live } from '../lib/live.js'
  import { get } from '../lib/api.js'
  import Board from '../lib/Board.svelte'
  import Num from '../lib/Num.svelte'
  import { num, tr, trh } from '../lib/i18n.js'
  import { replaceQuery, route } from '../lib/router.svelte.js'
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
  const title = $derived(!c ? '' : none ? tr('Belum ada kapasitas') : tr('{free} vCPU siap dipakai', { free: rows[0].free }))
  let broken = $state(false) // WebGL tidak ada atau hilang di tengah jalan
  const numbers = $derived(broken || route.q.view === 'angka')
  const STATES = { running: tr('Running'), idle: tr('Idle'), down: tr('Mati') }
  const stateOf = (s) => STATES[s]
  const count = (s) => c.servers.filter((x) => x.status === s).length
  const summary = $derived(c ? tr('{a} server running, {b} idle, {c} mati.', { a: num(count('running')), b: num(count('idle')), c: num(count('down')) }) : '')
  const pct = (p) => Math.round(p * 100) + '%'
</script>

{#if c && !numbers}
  {#await import('./World.svelte')}<div class="body soft wait">{tr('Memuat…')}</div>
  {:then W}<W.default {c} {err} {title} {summary} {stateOf} onnumbers={() => replaceQuery({ view: 'angka' })} onfail={() => (broken = true)} />
  {:catch}<div class="body"><p class="error" role="alert">{tr('Datacenter gagal dimuat.')}</p><button type="button" class="btn" onclick={() => (broken = true)}>{tr('Tampilan angka')}</button></div>{/await}
{:else if c}
  <Board {title}
    text={none ? tr('Saat ini tidak ada mesin yang menerima job. Job baru menunggu di antrean.') : tr('Gabungan semua mesin yang sedang menerima job. Busur di jam menunjukkan bagian yang sudah terpakai.')}
    gauges={rows} big={num(c.running)} small={tr('runner hidup')} label={rows.map((r) => tr('{name} terpakai {part}', { name: r.name, part: pct(r.part) })).join(', ')}>
    {#snippet side()}
      <p class="wait">{#if c.queued}{@html trh('<b>{queued} job menunggu</b> sampai ada tempat kosong.', { queued: c.queued })}{:else}<b>{tr('Tidak ada antrean.')}</b>{/if} <a href="#/">{tr('Lihat runner aktif')}</a></p>
      {#if broken}<p>{tr('Browser ini tidak bisa menampilkan datacenter 3D, jadi yang tampil angkanya.')}</p>
      {:else}<div><button type="button" class="btn" onclick={() => replaceQuery({ view: '' })}>{tr('Jelajahi datacenter')}</button></div>{/if}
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
  {#if c.servers.length}
    <div class="body"><section class="bare">
      <div class="sec"><h2 class="plain">{tr('Server')}</h2><span>{summary}</span></div>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <ol tabindex="0" aria-label={tr('Server')}>
        {#each c.servers as s, i}<li><b>{tr('Server {n}', { n: i + 1 })}</b><span>{stateOf(s.status)}{#if s.status === 'running'}, {tr('{n} VM', { n: s.vms })}{/if}</span><span class="soft">{#if s.status !== 'down'}{tr('{used} dari {total} vCPU', { used: num(s.used_vcpu), total: num(s.vcpu) })}{/if}</span></li>{/each}
      </ol>
    </section></div>
  {/if}
{:else}<div class="body {err ? 'error' : 'soft wait'}" role={err ? 'alert' : undefined}>{err || tr('Memuat…')}</div>{/if}

<style>
  h2 { display: flex; align-items: center; gap: 12px; padding-bottom: 6px; border-bottom: 3px solid var(--ink); }
  i { width: 18px; height: 18px; border-radius: 50%; border: 3px solid light-dark(#17150f, #8f8872); }
  .free { margin-top: 10px; font-size: 46px; line-height: 1.05; font-weight: 800; letter-spacing: -0.04em; }
  .free span { font-size: 20px; font-weight: 700; letter-spacing: -0.01em; }
  .wait { font-size: 18px; }
  h2.plain { padding: 0; border: 0; }
  ol { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 0 32px; max-height: 460px; margin: 0; padding: 0; overflow: auto; list-style: none; }
  li { display: grid; grid-template-columns: 1fr auto; gap: 0 12px; padding: 10px 0; border-bottom: 1px solid var(--line); }
  li .soft { grid-column: 1 / -1; min-height: 1.45em; }
</style>
