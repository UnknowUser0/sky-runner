<script>
  import { get } from './lib/api.js'
  import { route } from './lib/router.svelte.js'
  import Invite from './pages/Invite.svelte'
  import Auth from './pages/Auth.svelte'
  import Shell from './Shell.svelte'
  import UserApp from './UserApp.svelte'
  import { ws } from './lib/workspace.svelte.js'
  import ConfirmHost from './lib/ConfirmHost.svelte'
  import Empty from './lib/Empty.svelte'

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
</script>

{#if failed}
  <div class="boot">
    <Empty kind="storm" title="Tidak bisa menghubungi server" text="{failed}. Periksa apakah control plane menyala, lalu coba lagi."><button class="btn main" onclick={load}>Coba lagi</button></Empty>
  </div>
{:else if !st}
  <div class="boot soft">Memuat…</div>
{:else if route.seg[0] === 'invite' && route.seg[1] && !st.authenticated}
  <Invite token={route.seg[1]} version={st.version} ondone={load} />
{:else if st.needs_setup}
  <Auth mode="setup" version={st.version} ondone={load} />
{:else if !st.authenticated}
  <Auth mode="login" version={st.version} ondone={load} />
{:else if st.user?.role === 'admin' && ws.mode === 'admin'}
  <Shell {st} reload={load} />
{:else}
  <UserApp {st} reload={load} />
{/if}

<ConfirmHost />

<style>
  .boot { min-height: 100vh; display: grid; place-content: center; padding: 24px; }
</style>
