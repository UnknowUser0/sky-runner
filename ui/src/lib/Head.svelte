<script>
  // Kepala halaman dashboard: judul, keterangan, tombol di kanan. back = [href, teks].
  import Icon from './Icon.svelte'
  let { title, sub = '', back = null, children = undefined } = $props()
</script>

<header>
  {#if back}<a class="back" href={back[0]}><Icon name="back" />{back[1]}</a>{/if}
  <div class="line">
    <div class="t"><h1>{title}</h1>{#if sub}<p class="soft">{sub}</p>{/if}</div>
    {#if children}<div class="acts">{@render children()}</div>{/if}
  </div>
</header>

<style>
  .back { display: inline-flex; align-items: center; gap: 8px; min-height: 44px; margin-top: -14px; font-weight: 700; text-decoration: none; }
  .back:hover { text-decoration: underline; }
  .line { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 16px 20px; }
  .t { flex: 1 1 300px; }
  h1 { font-size: 36px; line-height: 1.05; letter-spacing: -0.035em; }
  p { margin-top: 6px; max-width: 760px; text-wrap: pretty; }
  @container main (max-width: 760px) { h1 { font-size: 31px; } }
</style>
