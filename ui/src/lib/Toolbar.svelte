<script>
  import Icon from './Icon.svelte'
  let { count, noun, sorts = [], sort = $bindable(), view = $bindable() } = $props()
</script>

<div class="bar">
  <span class="count"><Icon name="grid" size={14} />{count} {noun}</span>
  {#if sorts.length}
    <span class="sepv"></span>
    <label class="sort">Urut: <select class="select" bind:value={sort}>
      {#each sorts as [v, l]}<option value={v}>{l}</option>{/each}
    </select></label>
  {/if}
  <span class="grow"></span>
  {#if view !== undefined}
    <div class="toggle" role="group" aria-label="Tampilan">
      <button class={view === 'grid' ? 'on' : ''} onclick={() => (view = 'grid')} aria-label="Grid" aria-pressed={view === 'grid'}><Icon name="grid" size={14} /></button>
      <button class={view === 'list' ? 'on' : ''} onclick={() => (view = 'list')} aria-label="Daftar" aria-pressed={view === 'list'}><Icon name="list" size={14} /></button>
    </div>
  {/if}
</div>

<style>
  .bar { display: flex; align-items: center; gap: 12px; margin: 18px 0 14px; font-size: 14px; }
  .count { display: inline-flex; gap: 8px; align-items: center; color: var(--muted); }
  .sepv { width: 1px; height: 16px; background: var(--border); }
  .sort { display: inline-flex; align-items: center; gap: 8px; color: var(--muted); font-size: 13px; }
  .select { width: auto; height: 30px; padding: 2px 8px; }
  .grow { flex: 1; }
  .toggle { display: flex; border: 1px solid var(--border); border-radius: 6px; overflow: hidden; }
  .toggle button { background: transparent; color: var(--muted); border: 0; padding: 6px 9px; cursor: pointer; display: grid; place-items: center; }
  .toggle button.on { background: rgba(255, 255, 255, 0.1); color: var(--text); }
</style>
