<script>
  // Workspace pengguna: kaitkan GitHub, GitLab, atau Gitea, pilih repo, pilih label, pantau job sendiri.
  import { get, post } from './lib/api.js'
  import { live } from './lib/live.js'
  import { route } from './lib/router.svelte.js'
  import { setWs } from './lib/workspace.svelte.js'
  import { userState } from './lib/state.js'
  import { userName } from './lib/format.js'
  import { isForge, platformName } from './lib/platform.js'
  import { spaces } from './lib/nav.js'
  import Frame from './lib/Frame.svelte'
  import Head from './lib/Head.svelte'
  import NotFound from './lib/NotFound.svelte'
  import Account from './pages/Account.svelte'
  import Job from './pages/Job.svelte'
  import Notes from './pages/Notes.svelte'
  import Home from './pages/user/Home.svelte'
  import Jobs from './pages/user/Jobs.svelte'
  import Labels from './pages/user/Labels.svelte'
  import Repo from './pages/user/Repo.svelte'
  import RepoForge from './pages/user/RepoForge.svelte'
  import Repos from './pages/user/Repos.svelte'
  import Cli from './pages/user/Cli.svelte'
  import Sandboxes from './pages/user/Sandboxes.svelte'
  import Log from './pages/Log.svelte'
  import { tr } from './lib/i18n.js'

  let { st, reload } = $props()
  let me = $state(null)
  let labels = $state([])
  let err = $state('')
  async function load() {
    try {
      ;[me, labels] = await Promise.all([get('/me'), get('/me/labels')])
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['jobs', 'tenants', 'labels', 'hosts'], load, 30000)
  })
  async function logout() {
    await post('/logout').catch(() => {})
    await reload()
  }

  const section = $derived(route.seg[0] ?? '')
  const id = $derived(route.seg[1])
  const running = $derived(me ? me.installations.reduce((n, t) => n + t.active_vms, 0) : 0)
  const state = $derived(me && userState({ me, running }))
  const admin = $derived(st.user.role === 'admin')
  const nav = $derived([
    { key: '', label: tr('Beranda'), icon: 'home' },
    { key: 'jobs', label: tr('Job'), icon: 'job' },
    { key: 'labels', label: tr('Label runner'), short: tr('Label'), icon: 'tag' },
    me?.installations.length
      ? { label: tr('Repo'), icon: 'repo', items: [{ key: 'repos', label: tr('Semua akun'), short: tr('Repo'), icon: 'repo' }, ...me.installations.map((t) => ({ key: 'repos/' + t.installation_id, label: isForge(t.provider) ? `${t.login} (${platformName(t.provider)})` : t.login }))] }
      : { key: 'repos', label: tr('Repo'), icon: 'repo' },
    { key: 'sandboxes', label: 'Sandbox', icon: 'term' },
  ])
  const space = $derived({ name: admin ? tr('Workspace pengguna') : tr('Workspace saya'), items: spaces(admin ? 'user' : null, setWs) })
  // Notifikasi admin menautkan ke halaman workspace admin.
  const opennote = (e, n) => admin && !n.kind.startsWith('sandbox_') && (e.preventDefault(), setWs('admin', n.link))
</script>

<Frame {nav} {space} {opennote} tabs={['', 'jobs', 'repos', 'sandboxes']} onlogout={logout}
  account={{ name: st.user.github_login ? '@' + st.user.github_login : userName(st.user), href: '#/account', avatar: st.user.avatar }}>
  {#if err}<div class="body" style="padding-bottom: 0"><p class="error" role="alert">{err}</p></div>{/if}
  {#if section === '' && me}<Home {st} {me} {labels} {state} />
  {:else if section === 'jobs' && id}<Job {id} />
  {:else if section === 'jobs'}<Jobs />
  {:else if section === 'labels' && me}<Labels {me} {labels} />
  {:else if section === 'repos' && me && id}{#key id}{#if isForge(me.installations.find((t) => String(t.installation_id) === id)?.provider)}<RepoForge {id} {me} reload={load} />{:else}<Repo {id} {me} reload={load} />{/if}{/key}
  {:else if section === 'repos' && me}<Repos {st} {me} />
  {:else if section === 'sandboxes'}<Sandboxes {id} {me} />
  {:else if section === 'cli' && id}<Cli code={id} />
  {:else if section === 'logs' && id}<Log {id} />
  {:else if section === 'notifications'}<Notes {admin} />
  {:else if ['account', 'settings'].includes(section)}<div class="body"><Head title={tr('Akun saya')} /><Account {st} onlogout={logout} reload={() => Promise.all([reload(), load()])} user /></div>
  {:else if ['', 'labels', 'repos'].includes(section)}{#if !err}<div class="body soft wait">{tr('Memuat…')}</div>{/if}
  {:else}<NotFound />{/if}
</Frame>
