<script>
  // Muka jam. gauges: [{ part (0..1), tone }], satu busur per perbandingan.
  import { animate } from 'motion'
  import { arc } from './dial.js'
  let { gauges = [], big, small, label } = $props()
  const ticks = Array.from({ length: 60 }, (_, m) => {
    const q = (m * Math.PI) / 30, r = m % 5 ? 372 : 358
    return `M${(400 - 386 * Math.sin(q)).toFixed(1)} ${(400 - 386 * Math.cos(q)).toFixed(1)}L${(400 - r * Math.sin(q)).toFixed(1)} ${(400 - r * Math.cos(q)).toFixed(1)}`
  })
  const thin = ticks.filter((_, m) => m % 5).join(''), thick = ticks.filter((_, m) => m % 5 === 0).join('')
  // Busur menyapu dari "sekarang" sekali, saat pertama muncul.
  const sweep = (el, i) => void animate(el, { pathLength: [0, 1] }, { duration: 0.7, delay: Math.min(i * 0.035, 0.5), ease: [0.2, 0.7, 0.2, 1] })
</script>

<svg viewBox="0 0 800 800" role="img" aria-label={label}>
  <circle cx="400" cy="400" r="396" class="face" />
  <path d={thin} stroke-width="2" class="tick" /><path d={thick} stroke-width="5" class="tick" />
  {#each gauges as g, i}
    {@const r = 316 - i * 54}
    <circle cx="400" cy="400" {r} fill="none" class="past" stroke-width="40" />
    {#if g.part > 0}<path d={arc(r, 0, -60 * Math.min(1, g.part))} stroke={g.tone} stroke-width="40" use:sweep={i} />{/if}
  {/each}
  <text x="400" y="394" class="big">{big}</text>
  <text x="400" y="426" class="small">{small}</text>
</svg>

<style>
  svg { display: block; width: 100%; height: auto; overflow: visible; }
  .face { fill: var(--face); }
  .tick { stroke: #ffc61a; }
  path { fill: none; }
  .past { stroke: var(--dim); }
  text { text-anchor: middle; fill: #fff; }
  .big { font-size: 62px; font-weight: 800; letter-spacing: -2px; }
  .small { font-size: 20px; font-weight: 500; fill: #e9e2c8; }
  @media (max-width: 760px) { .big { font-size: 78px; } .small { font-size: 34px; transform: translateY(14px); } }
</style>
