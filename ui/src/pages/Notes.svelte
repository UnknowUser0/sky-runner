<script>
  import { ago } from '../lib/format.js'
  import { local, markRead, notes } from '../lib/notes.svelte.js'
  import { pageNo, paged, qs } from '../lib/paged.svelte.js'
  import { href } from '../lib/router.svelte.js'
  import { ws, setWs } from '../lib/workspace.svelte.js'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Pager from '../lib/Pager.svelte'
  import Icon from '../lib/Icon.svelte'
  import { tr } from '../lib/i18n.js'
  // admin: notifikasinya milik admin, jadi tautannya menuju workspace admin.
  let { admin = false } = $props()
  let count = $state(0)
  let seen = $state(null) // batas baca saat halaman dibuka: penanda baris bertahan setelah semuanya ditandai dibaca
  const list = paged(() => '/notifications' + qs({ page: pageNo() }), ['notifications'], 60000)
  $effect(() => {
    if (!list.d || seen) return
    seen = new Date(list.d.seen_at)
    count = notes.unread = list.d.unread
    markRead()
  })
  const items = $derived(list.d && local(list.d.items).map((n) => ({ ...n, unread: new Date(n.created_at) > seen })))
  function open(e, n) {
    if (admin && ws.mode !== 'admin' && !n.kind.startsWith('sandbox_')) (e.preventDefault(), setWs('admin', n.link))
  }
</script>

<div class="body">
  <Head title={tr('Notifikasi')} sub={count ? tr('{count} belum dibaca.', { count }) : ''} />
  {#if list.err}<p class="error" role="alert">{list.err}</p>{/if}
  {#if items?.length}
    <section>
      {#each items as n (n.id)}
        <a class:new={n.unread} href={n.link || '#/'} onclick={(e) => open(e, n)}>
          <span class="ic {n.severity}"><Icon name={{ error: 'x', warn: 'limit' }[n.severity] ?? 'bell'} size={22} /></span>
          <span><b>{n.title}</b><span>{n.body}</span><span class="hint">{ago(n.created_at)}{#if n.unread}, {tr('belum dibaca')}{/if}</span></span>
        </a>
      {/each}
      <Pager d={list.d} label={tr('Halaman notifikasi')} link={(page) => href('/notifications', { page })} />
    </section>
  {:else if items}<Empty title={tr('Belum ada notifikasi')} text={tr('Kabar tentang job yang gagal, kuota, dan runner muncul di sini.')} />
  {:else if !list.err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>

<style>
  section { max-width: 760px; display: grid; }
  .ic { width: 44px; height: 44px; flex: none; display: grid; place-items: center; border-radius: 50%; background: var(--btn); color: var(--btn-t); }
  .ic.error { background: var(--bad); color: var(--bg); }
  .ic.warn { background: var(--sun); color: #17150f; }
  section > a { display: flex; gap: 18px; padding: 18px 16px; border-bottom: 1px solid var(--line); text-decoration: none; }
  section > a:hover b { text-decoration: underline; }
  .new { background: var(--fill); }
  section > a > span:last-child { display: grid; min-width: 0; overflow-wrap: anywhere; }
  b { font-size: 19px; }
</style>
