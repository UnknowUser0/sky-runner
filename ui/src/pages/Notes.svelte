<script>
  import { ago } from '../lib/format.js'
  import { notes, loadNotes, markRead } from '../lib/notes.svelte.js'
  import { ws, setWs } from '../lib/workspace.svelte.js'
  import Empty from '../lib/Empty.svelte'
  import Head from '../lib/Head.svelte'
  import Weather from '../lib/Weather.svelte'
  // admin: notifikasinya milik admin, jadi tautannya menuju workspace admin.
  let { admin = false } = $props()
  let count = $state(0)
  loadNotes().then(() => ((count = notes.unread), markRead()))
  function open(e, n) {
    if (admin && ws.mode !== 'admin') (e.preventDefault(), setWs('admin', n.link))
  }
</script>

<div class="body">
  <Head title="Notifikasi" sub={count ? `${count} belum dibaca.` : ''} />
  {#if notes.err}<p class="error" role="alert">{notes.err}</p>{/if}
  {#if notes.items?.length}
    <section>
      {#each notes.items as n (n.id)}
        <a class:new={n.unread} href={n.link || '#/'} onclick={(e) => open(e, n)}>
          <Weather kind={{ error: 'storm', warn: 'cloudy' }[n.severity] ?? 'sunny'} width={56} />
          <span><b>{n.title}</b><span>{n.body}</span><span class="hint">{ago(n.created_at)}{n.unread ? ', belum dibaca' : ''}</span></span>
        </a>
      {/each}
    </section>
  {:else if notes.items}<Empty kind="sunny" title="Belum ada notifikasi" text="Kabar tentang job yang gagal, kuota, dan runner muncul di sini." />
  {:else if !notes.err}<p class="soft">Memuat…</p>{/if}
</div>

<style>
  section { max-width: 760px; display: grid; gap: 10px; }
  a { display: flex; gap: 20px; padding: 18px 20px; border-radius: 22px; text-decoration: none; }
  a:hover { box-shadow: inset 0 0 0 2px var(--edge); }
  .new { background: var(--fill); }
  a > span { display: grid; min-width: 0; overflow-wrap: anywhere; }
  b { font-size: 19px; }
</style>
