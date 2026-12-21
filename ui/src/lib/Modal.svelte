<script>
  let { title, onclose, children } = $props()
  function key(e) {
    if (e.key === 'Escape') onclose()
  }
</script>

<svelte:window onkeydown={key} />
<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="modal card" role="dialog" aria-modal="true" aria-label={title}>
    <header>
      <h2>{title}</h2>
      <button class="btn small" onclick={onclose} aria-label="Tutup">✕</button>
    </header>
    {@render children()}
  </div>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.6); display: grid; place-items: center; padding: 16px; z-index: 50; }
  .modal { width: min(560px, 100%); padding: 20px; background: var(--surface); display: grid; gap: 14px; max-height: 90vh; overflow: auto; }
  header { display: flex; justify-content: space-between; align-items: center; }
  h2 { font-size: 18px; font-weight: 600; }
</style>
