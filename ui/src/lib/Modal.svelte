<script>
  let { title, onclose, children } = $props()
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
<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div bind:this={el} tabindex="-1" class="modal" role="dialog" aria-modal="true" aria-label={title}>
    <header>
      <h2>{title}</h2>
      <button class="btn quiet" onclick={onclose} aria-label="Tutup">Tutup</button>
    </header>
    {@render children()}
  </div>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: color-mix(in srgb, var(--ink) 40%, transparent); display: grid; place-items: center; padding: 16px; z-index: 60; }
  .modal { width: min(560px, 100%); padding: 22px 24px; background: var(--sheet); border: 1px solid var(--ink); box-shadow: var(--shadow); display: grid; gap: 16px; max-height: 90vh; overflow: auto; outline: none; }
  header { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
  h2 { font-size: 20px; font-stretch: 108%; }
</style>
