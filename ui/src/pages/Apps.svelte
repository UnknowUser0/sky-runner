<script>
  // Satu halaman untuk ketiga platform: GitHub App, aplikasi OAuth GitLab dan Gitea, serta koneksi access token.
  import { get } from '../lib/api.js'
  import { platformName } from '../lib/platform.js'
  import Icon from '../lib/Icon.svelte'
  import GitHub from './AppGitHub.svelte'
  import Forge from './AppForge.svelte'
  import { tr, trh } from '../lib/i18n.js'

  let { platform = 'github', reloadState } = $props()
  let gh = $state(null)
  let forge = $state(null)
  let err = $state('')

  const load = () => Promise.all([get('/github'), get('/forges')]).then(([a, b]) => ((gh = a), (forge = b), (err = '')), (e) => (err = e.message))
  load()
  // Dipanggil setelah menyimpan: status di sini, dan tombol masuk serta menu di luar.
  const reload = () => Promise.all([load(), reloadState()])

  const app = (p) => forge.apps.find((a) => a.kind === p)
  const status = (p) => {
    const tokens = forge.forges.filter((f) => f.kind === p).length
    if (p === 'github') return gh.status.oauth_configured && gh.status.configured ? tr('aktif') : gh.status.configured ? tr('login belum aktif') : tr('belum terhubung')
    return app(p).connected ? tr('aktif') : tokens ? tr('lewat token') : tr('belum terhubung')
  }
</script>

{#if err}<p class="error" role="alert">{err}</p>{/if}
{#if gh && forge}
  <nav class="chips" aria-label={tr('Platform')}>
    {#each ['github', 'gitlab', 'gitea'] as p}
      <a class="chip" href={'#/settings/apps/' + p} aria-current={platform === p ? 'page' : undefined}><Icon name={p} />{platformName(p)}<span class="st">{status(p)}</span></a>
    {/each}
  </nav>
  {#if !gh.public_reachable}
    <div class="note warn"><p><b>{tr('Server ini tidak bisa dijangkau dari internet.')}</b> {@html trh('<code>{homepage_url}</code> bukan alamat https publik. Isi <code>SKY_PUBLIC_URL</code> dengan domain https atau tunnel supaya job bisa masuk.', { homepage_url: gh.homepage_url })}</p></div>
  {/if}
  {#if platform === 'github'}<GitHub d={gh} {reload} />
  {:else if app(platform)}{#key platform}<Forge app={app(platform)} forges={forge.forges.filter((f) => f.kind === platform)} {reload} />{/key}
  {:else}<p class="soft">{tr('Bagian pengaturan ini tidak ada.')}</p>{/if}
{:else if !err}<p class="soft wait">{tr('Memuat…')}</p>{/if}

<style>
  .chip { min-height: 48px; }
  .st { font-size: 16px; font-weight: 400; opacity: 0.85; }
  .st::before { content: '('; }
  .st::after { content: ')'; }
</style>
