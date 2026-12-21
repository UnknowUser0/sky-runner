<script>
  import { live } from './live.js'
  // Lonceng notifikasi. links=false untuk workspace pengguna (tidak punya router).
  import { get, post } from './api.js'
  import { ago } from './format.js'
  import Icon from './Icon.svelte'
  let { links = true } = $props()
  let items = $state([])
  let unread = $state(0)
  let open = $state(false)
  let err = $state('')

  async function load() {
    try {
      const r = await get('/notifications')
      items = r.items
      unread = r.unread
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
    return live(['notifications'], load, 60000)
  })
  async function toggle() {
    open = !open
    if (!open) return
    await load()
    if (unread) {
      await post('/notifications/read').catch(() => {})
      unread = 0 // item tetap bertanda sampai daftar ditutup
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (open = false)} onclick={(e) => !e.target.closest?.('.bell') && (open = false)} />
<div class="bell">
  <button class="btn quiet" onclick={toggle} aria-haspopup="true" aria-expanded={open} aria-label={unread ? `Notifikasi, ${unread} belum dibaca` : 'Notifikasi'}>
    <Icon name="bell" size={17} />{#if unread}<span class="badge">{unread > 9 ? '9+' : unread}</span>{/if}
  </button>
  {#if open}
    <div class="panel" role="region" aria-label="Notifikasi">
      <header>Notifikasi</header>
      {#if err}<p class="error" style="padding:12px 14px">{err}</p>{/if}
      {#each items as n (n.id)}
        {@const tag = links && n.link ? 'a' : 'div'}
        <svelte:element this={tag} class="item" class:unread={n.unread} href={tag === 'a' ? n.link : undefined} onclick={() => (open = false)}>
          <i class="dot {n.severity}" aria-hidden="true"></i>
          <span><b>{n.title}</b>{#if n.body}<small>{n.body}</small>{/if}<small class="when">{ago(n.created_at)}</small></span>
        </svelte:element>
      {:else}
        {#if !err}<p class="soft empty">Belum ada notifikasi.</p>{/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .bell { position: relative; }
  .btn { position: relative; }
  .badge { position: absolute; top: 1px; right: 0; min-width: 16px; height: 16px; padding: 0 4px; border-radius: 8px; background: var(--red); color: #fff; font: 600 11px/16px inherit; text-align: center; }
  .panel { position: absolute; right: 0; top: 42px; z-index: 40; width: min(380px, calc(100vw - 24px)); max-height: 70vh; overflow-y: auto; background: var(--sheet); border: 1px solid var(--ink); box-shadow: var(--shadow); animation: pop 140ms ease-out; }
  header { padding: 11px 14px; font-weight: 600; border-bottom: 1px solid var(--rule); position: sticky; top: 0; background: var(--sheet); }
  .item { display: flex; gap: 10px; padding: 11px 14px; border-bottom: 1px solid var(--rule); color: var(--ink); text-decoration: none; }
  a.item:hover { background: color-mix(in srgb, var(--ink) 6%, transparent); }
  .item.unread { background: color-mix(in srgb, var(--cobalt) 9%, transparent); }
  .item small { display: block; font-size: 13px; color: var(--soft); overflow-wrap: anywhere; }
  .item .when { font-size: 12px; }
  .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; margin-top: 6px; background: var(--cobalt); }
  .dot.warn { background: var(--amber); }
  .dot.error { background: var(--red); }
  .empty { padding: 18px 14px; }
  @keyframes pop { from { opacity: 0; transform: translateY(-4px); } }
  @media (prefers-reduced-motion: reduce) { .panel { animation: none; } }
</style>
