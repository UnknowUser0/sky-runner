<script>
  import { route } from '../lib/router.svelte.js'
  import GitHub from './GitHub.svelte'
  import Updates from './Updates.svelte'
  import Account from './Account.svelte'
  import Labels from './Labels.svelte'

  let { st, reload, onlogout } = $props()
  const tab = $derived(route.seg[1] ?? 'github')
  const items = $derived([
    ['github', 'GitHub App', !st.github_configured || !st.github_login],
    ['labels', 'Label runs-on', false],
    ['updates', 'Pembaruan', !!st.update?.available],
    ['account', 'Akun', false],
  ])
</script>

<div class="page">
  <div class="pagehead"><h1>Pengaturan</h1></div>
  <div class="grid">
    <nav aria-label="Pengaturan">
      {#each items as [key, label, flag]}
        <a href={'#/settings/' + key} aria-current={tab === key ? 'page' : undefined}>{label}{#if flag}<i aria-label="perlu ditangani"></i>{/if}</a>
      {/each}
    </nav>
    <div class="panel">
      {#if tab === 'github'}<GitHub reloadState={reload} />
      {:else if tab === 'labels'}<Labels />
      {:else if tab === 'updates'}<Updates />
      {:else if tab === 'account'}<Account {st} {onlogout} />
      {:else}<p class="soft">Bagian pengaturan <code>{tab}</code> tidak ada.</p>{/if}
    </div>
  </div>
</div>

<style>
  .grid { display: grid; grid-template-columns: 180px 1fr; gap: 48px; align-items: start; }
  nav { display: grid; gap: 2px; position: sticky; top: 24px; }
  nav a { display: flex; justify-content: space-between; align-items: center; padding: 8px 10px; text-decoration: none; border-left: 3px solid transparent; color: var(--soft); font-weight: 500; }
  nav a:hover { color: var(--ink); }
  nav a[aria-current='page'] { color: var(--ink); border-left-color: var(--cobalt); background: color-mix(in srgb, var(--ink) 6%, transparent); }
  i { width: 8px; height: 8px; border-radius: 50%; background: var(--amber); }
  .panel { max-width: 720px; min-width: 0; }
  @media (max-width: 720px) {
    .grid { grid-template-columns: 1fr; gap: 20px; }
    nav { position: static; grid-auto-flow: column; overflow-x: auto; }
    nav a { border-left: 0; border-bottom: 3px solid transparent; white-space: nowrap; gap: 8px; }
    nav a[aria-current='page'] { border-bottom-color: var(--cobalt); background: none; }
  }
</style>
