<script>
  // Menu dropdown. items: [{ label, icon?, sub?, href? | run?, on? (pilihan aktif) }] atau { head } untuk judul kelompok.
  // Tanpa items, children menjadi isi panel bebas (mis. notifikasi). Papan ketik: panah, Home/End, Esc.
  import { animate, stagger } from 'motion'
  import { tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { spring } from './motion.js'
  let { label, items = null, side = 'right', width = 260, cls = '', title = undefined, onopen = undefined, trigger, children = undefined } = $props()
  let open = $state(false)
  let root, btn, panel = $state()
  const id = $props.id()

  function show() {
    open = true
    onopen?.()
    tick().then(() => {
      if (!panel) return
      animate(panel, { opacity: [0, 1], y: [-10, 0], scale: [0.96, 1] }, spring)
      const rows = [...panel.querySelectorAll('a, button')]
      if (rows.length) animate(rows, { opacity: [0, 1], x: [-8, 0] }, { duration: 0.2, delay: stagger(0.025) })
      if (items) rows[0]?.focus()
    })
  }
  function close(focus = false) {
    open = false
    if (focus) btn?.focus()
  }
  function key(e) {
    if (!open) return
    if (e.key === 'Escape') return e.preventDefault(), e.stopPropagation(), close(true)
    const rows = [...panel.querySelectorAll('a, button')]
    const at = rows.indexOf(document.activeElement)
    const to = { ArrowDown: (at + 1) % rows.length, ArrowUp: (at <= 0 ? rows.length : at) - 1, Home: 0, End: rows.length - 1 }[e.key]
    if (to !== undefined && rows.length) (e.preventDefault(), rows[to].focus())
  }
  function pick(it) {
    close(!it.href)
    it.run?.()
  }
</script>

{#snippet row(it)}
  {#if it.icon}<Icon name={it.icon} size={21} />{/if}<span class="t">{it.label}{#if it.sub}<small class="soft">{it.sub}</small>{/if}</span>{#if it.on}<Icon name="check" size={19} />{/if}
{/snippet}

<svelte:window onclick={(e) => open && !root?.contains(e.target) && close()} onhashchange={() => close()} />
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="menu" bind:this={root} onkeydown={key} onfocusout={(e) => e.relatedTarget && !root.contains(e.relatedTarget) && close()}>
  <button bind:this={btn} type="button" class={cls} {title} aria-label={label} aria-haspopup={items ? 'menu' : 'true'} aria-expanded={open} aria-controls={open ? id : undefined} onclick={() => (open ? close() : show())}>{@render trigger(open)}</button>
  {#if open}
    <div {id} bind:this={panel} class="panel {side}" style:width="{width}px" role={items ? 'menu' : 'group'} aria-label={label}>
      {#if items}
        {#each items as it}
          {#if it.head}<p class="head">{it.head}</p>
          {:else if it.href}<a role="menuitem" href={it.href} onclick={() => pick(it)}>{@render row(it)}</a>
          {:else}<button type="button" role={it.on === undefined ? 'menuitem' : 'menuitemradio'} aria-checked={it.on} onclick={() => pick(it)}>{@render row(it)}</button>{/if}
        {/each}
      {:else}{@render children?.(() => close())}{/if}
    </div>
  {/if}
</div>

<style>
  .menu { position: relative; min-width: 0; }
  .panel {
    position: absolute; z-index: 30; top: calc(100% + 6px); max-width: calc(100vw - 24px); max-height: min(70vh, 560px); overflow-y: auto; padding: 6px;
    background: light-dark(#ffffff, #2a2619); color: light-dark(#17150f, #f6efdc); border: 2px solid light-dark(#17150f, #8f8872); transform-origin: top;
    --ink: light-dark(#17150f, #f6efdc); --soft: light-dark(#5c5646, #bdb49b); --fill: light-dark(#fff4cf, #3d3828); --line: light-dark(#e3dfd2, #3d3828);
  }
  .left { left: 0; }
  .right { right: 0; }
  .panel > a, .panel > button { width: 100%; display: flex; align-items: center; gap: 12px; min-height: 46px; padding: 6px 12px; border: 0; background: none; color: inherit; font-size: 16px; font-weight: 600; text-align: left; text-decoration: none; }
  .panel > a:hover, .panel > button:hover, .panel > :focus-visible { background: var(--fill); }
  .panel > :focus-visible { outline-offset: -3px; }
  .t { flex: 1; min-width: 0; overflow-wrap: anywhere; line-height: 1.25; }
  .t small { font-size: 15px; font-weight: 400; }
  .head { margin: 6px 0 2px; padding: 10px 12px 2px; border-top: 1px solid var(--line); color: var(--soft); font-size: 15px; }
  .head:first-child { margin-top: 0; padding-top: 4px; border-top: 0; }
</style>
