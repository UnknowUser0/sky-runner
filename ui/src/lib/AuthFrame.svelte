<script>
  // Halaman sebelum masuk: langit di satu sisi, formulir di sisi lain.
  import { isDark } from './theme.svelte.js'
  import Hills from './Hills.svelte'
  import Logo from './Logo.svelte'
  import Weather from './Weather.svelte'
  let { title, text = '', weather, version, children } = $props()
  const hills = [14, 20, 34, 30, 44, 62, 50, 36, 40, 28].map((vcpu) => ({ vcpu }))
</script>

<div class="auth">
  <div class="sky {weather}">
    <span class="brand"><Logo size={46} />sky-runner</span>
    <span class="icon"><Weather kind={isDark() && weather !== 'storm' ? 'moon' : weather} width={210} onsky alive /></span>
    <div class="hills"><Hills load={hills} max={70} /></div>
  </div>
  <main><div>
    <h1>{title}</h1>
    {#if text}<p class="soft lead">{text}</p>{/if}
    {@render children?.()}
    <p class="hint">sky-runner {version}</p>
  </div></main>
</div>

<style>
  .auth { display: grid; grid-template-columns: 1fr 1.1fr; min-height: 100vh; }
  .sky { position: relative; overflow: hidden; min-height: 200px; padding: 36px 44px; }
  .brand { display: flex; align-items: center; gap: 12px; font-size: 26px; font-weight: 700; letter-spacing: -0.02em; }
  .icon { position: absolute; right: 12%; top: 22%; }
  .hills { position: absolute; left: 0; right: 0; bottom: 0; height: 38%; }
  main { display: grid; place-items: center; padding: 56px 24px; }
  main > div { width: 100%; max-width: 440px; display: grid; grid-template-columns: minmax(0, 1fr); gap: 22px; }
  .lead { margin-top: -10px; font-size: 18px; overflow-wrap: anywhere; }
  @media (max-width: 900px) {
    .auth { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto 1fr; }
    .sky { padding: 20px 24px; }
    .icon { top: 14px; right: 20px; }
    .icon :global(svg) { width: 110px; height: 100px; }
    .hills { height: 70px; }
    main { padding: 32px 24px; align-items: start; }
  }
</style>
