<script>
  import { spaces } from './nav.js'
  // Pencarian cepat (Ctrl+K): loncat ke halaman, host, job, atau tenant, dan jalankan aksi umum.
  import { get } from './api.js'
  import { jobState } from './format.js'
  import { qs } from './paged.svelte.js'
  import { go } from './router.svelte.js'
  import { isDark, toggleTheme } from './theme.svelte.js'
  import Icon from './Icon.svelte'

  let { open = $bindable(false), onlogout } = $props()
  let q = $state('')
  let sel = $state(0)
  let found = $state.raw([]) // hasil dari server untuk kata yang terakhir dicari
  let busy = $state(false)

  const pages = [
    [tr('Ringkasan'), '/'], [tr('Host'), '/hosts'], [tr('Job'), '/jobs'], [tr('Tenant'), '/tenants'], [tr('Limit'), '/limits'], [tr('Label'), '/labels'], [tr('Pengguna'), '/users'],
    [tr('Notifikasi'), '/notifications'], [tr('Aplikasi'), '/settings/apps'], ['GitHub App', '/settings/apps/github'], ['GitLab', '/settings/apps/gitlab'], ['Gitea', '/settings/apps/gitea'], [tr('Pembaruan'), '/settings/updates'], [tr('Akun'), '/settings/account'],
  ]
  $effect(() => {
    if (open) q = ''
  })
  $effect(() => {
    const n = q.trim()
    busy = !!n
    if (!n) return void (found = [])
    let alive = true
    const t = setTimeout(async () => {
      const [h, t, j] = (await Promise.allSettled(['/hosts', '/tenants', '/jobs'].map((p) => get(p + qs({ q: n }))))).map((r) => r.value?.items ?? [])
      if (!alive) return
      found = [
        ...h.map((h) => ({ label: h.name, hint: tr('Host'), run: () => go('/hosts/' + h.id) })),
        ...t.map((t) => ({ label: t.login, hint: tr('Tenant'), run: () => go('/tenants/' + t.installation_id) })),
        ...j.map((j) => ({ label: `${j.repo} #${j.id}`, hint: `Job, ${jobState(j)[1]}`, run: () => go('/jobs/' + j.id) })),
      ]
      busy = false
    }, 200)
    return () => ((alive = false), clearTimeout(t))
  })

  const items = $derived.by(() => {
    const all = [
      ...pages.map(([label, to]) => ({ label, hint: tr('Halaman'), run: () => go(to) })),
      ...spaces(null).filter((s) => s.href).map((s) => ({ label: s.label, hint: tr('Halaman publik'), run: () => (location.href = s.href) })),
      { label: tr('Tambah host'), hint: tr('Tindakan'), run: () => go('/hosts', { add: 1 }) },
      { label: isDark() ? tr('Pakai tema siang') : tr('Pakai tema malam'), hint: tr('Tindakan'), run: toggleTheme },
      { label: tr('Keluar'), hint: tr('Tindakan'), run: onlogout },
    ]
    const n = q.trim().toLowerCase()
    const has = (i) => i.label.toLowerCase().includes(n)
    return (n ? [...all.filter(has), ...(busy ? found.filter(has) : found)] : all).slice(0, 9)
  })
  $effect(() => { items; sel = 0 })

  function pick(i) {
    if (!i) return
    open = false
    i.run()
  }
  function hotkey(e) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      open = !open
    }
  }
  function key(e) {
    if (e.key === 'ArrowDown') (e.preventDefault(), (sel = Math.min(sel + 1, items.length - 1)))
    else if (e.key === 'ArrowUp') (e.preventDefault(), (sel = Math.max(sel - 1, 0)))
    else if (e.key === 'Enter') (e.preventDefault(), pick(items[sel]))
  }
</script>

<svelte:window onkeydown={hotkey} />
{#if open}
  <dialog use:show aria-label={tr('Cari')} oncancel={(e) => (e.preventDefault(), (open = false))} onmousedown={(e) => e.target === e.currentTarget && (open = false)}>
    <div class="in">
      <label><Icon name="search" size={24} /><input type="text" bind:value={q} onkeydown={key} placeholder={tr('Cari host, job, tenant, atau halaman')} role="combobox" aria-expanded="true" aria-controls="pal" aria-activedescendant="pal-{sel}" aria-label={tr('Cari host, job, tenant, atau halaman')} autocomplete="off" /></label>
      <ul id="pal" role="listbox" aria-label={tr('Hasil')}>
        {#each items as it, i}
          <li id="pal-{i}" role="option" aria-selected={i === sel} onmouseenter={() => (sel = i)} onclick={() => pick(it)} onkeydown={null}><b>{it.label}</b><span class="soft">{it.hint}</span></li>
        {:else}
          <li class="none">{busy ? tr('Mencari…') : tr('Tidak ada yang cocok dengan “{q}”.', { q })}</li>
        {/each}
      </ul>
    </div>
  </dialog>
{/if}

<script module>
  import { animate } from 'motion'
  import { spring } from './motion.js'
  import { tr } from './i18n.js'
  const show = (el) => (el.showModal(), el.querySelector('input').focus(), void animate(el, { opacity: [0, 1], y: [-20, 0] }, spring))
</script>

<style>
  dialog { width: calc(100% - 32px); max-width: 640px; margin: clamp(16px, 9vh, 80px) auto auto; padding: 0; border: 0; background: var(--bg); color: var(--ink); }
  dialog::backdrop { background: rgb(23 21 15 / 0.6); }
  .in { padding: 14px; }
  label { display: flex; align-items: center; gap: 12px; padding: 0 14px; }
  input { flex: 1; min-width: 0; min-height: 56px; border: 0; outline: none; background: none; color: inherit; font: inherit; font-size: 21px; font-weight: 500; }
  ul { margin-top: 8px; max-height: 60vh; overflow-y: auto; }
  li { display: flex; align-items: center; justify-content: space-between; gap: 16px; min-height: 52px; padding: 0 16px; cursor: pointer; }
  li[aria-selected='true'] { background: var(--fill); }
  li[aria-selected='true'] .soft { color: inherit; }
  b { overflow-wrap: anywhere; }
  .none { cursor: default; }
</style>
