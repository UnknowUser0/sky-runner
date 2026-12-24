<script>
  // Datacenter di /capacity. Kanvas hanya gambar; semua yang perlu dibaca ada di panel HTML, dan tampilan angka
  // (Capacity.svelte) memuat data yang sama tanpa WebGL.
  import { onMount, untrack } from 'svelte'
  import { createWorld } from '../lib/world.js'
  import { PER_RACK } from '../lib/datacenter.js'
  import { calm } from '../lib/motion.js'
  import { isDark } from '../lib/theme.svelte.js'
  import { num, tr } from '../lib/i18n.js'
  let { c, err, title, summary, stateOf, onnumbers, onfail } = $props()
  let el, world = $state.raw(null)
  let near = $state(''), rack = $state(-1), picked = $state(-1), mode = $state(''), locked = $state(false), walked = $state(false)
  const mouse = matchMedia('(pointer: fine)').matches
  const above = $derived(mode === 'above')
  const list = $derived(rack < 0 ? [] : c.servers.slice(rack * PER_RACK, (rack + 1) * PER_RACK).map((s, i) => ({ ...s, i: rack * PER_RACK + i })))
  const vm = (n) => tr('{n} VM', { n })
  const name = (i) => tr('Server {n}', { n: i + 1 })
  const load = (s) => Math.round((s.vcpu ? Math.min(1, s.used_vcpu / s.vcpu) : 0) * 100) + '%'
  const s = $derived(c.servers[picked])
  const say = $derived.by(() => {
    if (above) return tr('Ini seluruh ruangannya dari atas. Klik sebuah rak dan saya berjalan ke sana.')
    if (s && Math.floor(picked / PER_RACK) === rack) return s.status === 'down' ? tr('{name} mati. Control plane tidak menerima kabar darinya.', { name: name(picked) })
      : s.status === 'idle' ? tr('{name} idle: menyala, tetapi belum ada VM. {cpu} vCPU dan {ram} GiB RAM menunggu job.', { name: name(picked), cpu: num(s.vcpu), ram: num(Math.round(s.memory_mib / 1024)) })
      : tr('{name} menjalankan {vm}. Terpakai {used} dari {cpu} vCPU dan {mem} dari {ram} GiB RAM.', { name: name(picked), vm: vm(s.vms), used: num(s.used_vcpu), cpu: num(s.vcpu), mem: num(Math.round(s.used_memory_mib / 1024)), ram: num(Math.round(s.memory_mib / 1024)) })
    if (near === 'screen') return tr('Ini ruang monitoring. Tiap petak di layar adalah satu server, dan batangnya menunjukkan CPU yang terpakai.')
    if (rack >= 0) return list.length ? tr('Ini rak {n}. Pilih satu server untuk melihat isinya.', { n: rack + 1 }) : tr('Rak ini masih kosong. Server muncul di sini begitu ada host yang mendaftar.')
    if (mode === 'pov') return locked ? tr('Sekarang kamu melihat dari mata saya. Arahkan bidikan ke sebuah server, lalu klik untuk memeriksanya.')
      : mouse ? tr('Sekarang kamu melihat dari mata saya. Klik ruangannya untuk mengendalikan pandangan dengan mouse.')
      : tr('Sekarang kamu melihat dari mata saya. Geser untuk menoleh dan ketuk untuk berjalan. Tekan POV lagi untuk keluar.')
    return walked ? tr('Dekati sebuah rak, dan saya ceritakan isinya.') : tr('Halo, saya Kubus. Klik atau ketuk lantai untuk berjalan, dan geser untuk melihat sekeliling. Scroll maju atau tekan POV untuk melihat dari mata saya.')
  })

  onMount(() => {
    let w, gone = false
    // Nomor rak dan layar digambar ke kanvas, jadi hurufnya harus sudah termuat.
    document.fonts.load('800 25px "Albert Sans Variable"').catch(() => {}).then(() => {
      if (gone) return
      try {
        w = createWorld(el, {
          calm,
          onlost: onfail,
          onview: (m) => (mode = m),
          onlock: (on) => (locked = on),
          onnear(place, at, pick) {
            if (pick !== undefined) picked = pick
            if (place !== near && near) walked = true
            ;(near = place), (rack = at)
          },
        })
      } catch {
        return onfail() // tanpa WebGL
      }
      world = w
      if (document.activeElement === document.body) el.focus({ preventScroll: true })
    })
    return () => ((gone = true), w?.destroy())
  })
  $effect(() => {
    const info = { title: summary, queue: c.queued ? tr('{n} job menunggu', { n: c.queued }) : tr('Tidak ada antrean.'), none: tr('Belum ada server.'), name, vm, state: stateOf }
    const dark = isDark(), servers = c.servers
    if (world) untrack(() => world.update(servers, info, dark))
  })
  function key(e, on) {
    if (e.target !== el || (on && (e.ctrlKey || e.metaKey || e.altKey))) return
    if (world?.key(e.code, on)) {
      e.preventDefault()
      if (!e.code.startsWith('Shift')) walked = true
    }
  }
</script>

