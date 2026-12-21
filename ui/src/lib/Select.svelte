<script>
  // Pengganti <select> bawaan browser: daftar pilihan mengikuti tema. Keyboard: panah, Home/End, Enter, Esc.
  import Icon from './Icon.svelte'
  let { value = $bindable(''), options, label = '', auto = false } = $props() // auto: lebar mengikuti isi
  let open = $state(false)
  let hi = $state(0)
  let btn = $state()
  let pos = $state({ left: 0, top: 0, width: 0 })
  const cur = $derived(options.find((o) => o.value === value))

  function show() {
    const r = btn.getBoundingClientRect()
    pos = { left: r.left, top: r.bottom + 4, width: r.width }
    hi = Math.max(0, options.findIndex((o) => o.value === value))
    open = true
  }
  function pick(o) {
    value = o.value
    open = false
    btn?.focus()
  }
  function key(e) {
    if (!open) {
      if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) (e.preventDefault(), show())
      return
    }
    if (e.key === 'Escape') (e.stopPropagation(), (open = false))
    else if (e.key === 'ArrowDown') (e.preventDefault(), (hi = (hi + 1) % options.length))
    else if (e.key === 'ArrowUp') (e.preventDefault(), (hi = (hi - 1 + options.length) % options.length))
    else if (e.key === 'Home') (e.preventDefault(), (hi = 0))
    else if (e.key === 'End') (e.preventDefault(), (hi = options.length - 1))
    else if (e.key === 'Enter' || e.key === ' ') (e.preventDefault(), pick(options[hi]))
    else if (e.key === 'Tab') open = false
  }
</script>

<svelte:window onclick={(e) => open && !e.target.closest?.('.sel') && (open = false)} onresize={() => (open = false)} onscrollcapture={() => (open = false)} />
<div class="sel" class:auto>
  <button type="button" bind:this={btn} class="select trigger" aria-haspopup="listbox" aria-expanded={open} aria-label={label} onclick={() => (open ? (open = false) : show())} onkeydown={key}>
    <span>{cur?.label ?? ''}</span><Icon name="chevron" size={15} />
  </button>
  {#if open}
    <ul class="list" role="listbox" aria-label={label} style:left={pos.left + 'px'} style:top={pos.top + 'px'} style:min-width={pos.width + 'px'}>
      {#each options as o, i (o.value)}
        <li role="option" aria-selected={o.value === value} class:hi={i === hi} onmouseenter={() => (hi = i)} onclick={() => pick(o)} onkeydown={null}>
          <span>{o.label}</span>{#if o.value === value}<Icon name="check" size={14} />{/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .sel { position: relative; display: block; }
  .sel.auto { display: inline-block; }
  .trigger { display: flex; align-items: center; justify-content: space-between; gap: 10px; width: 100%; text-align: left; cursor: pointer; }
  .trigger:hover, .trigger[aria-expanded='true'] { border-color: var(--ink); }
  .trigger :global(svg) { flex: none; color: var(--soft); transition: transform 150ms; }
  .trigger[aria-expanded='true'] :global(svg) { transform: rotate(180deg); }
  .list { position: fixed; z-index: 80; margin: 0; padding: 4px; list-style: none; max-height: 280px; overflow-y: auto; background: var(--sheet); border: 1px solid var(--ink); border-radius: 6px; box-shadow: var(--shadow); animation: pop 120ms ease-out; }
  li { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 8px 10px; border-radius: 4px; cursor: pointer; white-space: nowrap; }
  li.hi { background: color-mix(in srgb, var(--cobalt) 16%, transparent); }
  li[aria-selected='true'] { font-weight: 600; }
  @keyframes pop { from { opacity: 0; transform: translateY(-4px); } }
  @media (prefers-reduced-motion: reduce) { .list { animation: none; } }
</style>
