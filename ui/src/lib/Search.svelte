<script>
  import Icon from './Icon.svelte'
  let { value = $bindable(''), placeholder = 'Cari…' } = $props()
  let el
  function key(e) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      el?.focus()
    }
  }
</script>

<svelte:window onkeydown={key} />
<label class="search">
  <Icon name="search" size={14} />
  <input bind:this={el} bind:value {placeholder} aria-label={placeholder} />
  <span class="kbd" aria-hidden="true"><kbd>Ctrl</kbd><kbd>K</kbd></span>
</label>

<style>
  .search { display: flex; align-items: center; gap: 8px; width: 210px; height: 34px; padding: 0 8px 0 10px; border: 1px solid var(--border); border-radius: 6px; color: var(--muted); }
  .search:focus-within { outline: 2px solid var(--primary); outline-offset: 2px; }
  input { flex: 1; min-width: 0; background: transparent; border: 0; outline: 0; color: var(--text); font: inherit; font-size: 14px; }
  input::placeholder { color: var(--muted); }
  .kbd { display: inline-flex; gap: 2px; }
  kbd { font: inherit; font-size: 10px; border: 1px solid var(--border); border-radius: 3px; padding: 0 4px; }
  @media (max-width: 767px) { .search { width: 100%; } .kbd { display: none; } }
</style>
