<script>
  // Workspace admin.
  import { route } from './lib/router.svelte.js'
  import { get, post } from './lib/api.js'
  import { live } from './lib/live.js'
  import { setWs } from './lib/workspace.svelte.js'
  import { fleetWeather } from './lib/weather.js'
  import Frame from './lib/Frame.svelte'
  import Icon from './lib/Icon.svelte'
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
  import Notes from './pages/Notes.svelte'
  import Settings from './pages/Settings.svelte'

  let { st, reload } = $props()
  let palette = $state(false)
  // Data armada dimuat sekali di sini: dipakai cuaca di sidebar, Ringkasan, dan Host.
  let fleet = $state({ o: null, hosts: null, err: '' })
  async function load() {
    try {
      const [o, hosts] = await Promise.all([get('/overview'), get('/hosts')])
      fleet = { o, hosts, err: '' }
    } catch (e) {
      fleet.err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['hosts', 'jobs'], load, 30000)
  })

  const section = $derived(route.seg[0] ?? '')
  const id = $derived(route.seg[1])
  const weather = $derived(fleet.o ? fleetWeather({ configured: st.github_configured, hosts: fleet.hosts, o: fleet.o }) : null)
  const down = $derived(fleet.hosts?.filter((h) => h.status === 'unhealthy').length ?? 0)
  const attention = $derived(!st.github_configured || !!st.update?.available)
  const nav = $derived([
    { key: '', label: 'Ringkasan', icon: 'home' },
    { key: 'hosts', label: 'Host', icon: 'host', count: down, bad: true, countLabel: 'host terputus' },
    { key: 'jobs', label: 'Job', icon: 'job' },
    { key: 'tenants', label: 'Tenant', icon: 'tenant', gap: true },
    { key: 'limits', label: 'Limit', icon: 'limit' },
    { key: 'labels', label: 'Label', icon: 'tag' },
    { key: 'users', label: 'Pengguna', icon: 'users' },
  ])
  const menu = { key: 'menu', label: 'Menu', icon: 'menu', also: ['tenants', 'limits', 'labels', 'users', 'settings'] }
  const settings = $derived({ key: 'settings', label: 'Pengaturan', icon: 'gear', flag: attention })
  const swap = { label: 'Workspace pengguna', icon: 'swap', run: () => setWs('user') }

  async function logout() {
    await post('/logout').catch(() => {})
    await reload()
  }
</script>

<Frame {nav} {weather} tabs={['', 'hosts', 'jobs', 'notifications', menu]} foot={[swap, settings]} onsearch={() => (palette = true)}
  account={{ name: st.user.email, sub: 'Admin', href: '#/settings/account', key: 'account', avatar: st.user.avatar }}>
  {#if section === ''}<Overview {st} {fleet} {weather} />
  {:else if section === 'hosts' && id}<Host {id} {fleet} want={st.agent_version} reload={load} />
  {:else if section === 'hosts'}<Hosts {fleet} want={st.agent_version} reload={load} />
  {:else if section === 'jobs' && id}<Job {id} admin />
  {:else if section === 'jobs'}<Jobs />
  {:else if section === 'tenants' && id}<Tenant {id} />
  {:else if section === 'tenants'}<Tenants />
  {:else if section === 'limits'}<Limits />
  {:else if section === 'labels'}<Labels {fleet} />
  {:else if section === 'users'}<Users {st} />
  {:else if section === 'notifications'}<Notes admin />
  {:else if section === 'settings'}<Settings {st} {reload} onlogout={logout} />
  {:else if section === 'menu'}
    <div class="body menu">
      <h1>Menu</h1>
      <div>
        <button onclick={() => (palette = true)}><Icon name="search" size={24} />Cari</button>
        {#each [...nav.slice(3), settings] as n}<a href={'#/' + n.key}><Icon name={n.icon} size={24} />{n.label}{#if n.flag}<span class="error">perlu ditangani</span>{/if}</a>{/each}
        <button onclick={swap.run}><Icon name="swap" size={24} />Workspace pengguna</button>
      </div>
      <a class="panel" href="#/settings/account"><b>{st.user.email}</b><small class="soft">Akun, tampilan, keluar</small></a>
    </div>
  {:else}<NotFound />{/if}
</Frame>

<Palette bind:open={palette} onlogout={logout} />

<style>
  .menu button, .menu div > a { width: 100%; display: flex; align-items: center; gap: 16px; min-height: 60px; padding: 0 14px; border: 0; border-radius: 18px; background: none; font-size: 20px; font-weight: 600; text-align: left; text-decoration: none; }
  .menu button:hover, .menu div > a:hover { background: var(--fill); }
  .menu .error { margin-left: auto; font-size: 16px; }
  .panel { text-decoration: none; }
</style>
