<script>
  import { get } from './lib/api.js'
  import { route } from './lib/router.svelte.js'
  import Invite from './pages/Invite.svelte'
  import Auth from './pages/Auth.svelte'
  import Public from './Public.svelte'
  import Shell from './Shell.svelte'
  import UserApp from './UserApp.svelte'
  import { place } from './lib/nav.js'
  import { ws } from './lib/workspace.svelte.js'
  import ConfirmHost from './lib/ConfirmHost.svelte'
  import Empty from './lib/Empty.svelte'
  import { tr } from './lib/i18n.js'

  let st = $state(null)
  let failed = $state('')

  async function load() {
    try {
      st = await get('/state')
      failed = ''
    } catch (e) {
      failed = e.message
    }
  }
  load()

  const at = $derived(place(location.pathname, route.seg))
  // Alamat lama dan server yang belum punya admin dibawa ke /dashboard; bagian # ikut terbawa.
  const move = $derived(at === 'move' || (at === 'public' && !!st?.needs_setup))
  $effect(() => {
    if (move) location.replace('/dashboard' + location.hash)
  })
</script>

{#if failed}
  <div class="boot">
    <Empty title={tr('Tidak bisa menghubungi server')} text={tr('{failed}. Periksa apakah control plane menyala, lalu coba lagi.', { failed })}><button class="btn main" onclick={load}>{tr('Coba lagi')}</button></Empty>
  </div>
{:else if !st || move}
  <div class="boot soft wait">{tr('Memuat…')}</div>
{:else if at === 'public'}
  <Public {st} />
{:else if route.seg[0] === 'invite' && route.seg[1] && !st.authenticated}
  <Invite token={route.seg[1]} version={st.version} ondone={load} />
{:else if st.needs_setup}
  <Auth mode="setup" {st} ondone={load} />
{:else if !st.authenticated}
  <Auth mode="login" {st} ondone={load} />
{:else if st.user?.role === 'admin' && ws.mode === 'admin'}
  <Shell {st} reload={load} />
{:else}
  <UserApp {st} reload={load} />
{/if}

<ConfirmHost />

<style>
  .boot { min-height: 100vh; display: grid; place-content: center; padding: 24px; }
</style>
