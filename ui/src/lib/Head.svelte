<script>
  // Kepala halaman. back = [href, teks] untuk halaman rincian; children = tombol di kanan.
  import Icon from './Icon.svelte'
  let { title, sub = '', back = null, children = undefined } = $props()
</script>

<header>
  {#if back}<a class="back" href={back[0]}><Icon name="back" />{back[1]}</a>{/if}
  <div class="line">
    <div class="t"><h1>{title}</h1>{#if sub}<p>{sub}</p>{/if}</div>
    {#if children}<div class="acts">{@render children()}</div>{/if}
  </div>
</header>

<style>
  .back { display: inline-flex; align-items: center; gap: 8px; min-height: 44px; margin: -10px 0 6px; font-weight: 600; text-decoration: none; }
  .back:hover { text-decoration: underline; }
  .line { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 20px; }
  .t { flex: 1 1 300px; }
  p { margin-top: 10px; color: var(--soft); font-size: 18px; max-width: 720px; text-wrap: pretty; }
</style>
