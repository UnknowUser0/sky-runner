<script>
  import { route } from './lib/router.svelte.js'
  import { post } from './lib/api.js'
  import { theme, setTheme } from './lib/theme.svelte.js'
  import Icon from './lib/Icon.svelte'
  import Logo from './lib/Logo.svelte'
  import Palette from './lib/Palette.svelte'
  import Bell from './lib/Bell.svelte'
  import Overview from './pages/Overview.svelte'
  import Hosts from './pages/Hosts.svelte'
  import Jobs from './pages/Jobs.svelte'
  import Tenants from './pages/Tenants.svelte'
  import Limits from './pages/Limits.svelte'
  import Users from './pages/Users.svelte'
  import Settings from './pages/Settings.svelte'
  import Labels from './pages/Labels.svelte'
  import { setWs } from './lib/workspace.svelte.js'

  let { st, reload } = $props()
  let palette = $state(false)
  let menu = $state(false)
  const name = $derived(st.user?.email ?? '')
  const section = $derived(route.seg[0] ?? '')
  const tabs = [
    ['', 'Ringkasan', '/', 'overview'],
    ['hosts', 'Host', '/hosts', 'hosts'],
    ['jobs', 'Job', '/jobs', 'jobs'],
    ['tenants', 'Tenant', '/tenants', 'tenants'],
    ['limits', 'Limit', '/limits', 'limits'],
    ['labels', 'Label', '/labels', 'tag'],
    ['users', 'Pengguna', '/users', 'users'],
  ]
  const dark = $derived(theme.mode === 'dark' || (theme.mode === 'auto' && matchMedia('(prefers-color-scheme: dark)').matches))
  const attention = $derived(!st.github_configured || st.update?.available)

  async function logout() {
    await post('/logout').catch(() => {})
    await reload()
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (menu = false)} onclick={(e) => !e.target.closest?.('.acct') && (menu = false)} />
<a class="skip sr" href="#main">Lewati ke konten</a>
<header class="top">
  <a class="brand" href="#/" aria-label="sky-runner, ke ringkasan"><Logo size={30} /><span>sky-runner</span></a>
  <div class="right">
    <button class="btn quiet find" onclick={() => (palette = true)} aria-label="Cari (Ctrl+K)"><Icon name="search" size={15} /><span>Cari</span><kbd>Ctrl K</kbd></button>
    <Bell />
    <button class="btn quiet" onclick={() => setTheme(dark ? 'light' : 'dark')} aria-label={dark ? 'Ganti ke tema terang' : 'Ganti ke tema gelap'} title={dark ? 'Tema terang' : 'Tema gelap'}>
      {#key dark}<span class="ticon"><Icon name={dark ? 'sun' : 'moon'} size={17} /></span>{/key}
    </button>
    <span class="uname">{name}</span>
    <div class="acct">
      <button class="avatar" onclick={() => (menu = !menu)} aria-haspopup="menu" aria-expanded={menu} aria-label="Menu akun {name}">
        {#if st.user?.avatar}<img src={st.user.avatar} alt="" width="30" height="30" />{:else}<span aria-hidden="true">{name.slice(0, 1).toUpperCase()}</span>{/if}
      </button>
      {#if menu}
        <div class="dd" role="menu">
          <div class="who"><b>{name}</b><span class="soft">Admin{st.user?.github_login ? ' · @' + st.user.github_login : ''}</span></div>
          <a role="menuitem" href="#/settings/account" onclick={() => (menu = false)}>Akun</a>
          <button role="menuitem" onclick={logout}>Keluar</button>
        </div>
      {/if}
    </div>
  </div>
</header>
<div class="shell">
  <aside class="side">
    <nav class="menu" aria-label="Utama">
      {#each tabs as [key, label, to, icon]}
        <a href={'#' + to} aria-current={section === key ? 'page' : undefined}><Icon name={icon} size={17} />{label}</a>
      {/each}
    </nav>
    <div class="foot">
      <button class="menu-a swap" onclick={() => setWs('user')}><Icon name="swap" size={17} />Workspace pengguna</button>
      <a class="menu-a" href="#/settings" aria-current={section === 'settings' ? 'page' : undefined}>
        <Icon name="settings" size={17} />Pengaturan{#if attention}<i class="flag" aria-label="ada yang perlu ditangani"></i>{/if}
      </a>
    </div>
  </aside>

  <main id="main">
    {#key section}<div class="view">
    {#if section === ''}<Overview {st} />
    {:else if section === 'hosts'}<Hosts />
    {:else if section === 'jobs'}<Jobs />
    {:else if section === 'tenants'}<Tenants />
    {:else if section === 'limits'}<Limits />
    {:else if section === 'labels'}<Labels />
    {:else if section === 'users'}<Users {st} />
    {:else if section === 'settings'}<Settings {st} {reload} onlogout={logout} />
    {:else}
      <div class="page"><h1>Halaman tidak ditemukan</h1><p class="soft" style="margin-top:12px">Alamat <code>#/{route.seg.join('/')}</code> tidak ada. <a href="#/">Kembali ke ringkasan</a>.</p></div>
    {/if}
    </div>{/key}
  </main>
</div>

<nav class="bottom" aria-label="Utama">
  {#each tabs as [key, label, to, icon]}
    <a href={'#' + to} aria-current={section === key ? 'page' : undefined}><Icon name={icon} size={19} /><span>{label}</span></a>
  {/each}
  <a href="#/settings" aria-current={section === 'settings' ? 'page' : undefined}><Icon name="settings" size={19} /><span>Atur</span>{#if attention}<i class="flag" aria-hidden="true"></i>{/if}</a>
</nav>

<Palette bind:open={palette} onlogout={logout} />

<style>
  .skip:focus { position: fixed; z-index: 99; top: 8px; left: 8px; width: auto; height: auto; clip: auto; padding: 8px 12px; background: var(--ink); color: var(--paper); }
  .shell { display: grid; grid-template-columns: 236px minmax(0, 1fr); min-height: 100%; }
  .top { position: sticky; top: 0; z-index: 25; display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 0 16px 0 20px; height: 56px; background: var(--paper); border-bottom: 1px solid var(--ink); }
  .right { display: flex; align-items: center; gap: 6px; }
  .uname { font-weight: 500; margin: 0 2px 0 4px; max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .acct { position: relative; }
  .avatar { width: 32px; height: 32px; padding: 0; border-radius: 50%; border: 1px solid var(--rule-strong); background: var(--cobalt); color: var(--cobalt-ink); cursor: pointer; display: grid; place-items: center; overflow: hidden; font: 600 14px inherit; }
  .avatar:hover, .avatar[aria-expanded='true'] { border-color: var(--ink); }
  .avatar img { width: 100%; height: 100%; object-fit: cover; }
  .dd { position: absolute; right: 0; top: 40px; min-width: 220px; z-index: 40; background: var(--sheet); border: 1px solid var(--ink); box-shadow: var(--shadow); display: grid; animation: pop 140ms ease-out; }
  .dd .who { display: grid; padding: 12px 14px; border-bottom: 1px solid var(--rule); }
  .dd a, .dd button { text-align: left; padding: 10px 14px; background: none; border: 0; font: inherit; color: var(--ink); text-decoration: none; cursor: pointer; }
  .dd a:hover, .dd button:hover { background: color-mix(in srgb, var(--ink) 7%, transparent); }
  .ticon { display: grid; animation: spin 320ms ease-out; }
  @keyframes pop { from { opacity: 0; transform: translateY(-4px); } }
  @keyframes spin { from { opacity: 0; transform: rotate(-70deg) scale(0.6); } }
  @media (prefers-reduced-motion: reduce) { .dd, .ticon { animation: none; } }
  .side { position: sticky; top: 56px; height: calc(100vh - 56px); display: flex; flex-direction: column; gap: 14px; padding: 14px 12px; border-right: 1px solid var(--ink); background: var(--paper); }
  .brand { display: flex; align-items: center; gap: 10px; text-decoration: none; font-weight: 700; font-stretch: 115%; font-size: 16px; letter-spacing: -0.01em; padding: 0; }
  .find { color: var(--soft); }
  kbd { font: 12px 'IBM Plex Mono', monospace; border: 1px solid var(--rule-strong); border-radius: 4px; padding: 0 5px; }
  .menu { display: grid; gap: 2px; }
  .menu a, .menu-a { position: relative; display: flex; align-items: center; gap: 10px; padding: 9px 10px; text-decoration: none; border-left: 3px solid transparent; color: var(--soft); font-weight: 500; }
  .menu a:hover, .menu-a:hover { color: var(--ink); background: color-mix(in srgb, var(--ink) 5%, transparent); }
  .menu a[aria-current='page'], .menu-a[aria-current='page'] { color: var(--ink); border-left-color: var(--cobalt); background: color-mix(in srgb, var(--ink) 8%, transparent); }
  .swap { background: none; border: 0; border-left: 3px solid transparent; font: inherit; font-weight: 500; text-align: left; cursor: pointer; width: 100%; }
  .foot { margin-top: auto; display: grid; gap: 8px; border-top: 1px solid var(--rule); padding-top: 10px; }
  .flag { position: absolute; right: 10px; width: 8px; height: 8px; border-radius: 50%; background: var(--amber); }
  .view { animation: view-in 260ms cubic-bezier(0.2, 0.7, 0.2, 1); }
  @keyframes view-in { from { opacity: 0; transform: translateY(10px); } }
  .menu a, .menu-a, .bottom a { transition: background-color 160ms, color 160ms, border-color 160ms, box-shadow 160ms; }
  @media (prefers-reduced-motion: reduce) { .view { animation: none; } }
  .bottom { display: none; }

  @media (max-width: 720px) {
    .shell { display: block; }
    .side { display: none; }
    .top { padding: 0 8px 0 16px; }
    .find span, kbd, .uname { display: none; }
    .bottom {
      display: grid; grid-template-columns: repeat(7, 1fr); position: fixed; bottom: 0; left: 0; right: 0; z-index: 30;
      background: var(--paper); border-top: 1px solid var(--ink); padding-bottom: env(safe-area-inset-bottom);
    }
    .bottom a { position: relative; display: grid; justify-items: center; gap: 2px; padding: 9px 0 8px; text-decoration: none; font-size: 11px; color: var(--soft); min-width: 0; }
    .bottom a[aria-current='page'] { color: var(--ink); box-shadow: inset 0 3px 0 var(--cobalt); }
    .bottom .flag { top: 6px; right: calc(50% - 18px); }
  }
</style>
