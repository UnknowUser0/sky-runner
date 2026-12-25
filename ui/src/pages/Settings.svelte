<script>
  import { route } from '../lib/router.svelte.js'
  import Apps from './Apps.svelte'
  import Updates from './Updates.svelte'
  import Account from './Account.svelte'
  import Head from '../lib/Head.svelte'
  import { tr } from '../lib/i18n.js'

  let { st, reload, onlogout } = $props()
  const tab = $derived({ github: 'apps', forges: 'apps' }[route.seg[1]] ?? route.seg[1] ?? 'apps') // dua yang pertama: alamat lama
</script>

<div class="body">
  <Head title={{ apps: tr('Aplikasi'), updates: tr('Pembaruan'), account: tr('Akun') }[tab] ?? tr('Pengaturan')} sub={tab === 'apps' ? tr('Hubungkan GitHub, GitLab, dan Gitea supaya pengguna bisa masuk dan job mereka berjalan di sini.') : ''} />
  {#if tab === 'apps'}<Apps platform={route.seg[1] === 'forges' ? 'gitlab' : route.seg[2]} reloadState={reload} />
  {:else if tab === 'updates'}<Updates />
  {:else if tab === 'account'}<Account {st} {onlogout} {reload} />
  {:else}<p class="soft">{tr('Bagian pengaturan ini tidak ada.')}</p>{/if}
</div>
