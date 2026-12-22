<script>
  // Workspace pengguna: kaitkan GitHub, pilih repo, pilih label, pantau job sendiri.
  import { get, post } from './lib/api.js'
  import { live } from './lib/live.js'
  import { route } from './lib/router.svelte.js'
  import { setWs } from './lib/workspace.svelte.js'
  import { userWeather } from './lib/weather.js'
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
  import Repos from './pages/user/Repos.svelte'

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
  const weather = $derived(me && { ...userWeather({ me, running }), short: !me.installations.length ? 'Lanjutkan persiapan' : running ? `${running} job berjalan` : 'Tidak ada job berjalan' })
  const admin = $derived(st.user.role === 'admin')
  const nav = [
    { key: '', label: 'Beranda', icon: 'home' },
    { key: 'jobs', label: 'Job', icon: 'job' },
    { key: 'labels', label: 'Label runner', short: 'Label', icon: 'tag' },
    { key: 'repos', label: 'Repo', icon: 'repo' },
  ]
  const foot = $derived(admin ? [{ label: 'Workspace admin', icon: 'swap', run: () => setWs('admin') }] : [])
</script>

<Frame {nav} {weather} {foot} tabs={['', 'jobs', 'labels', 'repos', { key: 'account', label: 'Akun', icon: 'users', also: ['settings'] }]}
  account={{ name: st.user.github_login ? '@' + st.user.github_login : st.user.email, sub: 'Akun saya', href: '#/account', key: 'account', avatar: st.user.avatar }}>
  {#if err}<div class="body" style="padding-bottom: 0"><p class="error" role="alert">{err}</p></div>{/if}
  {#if section === '' && me}<Home {st} {me} {labels} {weather} />
  {:else if section === 'jobs' && id}<Job {id} />
  {:else if section === 'jobs'}<Jobs />
  {:else if section === 'labels' && me}<Labels {me} {labels} />
  {:else if section === 'repos' && me && id}<Repo {id} {me} reload={load} />
  {:else if section === 'repos' && me}<Repos {st} {me} />
  {:else if section === 'notifications'}<Notes {admin} />
  {:else if ['account', 'settings'].includes(section)}<div class="body"><Head title="Akun saya" /><Account {st} onlogout={logout} user /></div>
  {:else if ['', 'labels', 'repos'].includes(section)}{#if !err}<div class="body soft">Memuat…</div>{/if}
  {:else}<NotFound />{/if}
</Frame>
