<script>
  import { route } from '../lib/router.svelte.js'
  import GitHub from './GitHub.svelte'
  import Forges from './Forges.svelte'
  import Updates from './Updates.svelte'
  import Account from './Account.svelte'
  import Head from '../lib/Head.svelte'
  import { tr } from '../lib/i18n.js'

  let { st, reload, onlogout } = $props()
  const tab = $derived(route.seg[1] ?? 'github')
</script>

<div class="body">
  <Head title={{ github: 'GitHub App', forges: tr('Gitea dan GitLab'), updates: tr('Pembaruan'), account: tr('Akun') }[tab] ?? tr('Pengaturan')} />
  {#if tab === 'github'}<GitHub reloadState={reload} />
  {:else if tab === 'forges'}<Forges />
  {:else if tab === 'updates'}<Updates />
  {:else if tab === 'account'}<Account {st} {onlogout} />
  {:else}<p class="soft">{tr('Bagian pengaturan ini tidak ada.')}</p>{/if}
</div>
