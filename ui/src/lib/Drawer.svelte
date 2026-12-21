<script>
  // Panel kanan untuk detail. Daftar di belakangnya tetap ada; Esc atau klik di luar menutup.
  let { title, sub = '', onclose, children } = $props()
  let el = $state()
  $effect(() => {
    const prev = document.activeElement
    el?.focus()
    return () => prev?.focus?.()
  })
  function key(e) {
    if (e.key === 'Escape') onclose()
  }
</script>

<svelte:window onkeydown={key} />
<div class="scrim" role="presentation" onclick={onclose}></div>
<aside bind:this={el} tabindex="-1" role="dialog" aria-modal="true" aria-label={title}>
  <header>
    <div>
      <h2>{title}</h2>
      {#if sub}<p class="soft">{sub}</p>{/if}
    </div>
    <button class="btn quiet" onclick={onclose} aria-label="Tutup panel">Tutup</button>
  </header>
  <div class="body">{@render children()}</div>
</aside>

<style>
  .scrim { position: fixed; inset: 0; background: color-mix(in srgb, var(--ink) 35%, transparent); z-index: 40; }
  aside {
    position: fixed; top: 0; right: 0; bottom: 0; width: min(520px, 100%); z-index: 41; background: var(--sheet);
    border-left: 1px solid var(--ink); box-shadow: var(--shadow); display: flex; flex-direction: column; outline: none;
    animation: in 180ms ease-out;
  }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; padding: 20px 24px 16px; border-bottom: 1px solid var(--rule); }
  h2 { font-size: 20px; font-stretch: 108%; }
  .body { padding: 20px 24px 40px; overflow-y: auto; display: grid; gap: 28px; align-content: start; }
  @keyframes in { from { transform: translateX(24px); opacity: 0; } }
</style>