<section class="stage">
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div class="view" bind:this={el} tabindex="0" role="application" aria-label={tr('Datacenter 3D. Tombol panah atau WASD untuk berjalan. Isinya juga tersedia di tampilan angka.')}
    onkeydown={(e) => key(e, true)} onkeyup={(e) => key(e, false)} onblur={() => world?.release()}></div>
  <div class="top">
    <h1>{title}</h1>
    <p>{summary} {#if c.queued}{tr('{n} job menunggu', { n: c.queued })}.{:else}{tr('Tidak ada antrean.')}{/if}</p>
    {#if err}<p class="error" role="alert">{err}</p>{/if}
  </div>
  <div class="tools">
    <button type="button" class="btn sm" onclick={() => ((walked = true), world?.toScreen())}>{tr('Ruang monitoring')}</button>
    <button type="button" class="btn sm" aria-pressed={mode === 'pov'} onclick={() => world?.look(mode === 'pov' ? '' : 'pov')}>{tr('POV')}</button>
    <button type="button" class="btn sm" aria-pressed={above} onclick={() => world?.look(above ? '' : 'above')}>{tr('Lihat dari atas')}</button>
    <button type="button" class="btn sm" onclick={onnumbers}>{tr('Tampilan angka')}</button>
  </div>
  {#if mode === 'pov' && mouse}
    {#if locked}<i class="cross" aria-hidden="true"></i>{/if}
    <p class="keys"><span><kbd>WASD</kbd> {tr('jalan')}</span><span><kbd>Shift</kbd> {tr('lari')}</span><span><kbd>{tr('Spasi')}</kbd> {tr('lompat')}</span><span><kbd>Esc</kbd> {tr('lepas mouse')}</span><span><kbd>Scroll</kbd> {tr('keluar')}</span></p>
  {/if}
  <div class="guide">
    <p aria-live="polite">{say}</p>
    {#if list.length && !above}
      <ul>
        {#each list as v (v.i)}
          <li><button type="button" aria-pressed={picked === v.i} onclick={() => world?.show(v.i)}><i class={v.status} aria-hidden="true"></i><b>{name(v.i)}</b><span>{#if v.status === 'running'}<span class="vm">{vm(v.vms)}, </span>{load(v)}{:else}{stateOf(v.status)}{/if}</span></button></li>
        {/each}
      </ul>
    {/if}
  </div>
</section>

<style>
  .stage { position: relative; height: calc(100svh - 72px); min-height: 560px; overflow: hidden; background: light-dark(#e4e7e9, #101214); }
  .view { position: absolute; inset: 0; cursor: grab; touch-action: pan-y; user-select: none; }
  .view:active { cursor: grabbing; }
  .view:focus-visible { outline-offset: -4px; }
  .view > :global(canvas) { display: block; }
  .top, .guide { position: absolute; background: var(--bg); border: 2px solid var(--ink); }
  .top { top: 20px; left: var(--pad); max-width: min(520px, 46cqw); padding: 14px 20px 16px; }
  h1 { font-size: 40px; line-height: 1; }
  .top p { margin-top: 8px; }
  .tools { position: absolute; top: 20px; right: var(--pad); display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; max-width: 44cqw; }
  .tools .btn { background: var(--bg); }
  .tools .btn:hover { background: var(--fill); }
  .tools .btn[aria-pressed='true'] { background: var(--ink); color: var(--bg); }
  .guide { left: var(--pad); bottom: 24px; width: min(400px, calc(100cqw - 2 * var(--pad))); padding: 14px 18px; border-left: 12px solid #ffc61a; }
  .guide p { font-size: 18px; text-wrap: pretty; }
  ul { margin: 10px -8px -4px; padding: 0; list-style: none; }
  li button { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 44px; padding: 0 8px; border: 0; background: none; color: inherit; font: inherit; text-align: left; }
  li button:hover { background: var(--fill); }
  li button[aria-pressed='true'] { background: var(--fill); box-shadow: inset 4px 0 0 var(--ink); }
  li button > span { margin-left: auto; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .keys { position: absolute; right: var(--pad); bottom: 24px; display: flex; flex-wrap: wrap; gap: 6px 18px; max-width: calc(100cqw - 2 * var(--pad) - 420px); padding: 10px 14px; background: var(--bg); border: 2px solid var(--ink); }
  .keys span { white-space: nowrap; }
  kbd { display: inline-block; padding: 1px 7px; border: 2px solid var(--ink); font: inherit; font-weight: 800; }
  .cross { position: absolute; top: 50%; left: 50%; width: 22px; height: 22px; translate: -50% -50%; border: 0; pointer-events: none; }
  .cross::before, .cross::after { content: ''; position: absolute; inset: 9.5px 0; background: #fff; box-shadow: 0 0 0 1px #000; }
  .cross::after { inset: 0 9.5px; clip-path: polygon(-1px -1px, calc(100% + 1px) -1px, calc(100% + 1px) 9px, -1px 9px, -1px 13px, calc(100% + 1px) 13px, calc(100% + 1px) calc(100% + 1px), -1px calc(100% + 1px)); }
  li i { flex: none; width: 14px; height: 14px; border: 2px solid var(--ink); }
  i.running { background: #8be04e; }
  i.idle { background: #ffc61a; border-radius: 50%; }
  i.down { background: #ff5a3c; transform: rotate(45deg) scale(0.86); }
  @container main (max-width: 760px) {
    .stage { height: calc(100svh - 110px); }
    .top { top: 10px; left: 12px; right: 12px; max-width: none; padding: 10px 14px 12px; }
    h1 { font-size: 27px; }
    .top p { margin-top: 4px; font-size: 16px; }
    .tools { top: auto; bottom: 12px; left: 12px; right: 12px; max-width: none; flex-wrap: nowrap; }
    .tools .btn { flex: 1 1 auto; padding: 0 6px; font-size: 15px; white-space: normal; line-height: 1.1; }
    .keys { display: none; }
    .guide { left: 12px; bottom: 68px; width: calc(100cqw - 24px); padding: 10px 12px; }
    .guide p { font-size: 16px; }
    .vm { position: absolute; clip-path: inset(50%); }
    li b { white-space: nowrap; }
    ul { display: grid; grid-template-columns: 1fr 1fr; margin-top: 6px; }
    li button { gap: 6px; padding: 0 4px; font-size: 15px; }
  }
</style>
