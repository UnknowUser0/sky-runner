<script>
  import { api } from '../../lib/api.js'
  import { pageNo, paged, qs } from '../../lib/paged.svelte.js'
  import { href, replaceQuery, route } from '../../lib/router.svelte.js'
  import Head from '../../lib/Head.svelte'
  import Pager from '../../lib/Pager.svelte'
  import Search from '../../lib/Search.svelte'
  import NotFound from '../../lib/NotFound.svelte'
  import { tr, trh } from '../../lib/i18n.js'
  let { id, me, reload } = $props()
  const t = $derived(me.installations.find((x) => String(x.installation_id) === id))
  let mode = $state('')
  // Centang yang berbeda dari simpanan server: { nama: dipilih }. Bertahan saat pindah halaman dan mencari.
  let changes = $state({})
  let err = $state('')
  let saved = $state('')
  let busy = $state(false)
  const q = $derived(route.q.q ?? '')
  const list = paged(() => `/me/installations/${encodeURIComponent(id)}/repos` + qs({ q, page: pageNo() }), [], 300000)
  const d = $derived(list.d)
  $effect(() => {
    if (d && !mode) mode = d.mode
  })
  const picked = $derived((d?.selected ?? 0) + Object.values(changes).reduce((n, on) => n + (on ? 1 : -1), 0))
  function pick(r, on) {
    if (on === r.selected) delete changes[r.full_name]
    else changes[r.full_name] = on
  }
  async function save(e) {
    e.preventDefault()
    busy = true
    err = saved = ''
    try {
      const names = (on) => Object.keys(changes).filter((n) => changes[n] === on)
      const r = await api('PUT', `/me/installations/${id}/repos`, { mode, add: names(true), remove: names(false) })
      saved = r.mode === 'all' ? tr('Disimpan. Semua repo boleh memakai runner.') : tr('Disimpan. {count} repo boleh memakai runner.', { count: r.count })
      await Promise.all([list.reload(), reload()])
      changes = {}
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

{#if !t}<NotFound title={tr('Akun tidak ditemukan')} text={tr('Akun GitHub ini tidak terkait dengan Anda.')} back={['#/repos', tr('Semua akun')]} />{:else}
  <div class="body">
    <Head title={tr('Repo di {login}', { login: t.login })} sub={tr('Tentukan repo mana yang boleh memakai runner.')} back={['#/repos', tr('Semua akun')]} />
    {#if d && mode}
      <form class="narrow" onsubmit={save}>
        <fieldset>
          <legend class="h2">{tr('Siapa yang boleh memakai')}</legend>
          <label class="check"><input type="radio" bind:group={mode} value="all" /><span>{tr('Semua repo')}<small>{tr('Termasuk repo yang dibuat nanti.')}</small></span></label>
          <label class="check"><input type="radio" bind:group={mode} value="selected" /><span>{tr('Hanya repo yang saya pilih')}</span></label>
        </fieldset>
        {#if mode === 'selected'}
          <div class="find"><Search value={q} width="360px" label={tr('Cari repo')} onsearch={(q) => replaceQuery({ q, page: '' })} /></div>
          <div class="list" role="group" aria-label={tr('Pilih repo')}>
            {#each d.items as r (r.full_name)}<label class="check"><input type="checkbox" checked={changes[r.full_name] ?? r.selected} onchange={(e) => pick(r, e.currentTarget.checked)} /><span>{r.full_name.split('/').at(-1)}{#if r.private}<small>{tr('Privat')}</small>{/if}</span></label>{:else}<p class="soft">{tr('Tidak ada repo yang cocok.')}</p>{/each}
          </div>
          <Pager {d} label={tr('Halaman daftar repo')} link={(page) => href('/repos/' + id, { q, page })} />
          <p class="soft tip">{@html trh('Repo tidak muncul? Beri akses ke GitHub App dulu, lalu <a href="/auth/github/start">segarkan dari GitHub</a>.')}</p>
        {/if}
        {#if err || list.err}<p class="error" role="alert">{err || list.err}</p>{/if}
        <div class="acts" style="margin-top: 26px"><button class="btn main" disabled={busy}>{busy ? tr('Menyimpan…') : tr('Simpan pilihan')}</button><span role="status">{saved || (mode === 'selected' ? tr('{n} repo dipilih', { n: picked }) : '')}</span></div>
      </form>
    {:else if list.err}<p class="error" role="alert">{list.err}</p>{:else}<p class="soft">{tr('Mengambil daftar repo dari GitHub…')}</p>{/if}
  </div>
{/if}

<style>
  legend { margin-bottom: 8px; }
  .find { margin: 18px 0 14px; }
  .tip { margin-top: 14px; }
  .list { margin-bottom: 14px; }
  .list .check { border-top: 1px solid var(--line); padding: 12px 0; }
</style>
