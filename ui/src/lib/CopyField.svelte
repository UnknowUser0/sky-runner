<script>
  import CopyBtn from './CopyBtn.svelte'
  import { tr } from './i18n.js'
  let { label, value, hint = '', secret = false } = $props()
</script>

<div>
  <b>{label}</b>
  <div class="cf"><code>{secret ? '•'.repeat(16) : value}</code><CopyBtn {value} label={tr('Salin {label}', { label })} /></div>
  {#if hint}<p class="hint">{hint}</p>{/if}
</div>

<style>
  .cf { display: flex; align-items: center; gap: 8px; margin: 6px 0; padding: 4px 4px 4px 16px; background: var(--fill); }
  code { flex: 1; min-width: 0; overflow-wrap: anywhere; }
</style>
