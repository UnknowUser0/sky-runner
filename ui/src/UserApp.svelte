<script>
  import { live } from './lib/live.js'
  // Workspace pengguna: masuk dengan GitHub, pilih repo, pakai di workflow.
  import { get, api, post } from './lib/api.js'
  import { ago, duration } from './lib/format.js'
  import { theme, setTheme } from './lib/theme.svelte.js'
  import { showLimit } from './lib/limits.js'
  import Logo from './lib/Logo.svelte'
  import Status from './lib/Status.svelte'
  import CopyField from './lib/CopyField.svelte'
  import Bell from './lib/Bell.svelte'
  import Icon from './lib/Icon.svelte'
  import { setWs } from './lib/workspace.svelte.js'
  import { githubError } from './lib/flash.js'

  let { st, reload } = $props()
  let me = $state(null)
  let jobs = $state([])
  let err = $state('')
  let open = $state(null) // installation_id yang sedang dikonfigurasi
  const u = $derived(st.user)

  async function load() {
    try {
      ;[me, jobs] = await Promise.all([get('/me'), get('/me/jobs')])
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['jobs', 'tenants', 'notifications'], load, 30000)
  })
  async function logout() {
    await post('/logout').catch(() => {})
    await reload()
  }

  // --- pilihan repo untuk satu instalasi ---
  let cfg = $state(null)
  let cfgErr = $state('')
  let saved = $state('')
  let busy = $state(false)
  let filter = $state('')
  async function configure(id) {
    if (open === id) return (open = null)
    open = id
    cfg = null
    cfgErr = saved = filter = ''
    try {
      cfg = await get(`/me/installations/${id}/repos`)
    } catch (e) {
      cfgErr = e.message
    }
  }
  const shown = $derived(cfg ? cfg.repos.filter((r) => r.full_name.toLowerCase().includes(filter.toLowerCase())) : [])
  const picked = $derived(cfg ? cfg.repos.filter((r) => r.selected).length : 0)
  async function save(id) {
    busy = true
    cfgErr = saved = ''
    try {
      const r = await api('PUT', `/me/installations/${id}/repos`, { mode: cfg.mode, repos: cfg.repos.filter((x) => x.selected).map((x) => x.full_name) })
      saved = r.mode === 'all' ? 'Semua repo di akun ini boleh memakai runner.' : `${r.count} repo diaktifkan.`
      await load()
    } catch (e) {
      cfgErr = e.message
    } finally {
      busy = false
    }
  }
  const pct = (a, b) => Math.min(100, b ? Math.round((a * 100) / b) : 0)
  const snippet = `jobs:\n  build:\n    runs-on: sky-runner-medium\n    steps:\n      - uses: actions/checkout@v4\n      - run: echo "jalan di microVM sky-runner"`
</script>

