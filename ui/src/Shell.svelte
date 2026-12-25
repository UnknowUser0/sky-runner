<script>
  // Workspace admin.
  import { route } from './lib/router.svelte.js'
  import { get, post } from './lib/api.js'
  import { live } from './lib/live.js'
  import { setWs } from './lib/workspace.svelte.js'
  import { fleetState } from './lib/state.js'
  import { spaces } from './lib/nav.js'
  import Frame from './lib/Frame.svelte'
  import Palette from './lib/Palette.svelte'
  import NotFound from './lib/NotFound.svelte'
  import Overview from './pages/Overview.svelte'
  import Hosts from './pages/Hosts.svelte'
  import Host from './pages/Host.svelte'
  import Jobs from './pages/Jobs.svelte'
  import Job from './pages/Job.svelte'
  import Tenants from './pages/Tenants.svelte'
  import Tenant from './pages/Tenant.svelte'
  import Limits from './pages/Limits.svelte'
  import Labels from './pages/Labels.svelte'
  import Users from './pages/Users.svelte'
  import Sandboxes from './pages/Sandboxes.svelte'
  import Cli from './pages/user/Cli.svelte'
  import Notes from './pages/Notes.svelte'
  import Settings from './pages/Settings.svelte'
  import Log from './pages/Log.svelte'
  import { tr } from './lib/i18n.js'

  let { st, reload } = $props()
  let palette = $state(false)
  // Ringkasan armada dimuat sekali di sini: dipakai menu, Ringkasan, Host, dan Label.
  let fleet = $state({ o: null, err: '' })
  async function load() {
    try {
      fleet = { o: await get('/overview'), err: '' }
    } catch (e) {
      fleet.err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['hosts', 'jobs'], load, 30000)
  })
  $effect(() => live(['notifications'], reload)) // versi baru langsung menandai menu Pembaruan

  const section = $derived(route.seg[0] ?? '')
  const id = $derived(route.seg[1])
  const state = $derived(fleet.o ? fleetState({ configured: st.github_configured, o: fleet.o }) : null)
  const down = $derived(fleet.o?.fleet.down ?? 0)
  const nav = $derived([
    { key: '', label: tr('Ringkasan'), icon: 'home' },
    { key: 'jobs', label: tr('Job'), icon: 'job' },
    { label: tr('Mesin'), icon: 'host', items: [
      { key: 'hosts', label: tr('Host'), icon: 'host', count: down, countLabel: tr('host terputus') },
      { key: 'labels', label: tr('Label'), icon: 'tag' },
      { key: 'sandboxes', label: 'Sandbox', icon: 'term' },
    ] },
    { label: tr('Akses'), icon: 'users', items: [
      { key: 'tenants', label: tr('Tenant'), icon: 'tenant' },
      { key: 'users', label: tr('Pengguna') },
      { key: 'limits', label: tr('Limit') },
    ] },
    { label: tr('Pengaturan'), icon: 'gear', items: [
      { key: 'settings/github', label: 'GitHub App', flag: !st.github_configured },
      { key: 'settings/forges', label: tr('Gitea dan GitLab') },
      { key: 'settings/updates', label: tr('Pembaruan'), flag: !!st.update?.available },
      { key: 'settings/account', label: tr('Akun') },
    ] },
  ])
  const space = { name: tr('Workspace admin'), items: spaces('admin', setWs) }

  async function logout() {
    await post('/logout').catch(() => {})
    await reload()
  }
</script>

<Frame {nav} {space} tabs={['', 'jobs', 'hosts', 'tenants']} onsearch={() => (palette = true)} onlogout={logout}
  account={{ name: st.user.email, href: '#/settings/account', avatar: st.user.avatar }}>
  {#if section === ''}<Overview {st} {fleet} {state} />
  {:else if section === 'hosts' && id}<Host {id} want={st.agent_version} reload={load} />
  {:else if section === 'hosts'}<Hosts {fleet} want={st.agent_version} reload={load} />
  {:else if section === 'jobs' && id}<Job {id} admin />
  {:else if section === 'jobs'}<Jobs />
  {:else if section === 'tenants' && id}<Tenant {id} />
  {:else if section === 'tenants'}<Tenants />
  {:else if section === 'limits'}<Limits />
  {:else if section === 'labels'}<Labels {fleet} />
  {:else if section === 'sandboxes'}<Sandboxes />
  {:else if section === 'cli' && id}<Cli code={id} />
  {:else if section === 'users'}<Users {st} {reload} />
  {:else if section === 'notifications'}<Notes admin />
  {:else if section === 'settings'}<Settings {st} {reload} onlogout={logout} />
  {:else if section === 'logs' && id}<Log {id} />
  {:else}<NotFound />{/if}
</Frame>

<Palette bind:open={palette} onlogout={logout} />
