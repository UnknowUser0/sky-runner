<script>
  // Halaman publik di luar workspace: runner aktif kapasitas, dan dokumentasi. Bisa dibuka tanpa masuk.
  import { tick } from 'svelte'
  import { route } from './lib/router.svelte.js'
  import { enter } from './lib/motion.js'
  import Logo from './lib/Logo.svelte'
  import Pill from './lib/Pill.svelte'
  import Runners from './pages/Runners.svelte'
  import Capacity from './pages/Capacity.svelte'
  import Docs from './pages/Docs.svelte'
  import Prefs from './lib/Prefs.svelte'
  import { lang, tr } from './lib/i18n.js'
  let { st } = $props()
  const page = $derived(route.seg[0] ?? '')
  let main
  $effect(() => {
    page
    let stop
    let gone = false
    tick().then(() => gone || (stop = enter(main)))
    return () => ((gone = true), stop?.())
  })
</script>

<header class="ground">
  <a class="brand" href="#/"><Logo size={30} />sky-runner</a>
  <nav aria-label={tr('Halaman publik')}>
    <Pill dep={page} bar />
    {#each [['', tr('Runner aktif')], ['capacity', tr('Kapasitas')], ['docs', tr('Dokumentasi')]] as [k, label]}<a href={'#/' + k} aria-current={page === k ? 'page' : undefined}>{label}</a>{/each}
  </nav>
  <a class="btn main sm" href="/dashboard">{st.authenticated ? tr('Dashboard') : tr('Masuk')}</a>
  <Prefs />
</header>
<main bind:this={main}>
  {#if page === 'capacity'}<Capacity authed={st.authenticated} />{:else if page === 'docs'}<Docs />{:else}<Runners authed={st.authenticated} />{/if}
</main>
<footer><span>{tr('© 2026 kontributor sky-runner. Lisensi Apache-2.0.')}</span><a href={'https://unknowuser0.github.io/sky-runner/' + (lang === 'id' ? 'id/' : '')}>{tr('Tentang sky-runner')}</a></footer>

<style>
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 0 14px; min-height: 72px; padding: 12px max(40px, calc((100vw - 1440px) / 2)); }
  .brand { display: flex; align-items: center; gap: 8px; min-height: 44px; margin-right: 18px; font-size: 22px; font-weight: 900; letter-spacing: -0.03em; text-decoration: none; white-space: nowrap; }
  nav { position: relative; isolation: isolate; flex: 1; display: flex; gap: 22px; }
  nav a { display: flex; align-items: center; min-height: 44px; font-weight: 600; text-decoration: none; white-space: nowrap; }
  nav a:hover { text-decoration: underline; text-underline-offset: 6px; }
  nav a[aria-current] { font-weight: 800; text-decoration: none; }
  main { container: main / inline-size; }
  footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 32px; padding: 12px max(40px, calc((100vw - 1440px) / 2)) 28px; }
  footer a { display: inline-flex; align-items: center; min-height: 44px; font-weight: 600; }
  @media (max-width: 880px) {
    footer { padding-inline: 20px; }
    header { gap: 0 4px; padding: 8px 12px 4px 20px; }
    .brand { flex: 1; margin: 0; font-size: 20px; }
    .main { padding: 0 12px; }
    nav { order: 3; flex: 1 0 100%; }
  }
  @media (max-width: 385px) { .brand :global(.logo) { display: none; } nav { gap: 12px; } }
</style>
