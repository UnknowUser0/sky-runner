<script>
  import { get } from './lib/api.js'
  import Auth from './pages/Auth.svelte'
  import Shell from './Shell.svelte'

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
  <div class="boot"><p class="error">Tidak bisa menghubungi controller: {failed}</p><button class="btn" onclick={load}>Coba lagi</button></div>
{:else if !st}
  <div class="boot soft">Memuat…</div>
{:else if st.needs_setup}
  <Auth mode="setup" version={st.version} ondone={load} />
{:else if !st.authenticated}
  <Auth mode="login" version={st.version} ondone={load} />
{:else}
  <Shell {st} reload={load} />
{/if}

<style>
  .boot { height: 100%; display: grid; place-content: center; gap: 12px; text-align: center; padding: 24px; }
</style>
