<script>
  import { route } from './lib/router.svelte.js'
  import { post } from './lib/api.js'
  import Icon from './lib/Icon.svelte'
  import Logo from './lib/Logo.svelte'
  import Palette from './lib/Palette.svelte'
  import Overview from './pages/Overview.svelte'
  import Hosts from './pages/Hosts.svelte'
  import Jobs from './pages/Jobs.svelte'
  import Tenants from './pages/Tenants.svelte'
  import Settings from './pages/Settings.svelte'

  let { st, reload } = $props()
  let palette = $state(false)
  const section = $derived(route.seg[0] ?? '')
  const tabs = [
    ['', 'Ringkasan', '/', 'overview'],
    ['hosts', 'Host', '/hosts', 'hosts'],
    ['jobs', 'Job', '/jobs', 'jobs'],
    ['tenants', 'Tenant', '/tenants', 'tenants'],
  ]
  const attention = $derived(!st.github_configured || st.update?.available)

  async function logout() {
    await post('/logout').catch(() => {})
    await reload()
  }
</script>

<a class="skip sr" href="#main">Lewati ke konten</a>
<header class="top">
  <a class="brand" href="#/" aria-label="sky-runner, ke ringkasan">
    <Logo size={30} />
    <span>sky-runner</span>
  </a>
  <nav class="tabs" aria-label="Utama">
    {#each tabs as [key, label, to]}
      <a href={'#' + to} aria-current={section === key ? 'page' : undefined}>{label}</a>
    {/each}
  </nav>
  <div class="right">
    <button class="btn quiet find" onclick={() => (palette = true)} aria-label="Cari (Ctrl+K)"><Icon name="search" size={15} /><span>Cari</span><kbd>Ctrl K</kbd></button>
    <a class="btn quiet gear" href="#/settings" aria-current={section === 'settings' ? 'page' : undefined} aria-label={attention ? 'Pengaturan, ada yang perlu ditangani' : 'Pengaturan'}>
      <Icon name="settings" size={16} />{#if attention}<i class="flag" aria-hidden="true"></i>{/if}
    </a>
  </div>
</header>

<main id="main">
  {#if section === ''}<Overview {st} />
  {:else if section === 'hosts'}<Hosts />
  {:else if section === 'jobs'}<Jobs />
  {:else if section === 'tenants'}<Tenants />
  {:else if section === 'settings'}<Settings {st} {reload} onlogout={logout} />
  {:else}
    <div class="page"><h1>Halaman tidak ditemukan</h1><p class="soft" style="margin-top:12px">Alamat <code>#/{route.seg.join('/')}</code> tidak ada. <a href="#/">Kembali ke ringkasan</a>.</p></div>
  {/if}
</main>

<nav class="bottom" aria-label="Utama">
  {#each tabs as [key, label, to, icon]}
    <a href={'#' + to} aria-current={section === key ? 'page' : undefined}><Icon name={icon} size={19} /><span>{label}</span></a>
  {/each}
  <a href="#/settings" aria-current={section === 'settings' ? 'page' : undefined}><Icon name="settings" size={19} /><span>Atur</span>{#if attention}<i class="flag" aria-hidden="true"></i>{/if}</a>
</nav>

<Palette bind:open={palette} onlogout={logout} />

<style>
  .skip:focus { position: fixed; z-index: 99; top: 8px; left: 8px; width: auto; height: auto; clip: auto; padding: 8px 12px; background: var(--ink); color: var(--paper); }
  .top { position: sticky; top: 0; z-index: 20; display: flex; align-items: center; gap: 28px; padding: 0 24px; height: 56px; background: var(--paper); border-bottom: 1px solid var(--ink); }
  .brand { display: flex; align-items: center; gap: 10px; text-decoration: none; font-weight: 700; font-stretch: 115%; font-size: 16px; letter-spacing: -0.01em; }
  .tabs { display: flex; gap: 4px; align-self: stretch; }
  .tabs a { display: flex; align-items: center; padding: 0 12px; text-decoration: none; border-bottom: 3px solid transparent; margin-bottom: -1px; color: var(--soft); font-weight: 500; }
  .tabs a:hover { color: var(--ink); }
  .tabs a[aria-current='page'] { color: var(--ink); border-bottom-color: var(--cobalt); }
  .right { margin-left: auto; display: flex; align-items: center; gap: 4px; }
  .find { color: var(--soft); }
  kbd { font: 12px 'IBM Plex Mono', monospace; border: 1px solid var(--rule-strong); border-radius: 4px; padding: 0 5px; }
  .gear { position: relative; padding: 7px 9px; }
  .gear[aria-current='page'] { background: color-mix(in srgb, var(--ink) 9%, transparent); }
  .flag { position: absolute; top: 5px; right: 5px; width: 8px; height: 8px; border-radius: 50%; background: var(--amber); }
  main { min-height: calc(100% - 57px); }
  .bottom { display: none; }

  @media (max-width: 720px) {
    .top { padding: 0 16px; gap: 12px; }
    .tabs, .find span, kbd { display: none; }
    .gear { display: none; }
    .bottom {
      display: grid; grid-template-columns: repeat(5, 1fr); position: fixed; bottom: 0; left: 0; right: 0; z-index: 30;
      background: var(--paper); border-top: 1px solid var(--ink); padding-bottom: env(safe-area-inset-bottom);
    }
    .bottom a { position: relative; display: grid; justify-items: center; gap: 2px; padding: 9px 0 8px; text-decoration: none; font-size: 12px; color: var(--soft); }
    .bottom a[aria-current='page'] { color: var(--ink); box-shadow: inset 0 3px 0 var(--cobalt); }
    .bottom .flag { top: 6px; right: calc(50% - 18px); }
  }
</style>
