<script>
  // Pengganti <select> bawaan browser: daftar pilihan mengikuti tema. Keyboard: panah, Home/End, Enter, Esc.
  import Icon from './Icon.svelte'
  let { value = $bindable(''), options, label = '', onchange = undefined } = $props()
  let open = $state(false)
  let hi = $state(0)
  let btn = $state()
  const id = $props.id()
  const cur = $derived(options.find((o) => o.value === value))

  function show() {
    hi = Math.max(0, options.findIndex((o) => o.value === value))
    open = true
  }
  function pick(o) {
    value = o.value
    open = false
    btn?.focus()
    onchange?.(o.value)
  }
  function key(e) {
    if (!open) {
      if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) (e.preventDefault(), show())
      return
    }
    if (e.key === 'Escape') (e.stopPropagation(), e.preventDefault(), (open = false))
    else if (e.key === 'ArrowDown') (e.preventDefault(), (hi = (hi + 1) % options.length))
    else if (e.key === 'ArrowUp') (e.preventDefault(), (hi = (hi - 1 + options.length) % options.length))
    else if (e.key === 'Home') (e.preventDefault(), (hi = 0))
    else if (e.key === 'End') (e.preventDefault(), (hi = options.length - 1))
    else if (e.key === 'Enter' || e.key === ' ') (e.preventDefault(), pick(options[hi]))
    else if (e.key === 'Tab') open = false
  }
</script>

<svelte:window onclick={(e) => open && !btn?.parentElement.contains(e.target) && (open = false)} />
<div class="sel">
  <button type="button" bind:this={btn} class="input" role="combobox" aria-haspopup="listbox" aria-expanded={open} aria-controls="{id}-l" aria-activedescendant={open ? `${id}-${hi}` : undefined} aria-label="{label}: {cur?.label ?? ''}" onclick={() => (open ? (open = false) : show())} onkeydown={key}>
    <span>{cur?.label ?? ''}</span><Icon name="chevron" />
  </button>
  {#if open}
    <ul id="{id}-l" role="listbox" aria-label={label}>
      {#each options as o, i (o.value)}
        <li id="{id}-{i}" role="option" aria-selected={o.value === value} class:hi={i === hi} onmouseenter={() => (hi = i)} onclick={() => pick(o)} onkeydown={null}>
          <span>{o.label}</span>{#if o.value === value}<Icon name="check" size={18} />{/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .sel { position: relative; }
  button { display: flex; align-items: center; justify-content: space-between; gap: 10px; text-align: left; }
  button span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  ul { position: absolute; z-index: 20; top: calc(100% + 6px); right: 0; min-width: 100%; max-height: 300px; overflow-y: auto; padding: 6px; background: var(--bg); border: 2px solid var(--edge); border-radius: 18px; }
  li { display: flex; align-items: center; justify-content: space-between; gap: 14px; min-height: 44px; padding: 0 12px; border-radius: 12px; cursor: pointer; white-space: nowrap; }
  .hi { background: var(--sky); }
  li[aria-selected='true'] { font-weight: 600; }
</style>
