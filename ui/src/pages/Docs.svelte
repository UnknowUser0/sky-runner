<script>
  // Dokumentasi publik di /#/docs/<halaman>. Berkas: src/docs/<bahasa>/<urutan>-<halaman>.md, daftar halamannya mengikuti
  // folder id. Halaman yang belum diterjemahkan memakai Inggris, lalu bahasa sumber.
  import { route, go } from '../lib/router.svelte.js'
  import Icon from '../lib/Icon.svelte'
  import NotFound from '../lib/NotFound.svelte'
  import Pill from '../lib/Pill.svelte'
  import Select from '../lib/Select.svelte'
  import { lang, tr } from '../lib/i18n.js'
  const files = import.meta.glob('../docs/*/*.md', { import: 'default' })
  const names = Object.keys(files).filter((p) => p.startsWith('../docs/id/')).map((p) => p.split('/').at(-1)).sort()
  let pages = $state(null)
  let failed = $state(false)
  function load() {
    failed = false
    Promise.all(names.map(async (n) => {
      const l = [lang, 'en', 'id'].find((x) => files[`../docs/${x}/${n}`])
      return { slug: n.replace(/^\d+-|\.md$/g, ''), lang: l, ...(await files[`../docs/${l}/${n}`]()) }
    })).then((r) => (pages = r), () => (failed = true))
  }
  load()
  const at = $derived(pages ? (route.seg[1] ? pages.findIndex((p) => p.slug === route.seg[1]) : 0) : -1)
  const page = $derived(pages?.[at])
  const next = $derived(at < 0 ? null : pages[at + 1])
</script>

{#if failed}<div class="body"><p class="error" role="alert">{tr('Dokumentasi tidak bisa dimuat.')}</p><div class="acts"><button class="btn" onclick={load}>{tr('Coba lagi')}</button></div></div>
{:else if !pages}<div class="body soft wait">{tr('Memuat…')}</div>
{:else if !page}<NotFound back={['#/docs', tr('Ke awal dokumentasi')]} />
{:else}
  <div class="docs">
    <nav aria-label={tr('Dokumentasi')}>
      <Pill dep={at} />
      {#each pages as p, i (p.slug)}<a href={'#/docs/' + p.slug} aria-current={i === at ? 'page' : undefined}>{p.title}</a>{/each}
    </nav>
    <div class="pick"><Select value={page.slug} label={tr('Dokumentasi')} onchange={(v) => go('/docs/' + v)} options={pages.map((p) => ({ value: p.slug, label: p.title }))} /></div>
    <article lang={page.lang}>
      <h1>{page.title}</h1>
      {@html page.html}
      {#if next}<a class="btn next" href={'#/docs/' + next.slug}>{next.title}<Icon name="next" size={20} /></a>{/if}
    </article>
  </div>
{/if}

<style>
  .docs { display: grid; grid-template-columns: 250px minmax(0, 720px); gap: 32px 72px; align-items: start; padding: 48px var(--pad) 80px; }
  nav { --pill: var(--btn); position: sticky; top: 24px; isolation: isolate; display: grid; }
  nav a { display: flex; align-items: center; min-height: 46px; padding: 6px 14px; font-weight: 600; line-height: 1.25; text-decoration: none; }
  nav a:hover { text-decoration: underline; text-underline-offset: 5px; }
  nav a[aria-current] { color: var(--btn-t); font-weight: 700; text-decoration: none; }
  .pick { display: none; }
  .next { justify-self: start; margin-top: 28px; }
  article { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; font-size: 18px; line-height: 1.55; }
  h1 { margin-bottom: 8px; }
  article :global(:is(h2, table, ol, ul, pre, p) + h2) { margin-top: 26px; }
  article :global(h2) { font-size: 27px; }
  article :global(ul) { list-style: square; }
  article :global(ol) { list-style: decimal; }
  article :global(:is(ul, ol)) { padding-left: 24px; }
  article :global(li + li) { margin-top: 8px; }
  article :global(li::marker) { font-weight: 700; }
  article :global(:not(pre) > code) { padding: 2px 6px; background: var(--fill); overflow-wrap: anywhere; }
  article :global(pre) { margin: 0; padding: 18px 20px; overflow-x: auto; background: #17150f; color: #ffffff; font-size: 17px; line-height: 1.65; }
  article :global(table) { width: 100%; border-collapse: collapse; }
  article :global(th) { padding: 0 16px 8px 0; border-bottom: 3px solid var(--ink); color: var(--soft); font-size: 16px; font-weight: 400; text-align: left; }
  article :global(td) { padding: 12px 16px 12px 0; border-bottom: 1px solid var(--line); vertical-align: top; }
  @container main (max-width: 900px) {
    .docs { grid-template-columns: minmax(0, 1fr); gap: 24px; padding: 24px 20px 48px; }
    nav { display: none; }
    .pick { display: block; }
    article { font-size: 17px; }
    article :global(:is(th, td)) { padding-right: 10px; font-size: 16px; }
    article :global(td code) { white-space: nowrap; }
  }
</style>
