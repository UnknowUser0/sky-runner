<script>
  // Halaman sebelum masuk: jam di satu sisi, formulir di sisi lain. Busurnya menit yang sudah lewat di jam ini.
  import Dial from './Dial.svelte'
  import Logo from './Logo.svelte'
  import { clock, hhmm } from './clock.svelte.js'
  import Prefs from './Prefs.svelte'
  import { tr } from './i18n.js'
  let { title, text = '', version, children } = $props()
  const part = $derived(new Date(clock.t).getMinutes() / 60)
</script>

<div class="auth">
  <div class="ground">
    <span class="brand"><Logo size={36} />sky-runner</span>
    <div class="dial"><Dial gauges={[{ part, tone: '#ffc61a' }]} big={hhmm(clock.t)} small={tr('sekarang')} label={tr('Jam menunjukkan pukul {t}', { t: hhmm(clock.t) })} /></div>
  </div>
  <main><div class="top"><Prefs /></div><div class="form">
    <h1>{title}</h1>
    {#if text}<p class="soft lead">{text}</p>{/if}
    {@render children?.()}
    <p class="hint">sky-runner {version}</p>
  </div></main>
</div>

<style>
  .auth { display: grid; grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr); min-height: 100vh; }
  .ground { display: grid; grid-template-rows: auto 1fr; padding: 30px 40px 40px; }
  .brand { display: flex; align-items: center; gap: 10px; font-size: 24px; font-weight: 900; letter-spacing: -0.03em; }
  .dial { place-self: center; width: min(100%, 78vh, 640px); }
  main { display: grid; grid-template: auto 1fr / minmax(0, 1fr); place-items: center; padding: 20px 24px 56px; }
  .form { width: 100%; max-width: 440px; display: grid; grid-template-columns: minmax(0, 1fr); gap: 22px; }
  .top { justify-self: end; }
  .lead { margin-top: -8px; font-size: 18px; overflow-wrap: anywhere; }
  @media (max-width: 900px) {
    .auth { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto 1fr; }
    .ground { grid-template: auto / 1fr auto; align-items: center; padding: 14px 20px; }
    .dial { width: 92px; }
    main { padding: 10px 20px 32px; align-items: start; }
  }
</style>
