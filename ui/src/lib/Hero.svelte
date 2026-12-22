<script>
  // Langit di atas halaman utama. children = isi tambahan di bukit (grafik), load = data bukit.
  import { isDark } from './theme.svelte.js'
  import Weather from './Weather.svelte'
  import Hills from './Hills.svelte'
  let { weather, load = null, max = 0, corner = undefined, children = undefined } = $props()
  const icon = $derived(isDark() && ['sunny', 'partly'].includes(weather.kind) ? 'moon' : weather.kind)
</script>

<header class="sky {weather.kind}" class:tall={!!load}>
  {#if corner}<div class="corner">{@render corner()}</div>{/if}
  <div class="txt">
    <div><h1>{weather.title}</h1><p>{weather.text}</p></div>
    <span class="icon"><Weather kind={icon} width={160} onsky /></span>
  </div>
  <div class="hills"><Hills {load} {max} />{@render children?.()}</div>
</header>

<style>
  header { position: relative; overflow: hidden; }
  .txt { position: relative; z-index: 1; display: flex; justify-content: space-between; gap: 20px; max-width: 1240px; padding: 44px 48px 0; }
  .txt > div { max-width: 660px; }
  h1 { font-size: clamp(46px, 7cqw, 88px); line-height: 0.98; letter-spacing: -0.04em; }
  p { margin-top: 16px; font-size: 20px; line-height: 1.4; text-wrap: pretty; }
  .hills { position: relative; height: 84px; margin-top: 12px; }
  .tall .hills { height: 220px; margin-top: -10px; }
  .corner { display: none; }
  @container main (max-width: 760px) {
    .txt { padding: 20px 20px 0; flex-direction: column-reverse; gap: 12px; }
    .icon { width: 92px; }
    .icon :global(svg) { width: 92px; height: 84px; }
    p { font-size: 18px; margin-top: 12px; }
    .tall .hills { height: 150px; margin-top: 6px; }
    .corner { display: block; position: absolute; z-index: 2; right: 12px; top: 14px; }
  }
</style>
