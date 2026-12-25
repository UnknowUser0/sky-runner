<script>
  // Repo GitLab atau Gitea: diaktifkan satu per satu, webhook-nya dipasang dan dihapus server.
  import { api, get } from '../../lib/api.js'
  import { confirmDialog } from '../../lib/confirm.svelte.js'
  import { platformName } from '../../lib/platform.js'
  import { pageNo, paged, qs } from '../../lib/paged.svelte.js'
  import { href, replaceQuery, route } from '../../lib/router.svelte.js'
  import Head from '../../lib/Head.svelte'
  import Pager from '../../lib/Pager.svelte'
  import Search from '../../lib/Search.svelte'
  import Status from '../../lib/Status.svelte'
  import { tr } from '../../lib/i18n.js'

  let { id, me, reload } = $props()
  const t = $derived(me.installations.find((x) => String(x.installation_id) === id))
  const name = $derived(platformName(t?.provider))
  const base = $derived(`/me/installations/${encodeURIComponent(id)}/repos`)
  const q = $derived(route.q.q ?? '')
  const list = paged(() => base + qs({ q, page: pageNo() }), [], 300000)
  const d = $derived(list.d)
  let busy = $state('') // nomor repo yang sedang diubah, atau 'all'
  let err = $state('')
  let status = $state('')
  let alive = true
  $effect(() => () => (alive = false)) // meninggalkan halaman menghentikan "Aktifkan semua"

  const put = (r, on) => api(on ? 'PUT' : 'DELETE', `${base}/${r.id}`)
  async function toggle(r) {
    busy = String(r.id)
    err = status = ''
    try {
      await put(r, !r.selected)
      status = r.selected ? tr('{repo} dimatikan.', { repo: r.full_name }) : tr('{repo} aktif. Job berikutnya berjalan di sini.', { repo: r.full_name })
    } catch (x) {
      err = `${r.full_name}: ${x.message}`
    }
    await Promise.all([list.reload(), reload()])
    busy = ''
  }
  async function all() {
    const n = d.all - d.selected
    if (!(await confirmDialog({ title: tr('Aktifkan {n} repo?', { n }), message: tr('Webhook dipasang di setiap repo {name} yang bisa Anda atur, termasuk milik grup atau organisasi.', { name }), action: tr('Aktifkan semua') }))) return
    busy = 'all'
    err = ''
    let done = 0, failed = 0
    try {
      const todo = []
      for (let page = 1, seen = 0; ; page++) {
        const r = await get(base + qs({ page }))
        todo.push(...r.items.filter((x) => !x.selected))
        seen += r.items.length
        if (!r.items.length || seen >= r.total) break
      }
      for (const r of todo) {
        if (!alive) return
        status = tr('Mengaktifkan {done} dari {n}…', { done: done + failed + 1, n: todo.length })
        await put(r, true).then(() => done++, (x) => (failed++, (err = `${r.full_name}: ${x.message}`)))
      }
      status = failed ? tr('{done} repo aktif, {failed} gagal.', { done, failed }) : tr('{done} repo aktif.', { done })
    } catch (x) {
      err = x.message
      status = ''
    }
    await Promise.all([list.reload(), reload()])
    busy = ''
  }
</script>

<div class="body">
  <Head title={tr('Repo di {login}', { login: t.login })} sub={tr('Aktifkan repo {name} yang job-nya boleh berjalan di sini. Webhook dipasang otomatis.', { name })} back={['#/repos', tr('Semua akun')]}>
    {#if d && d.selected < d.all}<button class="btn" disabled={!!busy} onclick={all}>{tr('Aktifkan semua')}</button>{/if}
  </Head>
  {#if t.suspended}<p class="error">{tr('Ditangguhkan admin. Job baru dari akun ini tidak diterima.')}</p>{/if}
  {#if err || list.err}<div class="note bad" role="alert"><p>{err || list.err}</p>{#if list.err}<a class="btn sm" href="/auth/{t.provider}/start">{tr('Kaitkan ulang {name}', { name })}</a>{/if}</div>{/if}
  {#if d}
    <section>
      <div class="sec"><h2>{tr('{n} dari {all} repo aktif', { n: d.selected, all: d.all })}</h2><span class="soft" role="status">{status}</span></div>
      {#if d.all > 10 || q}<div class="find"><Search value={q} width="360px" label={tr('Cari repo')} onsearch={(q) => replaceQuery({ q, page: '' })} /></div>{/if}
      {#each d.items as r (r.id)}
        <div class="tr" style="--cols: minmax(0, 1fr) auto auto">
          <span><b>{r.full_name}</b><small>{r.private ? tr('Privat') : tr('Publik')}</small></span>
          {#if r.selected}<Status kind="ok" label={tr('Aktif')} />{:else}<span></span>{/if}
          <button class="btn sm" class:main={!r.selected} disabled={!!busy} onclick={() => toggle(r)} aria-label={r.selected ? tr('Matikan {name}', { name: r.full_name }) : tr('Aktifkan {name}', { name: r.full_name })}>{busy === String(r.id) ? tr('Memproses…') : r.selected ? tr('Matikan') : tr('Aktifkan')}</button>
        </div>
      {:else}<p class="soft">{q ? tr('Tidak ada repo yang cocok.') : tr('Belum ada repo yang bisa Anda atur di {name}.', { name })}</p>{/each}
      <Pager {d} label={tr('Halaman daftar repo')} link={(page) => href('/repos/' + id, { q, page })} />
      <p class="soft tip">{t.provider === 'gitlab' ? tr('Repo tidak muncul? Anda harus Maintainer atau Owner, dan CI/CD di project itu harus aktif.') : tr('Repo tidak muncul? Anda harus admin di repo itu, dan Actions harus aktif di sana.')}</p>
    </section>
  {:else if !list.err}<p class="soft">{tr('Mengambil daftar repo dari {name}…', { name })}</p>{/if}
</div>

<style>
  .find { margin: 6px 0 14px; }
  .tip { margin-top: 16px; }
  @container main (max-width: 760px) { .tr { grid-template-columns: minmax(0, 1fr) auto !important; } .tr > :global(:nth-child(2)) { display: none; } }
</style>
