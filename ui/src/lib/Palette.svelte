<script>
  // Pencarian cepat (Ctrl+K): loncat ke halaman, host, job, atau tenant, dan jalankan aksi umum.
  import { get, post } from './api.js'
  import { go } from './router.svelte.js'
  import { theme, setTheme } from './theme.svelte.js'
  import Icon from './Icon.svelte'

  let { open = $bindable(false), onlogout } = $props()
  let q = $state('')
  let sel = $state(0)
  let data = $state({ hosts: [], jobs: [], tenants: [] })
  let input = $state()

  const pages = [
    ['Ringkasan', '/'], ['Host', '/hosts'], ['Job', '/jobs'], ['Tenant', '/tenants'],
    ['Pengaturan GitHub App', '/settings/github'], ['Label runs-on', '/labels'], ['Pembaruan', '/settings/updates'], ['Akun', '/settings/account'],
  ]
  $effect(() => {
    if (!open) return
    q = ''
    sel = 0
    input?.focus()
    Promise.allSettled([get('/hosts'), get('/jobs'), get('/tenants')]).then(([h, j, t]) => {
      data = { hosts: h.value ?? [], jobs: j.value ?? [], tenants: t.value ?? [] }
    })
  })

  const items = $derived.by(() => {
    const all = [
      { label: 'Tambah host', hint: 'aksi', run: () => go('/hosts', { add: 1 }) },
      { label: theme.mode === 'dark' ? 'Pakai tema terang' : 'Pakai tema gelap', hint: 'aksi', run: () => setTheme(theme.mode === 'dark' ? 'light' : 'dark') },
      { label: 'Keluar', hint: 'aksi', run: onlogout },
      ...pages.map(([label, to]) => ({ label, hint: 'halaman', run: () => go(to) })),
      ...data.hosts.map((h) => ({ label: h.name, hint: 'host', run: () => go('/hosts/' + h.id) })),
      ...data.tenants.map((t) => ({ label: t.login, hint: 'tenant', run: () => go('/tenants/' + t.installation_id) })),
      ...data.jobs.map((j) => ({ label: `#${j.id} ${j.repo}`, hint: 'job', run: () => go('/jobs/' + j.id) })),
    ]
    const n = q.trim().toLowerCase()
    return (n ? all.filter((i) => i.label.toLowerCase().includes(n)) : all.slice(0, 10)).slice(0, 12)
  })
  $effect(() => { items; sel = 0 })

  function pick(i) {
    open = false
    i?.run?.()
  }
  function key(e) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      open = !open
    } else if (open && e.key === 'Escape') open = false
    else if (open && e.key === 'ArrowDown') { e.preventDefault(); sel = Math.min(sel + 1, items.length - 1) }
    else if (open && e.key === 'ArrowUp') { e.preventDefault(); sel = Math.max(sel - 1, 0) }
    else if (open && e.key === 'Enter') { e.preventDefault(); pick(items[sel]) }
  }
</script>

<svelte:window onkeydown={key} />
{#if open}
  <div class="scrim" role="presentation" onclick={() => (open = false)}>
    <div class="box" role="dialog" aria-modal="true" aria-label="Cari" onclick={(e) => e.stopPropagation()}>
      <div class="in"><Icon name="search" size={16} /><input bind:this={input} bind:value={q} placeholder="Cari host, job, tenant, atau halaman" aria-label="Cari" /></div>
      <ul role="listbox">
        {#each items as it, i}
          <li role="option" aria-selected={i === sel}>
            <button class:on={i === sel} onmouseenter={() => (sel = i)} onclick={() => pick(it)}><span>{it.label}</span><small>{it.hint}</small></button>
          </li>
        {:else}
          <li class="none">Tidak ada yang cocok dengan “{q}”.</li>
        {/each}
      </ul>
    </div>
  </div>
{/if}

<style>
  .scrim { position: fixed; inset: 0; z-index: 70; background: color-mix(in srgb, var(--ink) 40%, transparent); display: flex; justify-content: center; align-items: flex-start; padding: 12vh 16px 0; }
  .box { width: min(560px, 100%); background: var(--sheet); border: 1px solid var(--ink); box-shadow: var(--shadow); }
  .in { display: flex; gap: 10px; align-items: center; padding: 0 14px; border-bottom: 1px solid var(--rule); }
  input { flex: 1; border: 0; background: transparent; color: inherit; font: inherit; font-size: 16px; padding: 14px 0; outline: none; }
  ul { list-style: none; margin: 0; padding: 6px; max-height: 50vh; overflow-y: auto; }
  button { width: 100%; display: flex; justify-content: space-between; gap: 12px; padding: 9px 10px; background: none; border: 0; border-radius: 4px; cursor: pointer; text-align: left; }
  button.on { background: var(--ink); color: var(--paper); }
  small { opacity: 0.7; }
  .none { padding: 14px 10px; color: var(--soft); }
</style>
