<script>
  // Pencarian cepat (Ctrl+K): loncat ke halaman, host, job, atau tenant, dan jalankan aksi umum.
  import { get } from './api.js'
  import { jobState } from './format.js'
  import { go } from './router.svelte.js'
  import { isDark, setTheme } from './theme.svelte.js'
  import Icon from './Icon.svelte'

  let { open = $bindable(false), onlogout } = $props()
  let q = $state('')
  let sel = $state(0)
  let data = $state({ hosts: [], jobs: [], tenants: [] })

  const pages = [
    ['Ringkasan', '/'], ['Host', '/hosts'], ['Job', '/jobs'], ['Tenant', '/tenants'], ['Limit', '/limits'], ['Label', '/labels'], ['Pengguna', '/users'],
    ['Notifikasi', '/notifications'], ['Pengaturan GitHub App', '/settings/github'], ['Pembaruan', '/settings/updates'], ['Akun', '/settings/account'],
  ]
  $effect(() => {
    if (!open) return
    q = ''
    Promise.allSettled([get('/hosts'), get('/jobs'), get('/tenants')]).then(([h, j, t]) => {
      data = { hosts: h.value ?? [], jobs: j.value ?? [], tenants: t.value ?? [] }
    })
  })

  const items = $derived.by(() => {
    const all = [
      ...pages.map(([label, to]) => ({ label, hint: 'Halaman', run: () => go(to) })),
      { label: 'Tambah host', hint: 'Tindakan', run: () => go('/hosts', { add: 1 }) },
      { label: isDark() ? 'Pakai tema siang' : 'Pakai tema malam', hint: 'Tindakan', run: () => setTheme(isDark() ? 'light' : 'dark') },
      { label: 'Keluar', hint: 'Tindakan', run: onlogout },
      ...data.hosts.map((h) => ({ label: h.name, hint: 'Host', run: () => go('/hosts/' + h.id) })),
      ...data.tenants.map((t) => ({ label: t.login, hint: 'Tenant', run: () => go('/tenants/' + t.installation_id) })),
      ...data.jobs.map((j) => ({ label: `${j.repo} #${j.id}`, hint: 'Job ' + jobState(j)[1].toLowerCase(), run: () => go('/jobs/' + j.id) })),
    ]
    const n = q.trim().toLowerCase()
    return (n ? all.filter((i) => i.label.toLowerCase().includes(n)) : all).slice(0, 9)
  })
  $effect(() => { items; sel = 0 })

  function pick(i) {
    open = false
    i?.run?.()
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
  <dialog use:show aria-label="Cari" oncancel={(e) => (e.preventDefault(), (open = false))} onmousedown={(e) => e.target === e.currentTarget && (open = false)}>
    <div class="in">
      <label><Icon name="search" size={24} /><input type="text" bind:value={q} onkeydown={key} placeholder="Cari host, job, tenant, atau halaman" role="combobox" aria-expanded="true" aria-controls="pal" aria-activedescendant="pal-{sel}" aria-label="Cari host, job, tenant, atau halaman" autocomplete="off" /></label>
      <ul id="pal" role="listbox" aria-label="Hasil">
        {#each items as it, i}
          <li id="pal-{i}" role="option" aria-selected={i === sel} onmouseenter={() => (sel = i)} onclick={() => pick(it)} onkeydown={null}><b>{it.label}</b><span class="soft">{it.hint}</span></li>
        {:else}
          <li class="none">Tidak ada yang cocok dengan “{q}”.</li>
        {/each}
      </ul>
    </div>
  </dialog>
{/if}

<script module>
  import { animate } from 'motion'
  import { spring } from './motion.js'
  const show = (el) => (el.showModal(), el.querySelector('input').focus(), void animate(el, { opacity: [0, 1], y: [-20, 0] }, spring))
</script>

<style>
  dialog { width: calc(100% - 32px); max-width: 640px; margin: clamp(16px, 9vh, 80px) auto auto; padding: 0; border: 0; border-radius: 28px; background: var(--bg); color: var(--ink); }
  dialog::backdrop { background: rgb(16 48 79 / 0.5); }
  .in { padding: 14px; }
  label { display: flex; align-items: center; gap: 12px; padding: 0 14px; }
  input { flex: 1; min-width: 0; min-height: 56px; border: 0; outline: none; background: none; color: inherit; font: inherit; font-size: 21px; font-weight: 500; }
  ul { margin-top: 8px; max-height: 60vh; overflow-y: auto; }
  li { display: flex; align-items: center; justify-content: space-between; gap: 16px; min-height: 52px; padding: 0 16px; border-radius: 16px; cursor: pointer; }
  li[aria-selected='true'] { background: var(--sky); }
  li[aria-selected='true'] .soft { color: inherit; }
  b { overflow-wrap: anywhere; }
  .none { cursor: default; }
</style>