<header class="top">
  <span class="brand"><Logo size={30} /><span>sky-runner</span></span>
  <div class="right">
    <span class="who">{#if u.avatar}<img src={u.avatar} alt="" width="26" height="26" />{/if}<span>{u.github_login ? '@' + u.github_login : u.email}</span></span>
    <Bell links={false} />
    {#if u.role === 'admin'}<button class="btn" onclick={() => setWs('admin')}><Icon name="swap" size={15} />Workspace admin</button>{/if}
    <button class="btn quiet" onclick={() => setTheme(theme.mode === 'dark' ? 'light' : 'dark')}>{theme.mode === 'dark' ? 'Terang' : 'Gelap'}</button>
    <button class="btn" onclick={logout}>Keluar</button>
  </div>
</header>

<main class="page">
  <div class="pagehead"><div><h1>Runner untuk repo Anda</h1><p class="soft">Pilih repo yang boleh memakai runner, lalu tulis <code>runs-on: sky-runner-medium</code> di workflow GitHub Actions. Tidak ada yang perlu dipasang.</p></div></div>
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if githubError}<p class="error" role="alert">{githubError}</p>{/if}

  {#if me}
    {#if !u.github_login}
      <section class="start">
        <h2>Kaitkan akun GitHub Anda</h2>
        <p class="soft">Akun ini ({u.email}) belum terhubung ke GitHub. Kaitkan dulu supaya sky-runner tahu akun dan organisasi mana yang boleh Anda atur.</p>
        <div class="acts">
          {#if st.github_link}<a class="btn primary" href="/auth/github/start">Kaitkan GitHub</a>{:else}<p class="hint">Admin belum mengatur login GitHub (Client ID dan secret). Hubungi admin.</p>{/if}
        </div>
      </section>
    {:else if me.installations.length === 0}
      <section class="start">
        <h2>Pasang GitHub App di akun atau organisasi Anda</h2>
        <p class="soft">Belum ada akun GitHub yang terhubung. Pasang App ini, pilih repo yang ingin dijalankan di sini, lalu kembali ke halaman ini.</p>
        <div class="acts">
          {#if me.install_url}<a class="btn primary" href={me.install_url} target="_blank" rel="noreferrer noopener">Pasang GitHub App</a>{:else}<p class="hint">Admin belum menghubungkan GitHub App.</p>{/if}
          <a class="btn" href="/auth/github/start">Sudah memasang? Segarkan</a>
        </div>
      </section>
    {:else}
      <section>
        <div class="sec"><h2>Akun dan organisasi</h2>
          <span class="links">{#if me.install_url}<a href={me.install_url} target="_blank" rel="noreferrer noopener">Tambah akun/organisasi</a>{/if}<a href="/auth/github/start">Segarkan dari GitHub</a></span>
        </div>
        <div class="rows">
          {#each me.installations as t (t.installation_id)}
            <div class="inst">
              <button class="row irow" onclick={() => configure(t.installation_id)} aria-expanded={open === t.installation_id}>
                <span><b>{t.login}</b><small class="soft">{t.type === 'Organization' ? 'organisasi' : 'pribadi'}</small></span>
                <span class="soft">{t.suspended ? 'ditangguhkan admin' : t.repo_mode === 'selected' ? `${t.repo_count} repo dipilih` : 'semua repo'}</span>
                <span class="soft">{open === t.installation_id ? 'Tutup' : 'Atur repo'}</span>
              </button>
              <div class="use">
                {#each [['VM bersamaan', t.active_vms, t.max_parallel], ['Job hari ini', t.jobs_today, t.max_jobs], ['Menit hari ini', Math.round(t.minutes_today), t.max_minutes]] as [label, a, m]}
                  {#if t.unlimited}
                    <span class="m"><small class="soft">{label}: {a}</small><span class="inf"><Icon name="infinity" size={18} />Tanpa batas</span></span>
                  {:else}
                    <span class="m"><small class="soft">{label}: {a} dari {m || 'tanpa batas'}</small><span class="bar"><i style:width={pct(a, m) + '%'} class:hot={pct(a, m) >= 90}></i></span></span>
                  {/if}
                {/each}
              </div>
              {#if open === t.installation_id}
                <div class="cfg">
                  {#if !cfg && !cfgErr}<p class="soft">Mengambil daftar repo dari GitHub…</p>{/if}
                  {#if cfg}
                    <fieldset>
                      <legend class="sr">Repo yang boleh memakai runner</legend>
                      <label class="check"><input type="radio" bind:group={cfg.mode} value="all" /><span>Semua repo di {t.login}<span class="hint" style="display:block">Termasuk repo baru yang dibuat nanti.</span></span></label>
                      <label class="check"><input type="radio" bind:group={cfg.mode} value="selected" /><span>Hanya repo yang saya pilih</span></label>
                    </fieldset>
                    {#if cfg.mode === 'selected'}
                      <input class="input" type="search" bind:value={filter} placeholder="Cari repo" aria-label="Cari repo" />
                      <div class="repos" role="group" aria-label="Pilih repo">
                        {#each shown as r (r.full_name)}
                          <label class="check"><input type="checkbox" bind:checked={r.selected} /><span>{r.full_name}{#if r.private}<span class="hint" style="margin-left:8px">privat</span>{/if}</span></label>
                        {:else}<p class="soft">Tidak ada repo yang cocok. Repo yang tampil hanya yang diberikan ke GitHub App di akun ini.</p>{/each}
                      </div>
                      <p class="hint">{picked} repo dipilih.</p>
                    {/if}
                    {#if cfgErr}<p class="error" role="alert">{cfgErr}</p>{/if}
                    {#if saved}<p role="status">{saved}</p>{/if}
                    <button class="btn primary" disabled={busy} onclick={() => save(t.installation_id)} style="justify-self:start">{busy ? 'Menyimpan…' : 'Simpan'}</button>
                  {:else if cfgErr}<p class="error" role="alert">{cfgErr}</p>{/if}
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </section>

      <section>
        <h2>Pakai di workflow</h2>
        <p class="soft" style="margin:6px 0 12px">Ukuran yang tersedia: <code>sky-runner-small</code>, <code>sky-runner-medium</code>, <code>sky-runner-large</code>. Tiap job berjalan di microVM baru yang dibuang setelah selesai.</p>
        <CopyField label="Contoh workflow" value={snippet} multiline />
      </section>
    {/if}

    <section>
      <div class="sec"><h2>Job terbaru</h2></div>
      {#if jobs.length === 0}
        <p class="empty">Belum ada job. Push ke repo yang sudah diaktifkan dan job pertama muncul di sini.</p>
      {:else}
        <div class="rows">
          {#each jobs.slice(0, 30) as j (j.id)}
            <div class="row jrow">
              <span><span class="mono">#{j.id}</span> {j.repo}<small class="soft">{j.label}{j.reject_reason ? ': ' + j.reject_reason : ''}</small></span>
              <span class="right2"><Status status={j.status === 'completed' && j.conclusion === 'failure' ? 'failed' : j.status} /><small class="soft">{j.status === 'queued' ? ago(j.queued_at) : j.started_at ? duration(j.started_at, j.completed_at) : ago(j.queued_at)}</small></span>
            </div>
          {/each}
        </div>
      {/if}
    </section>
  {:else if !err}<p class="soft">Memuat…</p>{/if}
</main>

<style>
  .top { position: sticky; top: 0; z-index: 20; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 0 24px; height: 56px; background: var(--paper); border-bottom: 1px solid var(--ink); }
  .brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-stretch: 115%; font-size: 16px; }
  .right { display: flex; align-items: center; gap: 6px; }
  .who { display: flex; align-items: center; gap: 8px; margin-right: 6px; }
  .who img { border-radius: 50%; border: 1px solid var(--rule-strong); }
  section { margin-bottom: 44px; }
  h2 { font-size: 17px; font-stretch: 108%; }
  .sec { display: flex; justify-content: space-between; align-items: baseline; margin-bottom: 10px; flex-wrap: wrap; gap: 8px; }
  .links { display: flex; gap: 18px; font-size: 13px; }
  .links a { color: var(--soft); }
  small { display: block; font-size: 13px; }
  .start { padding: 28px; border: 1px solid var(--ink); background: var(--sheet); display: grid; gap: 12px; max-width: 640px; }
  .acts { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 4px; }
  .acts .btn { text-decoration: none; }
  .inst { border-bottom: 1px solid var(--rule); }
  .irow { grid-template-columns: 1fr auto auto; border-bottom: 0; }
  .use { display: grid; grid-template-columns: repeat(3, 1fr); gap: 16px; padding: 0 4px 14px; }
  .m { display: grid; gap: 5px; }
  .inf { display: flex; align-items: center; gap: 6px; color: var(--cobalt); font-weight: 600; font-size: 13px; height: 6px; line-height: 6px; margin-top: 4px; }
  .bar { display: block; height: 6px; background: var(--rule); }
  .bar i { display: block; height: 100%; background: var(--cobalt); }
  .bar i.hot { background: var(--red); }
  .cfg { display: grid; gap: 14px; padding: 6px 4px 22px; max-width: 560px; }
  fieldset { border: 0; padding: 0; margin: 0; display: grid; gap: 10px; }
  .repos { display: grid; gap: 8px; max-height: 280px; overflow-y: auto; padding: 10px 12px; border: 1px solid var(--rule-strong); background: var(--sheet); }
  .jrow { grid-template-columns: 1fr auto; }
  .right2 { display: grid; justify-items: end; }
  @media (max-width: 720px) {
    .top { padding: 0 16px; }
    .who span { display: none; }
    .use { grid-template-columns: 1fr; gap: 8px; }
    .irow { grid-template-columns: 1fr auto; }
    .irow > :nth-child(2) { grid-column: 1; grid-row: 2; }
  }
</style>
