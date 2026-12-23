<script>
  // Navigasi halaman. d: jawaban server { page, per_page, total }; link(p): alamat halaman p, '' untuk yang pertama.
  import Icon from './Icon.svelte'
  import { num, tr } from './i18n.js'
  let { d, link: to, label } = $props()
  const page = $derived(d.page)
  const pages = $derived(Math.max(1, Math.ceil(d.total / d.per_page)))
  const link = (p) => to(p > 1 ? p : '')
  // Halaman yang ditampilkan: pertama, terakhir, dan tetangga halaman ini. 0 = celah.
  const nums = $derived.by(() => {
    const l = [...new Set([1, page - 1, page, page + 1, pages])].filter((n) => n >= 1 && n <= pages).sort((a, b) => a - b)
    return l.flatMap((n, i) => (i && n - l[i - 1] > 1 ? [0, n] : [n]))
  })
</script>

{#if pages > 1}
  <nav aria-label={label}>
    <span class="soft">{tr('{n} sampai {n2} dari {total}', { n: num((page - 1) * d.per_page + 1), n2: num(Math.min(page * d.per_page, d.total)), total: num(d.total) })}</span>
    <div>
      {#if page > 1}<a class="btn sm" href={link(page - 1)} aria-label={tr('Halaman sebelumnya')}><span class="flip"><Icon name="next" /></span><span class="w">{tr('Sebelumnya')}</span></a>{/if}
      <span class="nums">{#each nums as n}{#if n}<a class="num" href={link(n)} aria-label={tr('Halaman {n}', { n })} aria-current={n === page ? 'page' : undefined}>{n}</a>{:else}<span aria-hidden="true">…</span>{/if}{/each}</span>
      <span class="of">{tr('Halaman {page} dari {pages}', { page, pages })}</span>
      {#if page < pages}<a class="btn sm" href={link(page + 1)} aria-label={tr('Halaman berikutnya')}><span class="w">{tr('Berikutnya')}</span><Icon name="next" /></a>{/if}
    </div>
  </nav>
{/if}

<style>
  nav { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px; margin-top: 22px; }
  nav div, .nums { display: flex; align-items: center; gap: 6px; }
  .num { min-width: 44px; height: 44px; display: grid; place-items: center; border-radius: 50%; font-weight: 600; text-decoration: none; }
  .num:hover { background: var(--fill); }
  .num[aria-current] { background: var(--btn); color: var(--btn-t); }
  .flip { display: grid; transform: scaleX(-1); }
  .of { display: none; }
  @container main (max-width: 760px) { .nums, .w { display: none; } .of { display: inline; } nav > span { display: none; } nav div { width: 100%; justify-content: space-between; } }
</style>
