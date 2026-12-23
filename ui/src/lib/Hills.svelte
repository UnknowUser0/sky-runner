<script>
  // Bukit. Dengan `load` ([{t, vcpu}]) bukit depan adalah grafik pemakaian; tanpa itu hanya hiasan.
  // Dengan `now` (vCPU saat ini) matahari duduk di punggung bukit dan bisa digeser menelusuri waktu.
  import { springValue } from 'motion'
  import { untrack } from 'svelte'
  import { ridge } from './curve.js'
  import { calm, grow } from './motion.js'
  import Scrub from './Scrub.svelte'
  let { load = null, max = 0, now = null, at = $bindable(null) } = $props()
  const H = 220

  let rows = $state.raw([])
  $effect(() => {
    const next = (load ?? []).map((p) => [p.vcpu])
    return grow(untrack(() => rows), next, (r) => (rows = r))
  })
  const top = $derived(Math.max(max, ...(load ?? []).map((p) => p.vcpu), 1))
  const ys = (scale) => rows.map(([v]) => H - 34 - (v / top) * (H - 90) * scale)
  const front = $derived(ys(1))
  const path = (y) => {
    const X = (i) => (i / Math.max(1, y.length - 1)) * 1200
    let d = `M0 ${H}L0 ${y[0]}`
    for (let i = 1; i < y.length; i++) {
      const m = (X(i - 1) + X(i)) / 2
      d += `C${m} ${y[i - 1]} ${m} ${y[i]} ${X(i)} ${y[i]}`
    }
    return d + `L1200 ${H}Z`
  }

  // Posisi matahari (indeks pecahan) mengejar titik yang ditunjuk; lepas berarti kembali ke sekarang.
  let f = $state(0)
  const pos = springValue(0, { stiffness: 260, damping: 26 })
  $effect(() => pos.on('change', (v) => (f = v)))
  $effect(() => {
    const to = at ?? Math.max(0, (load?.length ?? 0) - 1)
    calm() ? pos.jump(to) : pos.set(to)
  })
  const hour = (t) => new Date(t).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })
  const text = $derived(at === null || !load?.[at] ? `Sekarang ${now} vCPU` : `${hour(load[at].t)}, ${load[at].vcpu} vCPU`)
  const x = $derived(rows.length > 1 ? Math.min(1, Math.max(0, f / (rows.length - 1))) * 100 : 100)
</script>

{#if rows.length}
  <svg aria-hidden="true" viewBox="0 0 1200 {H}" preserveAspectRatio="none"><path d={path(ys(1.25))} class="a back" /><path d={path(front)} class="b" /></svg>
  {#if now !== null}
    <div class="at" aria-hidden="true" style:--x="{x}%" style:top="{(ridge(front, f) / H) * 100}%"><i></i><span>{text}</span></div>
    <Scrub n={rows.length} bind:at label="vCPU terpakai 24 jam terakhir, geser untuk melihat tiap waktu" {text} />
  {/if}
{:else if !load}
  <svg aria-hidden="true" viewBox="0 0 1200 80" preserveAspectRatio="none">
    <path d="M-40 46C200 8 380 66 620 38S1040 8 1240 40V90H-40z" class="a back" /><path d="M0 64C260 32 460 80 700 56s340-22 500 10V80H0z" class="b" />
  </svg>
{/if}

<style>
  svg { position: absolute; left: 0; bottom: 0; width: 100%; height: 100%; display: block; }
  path { transition: fill 600ms; }
  .a { fill: var(--h1); }
  .b { fill: var(--h2); }
  .at { position: absolute; z-index: 1; left: 0; right: 0; height: 0; pointer-events: none; }
  i { position: absolute; left: clamp(22px, var(--x), calc(100% - 22px)); width: 30px; height: 30px; margin: -22px 0 0 -15px; border-radius: 50%; background: var(--sun); box-shadow: 0 0 0 8px color-mix(in srgb, var(--sun) 35%, transparent); }
  span { position: absolute; bottom: 36px; left: clamp(92px, var(--x), calc(100% - 92px)); translate: -50% 0; padding: 4px 14px; border-radius: 99px; background: var(--btn); color: var(--btn-t); font-size: 16px; font-weight: 600; white-space: nowrap; }
</style>
