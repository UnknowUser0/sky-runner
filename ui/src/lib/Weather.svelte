<script>
  // Ikon cuaca: sunny, partly, dusk, cloudy, storm, moon. onsky: digambar di atas langit biru.
  let { kind, width = 90, onsky = false } = $props()
  const cloud = 'M22 58a15 15 0 0 1 2-30 21 21 0 0 1 40-3 17 17 0 0 1 4 33z'
</script>

<svg aria-hidden="true" {width} height={(width * 82) / 90} viewBox="0 0 90 82" style:--c={onsky ? 'var(--cloud)' : 'var(--cloud2)'}>
  {#if kind === 'sunny'}
    <circle cx="45" cy="38" r="22" class="sun" />
    <path d="M45 4v5M45 67v5M11 38h5M74 38h5M21 14l4 4M65 58l4 4M69 14l-4 4M25 58l-4 4" class="ray" />
  {:else if kind === 'partly'}
    <circle cx="62" cy="26" r="17" class="sun" /><path d={cloud} class="cloud" />
  {:else if kind === 'dusk'}
    <path d="M21 50a24 24 0 0 1 48 0z" fill="#ff9d5c" /><path d="M8 50h74M20 62h50" class="sea" />
  {:else if kind === 'cloudy'}
    <path d={cloud} class="dark" transform="translate(14 -8) scale(.85)" /><path d={cloud} class="cloud" transform="translate(-4 10)" />
  {:else if kind === 'storm'}
    <path d={cloud} class="dark" /><path d="M46 48 34 66h10l-4 14 16-20H45l5-12z" class="sun" />
  {:else if kind === 'moon'}
    <path d="M56 8a30 30 0 1 0 24 44A26 26 0 0 1 56 8z" class="sun" /><g class="sun"><circle cx="16" cy="14" r="2.2" /><circle cx="6" cy="52" r="1.500" /><circle cx="32" cy="76" r="1.800" /></g>
  {/if}
</svg>

<style>
  svg { flex: none; display: block; }
  .sun { fill: var(--sun); }
  .ray { stroke: var(--sun); stroke-width: 5; stroke-linecap: round; }
  .sea { stroke: var(--run); stroke-width: 5; stroke-linecap: round; }
  .cloud { fill: var(--c); }
  .dark { fill: var(--storm); }
</style>
