<script>
  import { route } from '../lib/router.svelte.js'
  import GitHub from './GitHub.svelte'
  import Updates from './Updates.svelte'
  import Account from './Account.svelte'
  import Head from '../lib/Head.svelte'

  let { st, reload, onlogout } = $props()
  const tab = $derived(route.seg[1] ?? 'github')
  const items = $derived([['github', 'GitHub App', !st.github_configured], ['updates', 'Pembaruan', !!st.update?.available], ['account', 'Akun', false]])
</script>

<div class="body">
  <Head title="Pengaturan" />
  <nav class="chips" aria-label="Pengaturan" style="margin-top: -12px">
    {#each items as [key, label, flag]}
      <a class="chip" href={'#/settings/' + key} aria-current={tab === key ? 'page' : undefined}>{label}{#if flag}<b aria-hidden="true">!</b><span class="sr">, perlu ditangani</span>{/if}</a>
    {/each}
  </nav>
  {#if tab === 'github'}<GitHub reloadState={reload} />
  {:else if tab === 'updates'}<Updates />
  {:else if tab === 'account'}<Account {st} {onlogout} />
  {:else}<p class="soft">Bagian pengaturan ini tidak ada.</p>{/if}
</div>
