<script>
  // Langit di atas halaman utama. children = isi tambahan di bukit (grafik), load = data bukit, now = vCPU saat ini.
  import { animate } from 'motion'
  import { calm } from './motion.js'
  import { isDark } from './theme.svelte.js'
  import Weather from './Weather.svelte'
  import Hills from './Hills.svelte'
  let { weather, load = null, max = 0, now = null, at = $bindable(null), corner = undefined, children = undefined } = $props()
  const icon = $derived(isDark() && ['sunny', 'partly'].includes(weather.kind) ? 'moon' : weather.kind)

  // Kedalaman: ikon dan bukit belakang bergeser sedikit melawan arah tetikus.
  let el
  function look(e) {
    if (e.pointerType !== 'mouse' || calm()) return
    const r = el.getBoundingClientRect()
    shift((e.clientX - r.left) / r.width - 0.5, (e.clientY - r.top) / r.height - 0.5)
  }
  function shift(x, y) {
    const o = { type: 'spring', stiffness: 90, damping: 18 }
    animate(el.querySelector('.icon'), { x: x * -34, y: y * -22 }, o)
    const back = load ? null : el.querySelector('.back') // bukit data tidak digeser: posisinya punya arti
    if (back) animate(back, { x: x * 40 }, o)
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions (hanya hiasan, tidak ada aksi) -->
<header bind:this={el} class="sky {weather.kind}" class:tall={!!load} onpointermove={look} onpointerleave={() => shift(0, 0)}>
  {#if corner}<div class="corner">{@render corner()}</div>{/if}
  <div class="txt">
    <div><h1>{weather.title}</h1><p>{weather.text}</p></div>
    <span class="icon"><Weather kind={icon} width={128} onsky alive /></span>
  </div>
  <div class="hills"><Hills {load} {max} {now} bind:at />{@render children?.()}</div>
</header>

<style>
  header { position: relative; overflow: hidden; transition: background-color 600ms; }
  .txt { position: relative; z-index: 1; display: flex; justify-content: space-between; gap: 20px; max-width: 1240px; padding: 30px 48px 0; }
  .txt > div { max-width: 660px; }
  h1 { font-size: clamp(44px, 5.4cqw, 64px); line-height: 0.98; letter-spacing: -0.04em; }
  p { margin-top: 12px; font-size: 18px; line-height: 1.4; text-wrap: pretty; }
  .hills { position: relative; height: 72px; margin-top: 8px; }
  .tall .hills { height: 172px; margin-top: -16px; }
  .corner { display: none; }
  @container main (max-width: 760px) {
    .txt { padding: 16px 20px 0; flex-direction: column-reverse; gap: 8px; }
    .icon { width: 68px; }
    .icon :global(svg) { width: 68px; height: 62px; }
    .tall .hills { height: 140px; margin-top: 4px; }
    .corner { display: block; position: absolute; z-index: 2; right: 12px; top: 14px; }
  }
</style>
