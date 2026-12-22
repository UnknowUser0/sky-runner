<script>
  // Status selalu ikon + teks. kind: run, prep, ok, bad, rej, off.
  import Icon from './Icon.svelte'
  let { kind, label } = $props()
</script>

<span class="st {kind}"><Icon name={{ ok: 'check', bad: 'x' }[kind] ?? kind} size={18} />{label}</span>

<style>
  .st { display: inline-flex; align-items: center; gap: 7px; font-weight: 600; white-space: nowrap; color: var(--soft); }
  .run { color: var(--run); }
  .prep { color: var(--warn); }
  .bad, .rej { color: var(--bad); }
</style>
