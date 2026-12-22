<script>
  // Bukit. Dengan `load` ([{t, vcpu}]) bukit depan adalah grafik pemakaian; tanpa itu hanya hiasan.
  let { load = null, max = 0, height = 220 } = $props()
  const path = (scale) => {
    const top = Math.max(max, ...load.map((p) => p.vcpu), 1)
    const X = (i) => (i / Math.max(1, load.length - 1)) * 1200
    const Y = (v) => height - 34 - (v / top) * (height - 90) * scale
    let d = `M0 ${height}L0 ${Y(load[0].vcpu)}`
    for (let i = 1; i < load.length; i++) {
      const m = (X(i - 1) + X(i)) / 2
      d += `C${m} ${Y(load[i - 1].vcpu)} ${m} ${Y(load[i].vcpu)} ${X(i)} ${Y(load[i].vcpu)}`
    }
    return d + `L1200 ${height}Z`
  }
</script>

{#if load?.length}
  <svg aria-hidden="true" viewBox="0 0 1200 {height}" preserveAspectRatio="none"><path d={path(1.25)} class="a" /><path d={path(1)} class="b" /></svg>
{:else}
  <svg aria-hidden="true" viewBox="0 0 1200 80" preserveAspectRatio="none">
    <path d="M0 46C200 8 380 66 620 38S1040 8 1200 40V80H0z" class="a" /><path d="M0 64C260 32 460 80 700 56s340-22 500 10V80H0z" class="b" />
  </svg>
{/if}

<style>
  svg { position: absolute; left: 0; bottom: 0; width: 100%; height: 100%; display: block; }
  .a { fill: var(--h1); }
  .b { fill: var(--h2); }
</style>
