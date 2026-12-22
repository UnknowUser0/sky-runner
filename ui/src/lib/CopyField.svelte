<script>
  import CopyBtn from './CopyBtn.svelte'
  let { label, value, hint = '', secret = false } = $props()
</script>

<div>
  <b>{label}</b>
  <div class="cf"><code>{secret ? '•'.repeat(16) : value}</code><CopyBtn {value} label={'Salin ' + label} /></div>
  {#if hint}<p class="hint">{hint}</p>{/if}
</div>

<style>
  .cf { display: flex; align-items: center; gap: 8px; margin: 6px 0; padding: 4px 4px 4px 16px; background: var(--fill); border-radius: 14px; }
  code { flex: 1; min-width: 0; overflow-wrap: anywhere; }
</style>
