<script>
  import { get, api } from '../../lib/api.js'
  import Head from '../../lib/Head.svelte'
  import NotFound from '../../lib/NotFound.svelte'
  let { id, me, reload } = $props()
  const t = $derived(me.installations.find((x) => String(x.installation_id) === id))
  let cfg = $state(null)
  let err = $state('')
  let saved = $state('')
  let busy = $state(false)
  let q = $state('')
  $effect(() => {
    const path = `/me/installations/${encodeURIComponent(id)}/repos`
    cfg = null
    get(path).then((r) => (cfg = r), (e) => (err = e.message))
  })
  const shown = $derived(cfg?.repos.filter((r) => r.full_name.toLowerCase().includes(q.toLowerCase())) ?? [])
  const picked = $derived(cfg?.repos.filter((r) => r.selected) ?? [])
  async function save(e) {
    e.preventDefault()
    busy = true
    err = saved = ''
    try {
      const r = await api('PUT', `/me/installations/${id}/repos`, { mode: cfg.mode, repos: picked.map((x) => x.full_name) })
      saved = r.mode === 'all' ? 'Disimpan. Semua repo boleh memakai runner.' : `Disimpan. ${r.count} repo boleh memakai runner.`
      await reload()
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

{#if !t}<NotFound title="Akun tidak ditemukan" text="Akun GitHub ini tidak terkait dengan Anda." back={['#/repos', 'Semua akun']} />{:else}
  <div class="body">
    <Head title="Repo di {t.login}" sub="Tentukan repo mana yang boleh memakai runner." back={['#/repos', 'Semua akun']} />
    {#if cfg}
      <form class="narrow" onsubmit={save}>
        <fieldset>
          <legend class="h2">Siapa yang boleh memakai</legend>
          <label class="check"><input type="radio" bind:group={cfg.mode} value="all" /><span>Semua repo<small>Termasuk repo yang dibuat nanti.</small></span></label>
          <label class="check"><input type="radio" bind:group={cfg.mode} value="selected" /><span>Hanya repo yang saya pilih</span></label>
        </fieldset>
        {#if cfg.mode === 'selected'}
          <input class="input" type="search" bind:value={q} placeholder="Cari repo" aria-label="Cari repo" />
          <div class="list" role="group" aria-label="Pilih repo">
            {#each shown as r (r.full_name)}<label class="check"><input type="checkbox" bind:checked={r.selected} /><span>{r.full_name.split('/').at(-1)}{#if r.private}<small>Privat</small>{/if}</span></label>{:else}<p class="soft">Tidak ada repo yang cocok.</p>{/each}
          </div>
          <p class="soft">Repo tidak muncul? Beri akses ke GitHub App dulu, lalu <a href="/auth/github/start">segarkan dari GitHub</a>.</p>
        {/if}
        {#if err}<p class="error" role="alert">{err}</p>{/if}
        <div class="acts" style="margin-top: 26px"><button class="btn main" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan pilihan'}</button><span role="status">{saved || (cfg.mode === 'selected' ? picked.length + ' repo dipilih' : '')}</span></div>
      </form>
    {:else if err}<p class="error" role="alert">{err}</p>{:else}<p class="soft">Mengambil daftar repo dari GitHub…</p>{/if}
  </div>
{/if}

<style>
  legend { margin-bottom: 8px; }
  .input { max-width: 360px; margin: 18px 0 14px; }
  .list { margin-bottom: 14px; }
  .list .check { border-top: 1px solid var(--line); padding: 12px 0; }
</style>
