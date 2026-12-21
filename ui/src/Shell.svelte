<script>
  import Icon from './lib/Icon.svelte'
  import { route, go } from './lib/router.svelte.js'
  import { post } from './lib/api.js'
  import Overview from './pages/Overview.svelte'
  import Hosts from './pages/Hosts.svelte'
  import Jobs from './pages/Jobs.svelte'
  import JobDetail from './pages/JobDetail.svelte'
  import Tenants from './pages/Tenants.svelte'
  import GitHub from './pages/GitHub.svelte'
  import Updates from './pages/Updates.svelte'

  let { st, reload } = $props()
  let drawer = $state(false)
  let menu = $state(false)

  const main = [
    ['overview', 'Overview', 'overview'],
    ['hosts', 'Hosts', 'hosts'],
    ['jobs', 'Jobs', 'jobs'],
    ['tenants', 'Tenants', 'tenants'],
  ]
  const settings = [
    ['github', 'GitHub App', 'github'],
    ['updates', 'Pembaruan', 'updates'],
  ]
  const pages = { overview: Overview, hosts: Hosts, jobs: Jobs, tenants: Tenants, github: GitHub, updates: Updates }
  const Page = $derived(route.name === 'jobs' && route.params[0] ? JobDetail : (pages[route.name] ?? Overview))

  $effect(() => {
    route.name
    drawer = false
  })

  async function logout() {
    await post('/logout')
    await reload()
  }
  const activeKey = $derived(route.name)
</script>

<div class="app">
  <header class="topbar">
    <button class="btn small burger" onclick={() => (drawer = !drawer)} aria-label="Menu"><Icon name="menu" /></button>
    <span class="logo" aria-hidden="true"></span>
    <span class="grow"></span>
    {#if st.update?.available}
      <a class="badge wait" href="#/updates"><Icon name="warn" size={12} />Update {st.update.latest.version}</a>
    {/if}
    <span class="muted ver">{st.version}</span>
  </header>

  <nav class={drawer ? 'open' : ''} aria-label="Navigasi utama">
    <div class="ws">
      <span class="avatar" aria-hidden="true">S</span>
      <span class="wsname">Sky Runner</span>
      <span class="tag">SELF-HOST</span>
    </div>
    <div class="group">
      {#each main as [key, label, icon]}
        <a href={'#/' + key} class={activeKey === key ? 'active' : ''}><Icon name={icon} />{label}</a>
      {/each}
    </div>
    <div class="group">
      {#each settings as [key, label, icon]}
        <a href={'#/' + key} class={activeKey === key ? 'active' : ''}><Icon name={icon} />{label}
          {#if key === 'github' && !st.github_configured}<span class="dot wait pend" title="Belum terhubung"></span>{/if}
        </a>
      {/each}
    </div>
    <div class="group muted">
      <a href="https://github.com/UnknowUser0/sky-runner/tree/main/docs" target="_blank" rel="noreferrer noopener"><Icon name="external" size={14} />Dokumentasi</a>
    </div>
    <div class="foot">
      <span class="avatar" aria-hidden="true">{st.user.username[0].toUpperCase()}</span>
      <span class="uname">{st.user.username}</span>
      <button class="btn small" onclick={() => (menu = !menu)} aria-label="Menu akun" aria-expanded={menu}><Icon name="more" /></button>
      {#if menu}<div class="pop card"><button class="btn small" onclick={logout}>Keluar</button></div>{/if}
    </div>
  </nav>
  {#if drawer}<button class="scrim" aria-label="Tutup menu" onclick={() => (drawer = false)}></button>{/if}

  <section class="panel">
    <div class="inner">
      {#if !st.github_configured && route.name !== 'github'}
        <div class="banner" role="status">
          <strong>GitHub App belum terhubung</strong><span class="sep"></span>
          <span class="grow">Job belum bisa diterima sebelum App ID dan private key diisi.</span>
          <a href="#/github">Hubungkan sekarang</a>
        </div>
      {/if}
      <Page {st} {go} reloadState={reload} />
    </div>
  </section>
</div>

<style>
  .app { height: 100%; display: grid; grid-template: 52px 1fr / 205px 1fr; }
  .topbar { grid-column: 1 / -1; display: flex; align-items: center; gap: 12px; padding: 0 16px; }
  .logo { width: 24px; height: 24px; border-radius: 50%; background: var(--primary); }
  .grow { flex: 1; }
  .ver { font-size: 13px; }
  .burger { display: none; }
  .badge { text-decoration: none; }

  nav { padding: 4px 8px 8px 12px; display: flex; flex-direction: column; gap: 8px; min-height: 0; position: relative; }
  .ws { display: flex; align-items: center; gap: 8px; padding: 6px; }
  .avatar { width: 24px; height: 24px; border-radius: 50%; background: var(--surface-2); border: 1px solid var(--border); display: grid; place-items: center; font-size: 12px; flex: none; }
  .wsname { font-weight: 600; font-size: 14px; white-space: nowrap; }
  .tag { font-size: 9px; color: var(--ok); letter-spacing: 0.02em; white-space: nowrap; }
  .group { display: grid; gap: 2px; padding-bottom: 8px; border-bottom: 1px solid var(--border); }
  .group:nth-of-type(3) { border-bottom: 0; }
  nav a { display: flex; align-items: center; gap: 10px; height: 36px; padding: 0 10px; border-radius: 6px; text-decoration: none; font-size: 14.5px; }
  nav a:hover { background: rgba(255, 255, 255, 0.04); }
  nav a.active { background: rgba(255, 255, 255, 0.06); }
  nav a.active :global(svg) { color: var(--primary); }
  .muted a { color: var(--muted); }
  .pend { margin-left: auto; }
  .foot { margin-top: auto; display: flex; align-items: center; gap: 8px; padding: 6px; position: relative; }
  .uname { flex: 1; font-size: 14px; overflow: hidden; text-overflow: ellipsis; }
  .pop { position: absolute; bottom: 44px; right: 6px; padding: 6px; }

  .panel { margin: 0 8px 8px 0; border: 1px solid var(--panel-border); border-radius: 8px; background: var(--bg); overflow: auto; min-height: 0; }
  .inner { padding: 48px 64px; max-width: 1180px; }
  .banner { display: flex; align-items: center; gap: 12px; height: 32px; padding: 0 12px; margin: -16px 0 24px; border-radius: 6px; background: rgba(245, 184, 61, 0.08); color: var(--warn); font-size: 13px; }
  .banner a { color: var(--warn); font-weight: 600; }
  .sep { width: 1px; height: 14px; background: rgba(245, 184, 61, 0.4); }
  .scrim { display: none; }

  @media (max-width: 767px) {
    .app { grid-template: 52px 1fr / 1fr; }
    .burger { display: inline-flex; }
    nav { position: fixed; z-index: 30; top: 52px; bottom: 0; left: 0; width: 240px; background: var(--bg); border-right: 1px solid var(--border); transform: translateX(-100%); transition: transform 120ms; }
    nav.open { transform: none; }
    .scrim { display: block; position: fixed; inset: 52px 0 0 0; background: rgba(0, 0, 0, 0.5); z-index: 20; border: 0; }
    .panel { margin: 0; border-radius: 0; border-width: 1px 0 0; }
    .inner { padding: 24px 16px; }
    .banner { margin-top: 0; flex-wrap: wrap; height: auto; padding: 6px 12px; }
  }
</style>
