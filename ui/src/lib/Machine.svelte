<script>
  // Mesin untuk label terpilih: satu kotak per vCPU, ditambah batang RAM dan disk. Berubah ukuran saat label berganti.
  import { animate } from 'motion'
  import { gibs } from './format.js'
  import { slide } from './motion.js'
  import Num from './Num.svelte'
  let { label, all } = $props()
  const most = (k) => Math.max(...all.map((l) => l[k]))
  // Diskalakan bila label terbesar lebih dari 16 vCPU.
  const cells = $derived(Math.min(16, Math.max(8, most('vcpu'))))
  const lit = $derived(Math.max(1, Math.round((label.vcpu / Math.max(8, most('vcpu'))) * cells)))
  let box
  let was = 0
  $effect(() => {
    const to = lit, from = was
    was = to
    ;[...box.children].forEach((c, i) => {
      if (i < to === i < from) return
      const up = i < to
      animate(c.firstElementChild, { scale: up ? 1 : 0, rotate: up ? [-30, 0] : 0 }, { type: 'spring', stiffness: 420, damping: up ? 17 : 34, delay: (up ? i - from : from - 1 - i) * 0.035 })
    })
  })
</script>

<div class="cells" bind:this={box} aria-hidden="true">{#each { length: cells }}<span><i></i></span>{/each}</div>
<p class="v"><Num value={label.vcpu} /> vCPU</p>
<dl>
  <div><dt>RAM</dt><dd>{gibs(label.memory_mib)}</dd><span class="bar"><i use:slide={{ width: (label.memory_mib / most('memory_mib')) * 100 + '%' }}></i></span></div>
  <div><dt>Disk</dt><dd>{label.disk_gib} GiB</dd><span class="bar"><i use:slide={{ width: (label.disk_gib / most('disk_gib')) * 100 + '%' }}></i></span></div>
</dl>

<style>
  .cells { display: grid; grid-template-columns: repeat(8, 1fr); gap: 8px; }
  .cells span { aspect-ratio: 1; border-radius: 26%; background: color-mix(in srgb, var(--h1) 45%, transparent); }
  .cells i { display: block; width: 100%; height: 100%; border-radius: 26%; background: var(--h2); transform: scale(0); }
  .v { margin-top: 18px; font-size: 46px; line-height: 1.05; font-weight: 700; letter-spacing: -0.035em; }
  dl { display: grid; grid-template-columns: 1fr 1fr; gap: 20px; margin-top: 16px; }
  dl > div { display: grid; grid-template-columns: 1fr auto; gap: 6px; }
  dd { font-weight: 600; }
  .bar { grid-column: 1 / -1; height: 12px; border-radius: 99px; background: color-mix(in srgb, var(--h1) 45%, transparent); overflow: hidden; }
  .bar i { display: block; height: 100%; border-radius: 99px; background: var(--h2); }
</style>
