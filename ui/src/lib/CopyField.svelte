<script>
  import Icon from './Icon.svelte'
  import { copy } from './format.js'
  let { label, value, multiline = false, hint = '' } = $props()
  let done = $state(false)
  async function doCopy() {
    await copy(value)
    done = true
    setTimeout(() => (done = false), 1500)
  }
</script>

<div class="field">
  <span class="label">{label}</span>
  <div class="row">
    <code class={multiline ? 'multi' : ''}>{value}</code>
    <button class="btn small" onclick={doCopy} aria-label={'Salin ' + label}>
      <Icon name={done ? 'check' : 'copy'} size={14} />{done ? 'Tersalin' : 'Salin'}
    </button>
  </div>
  {#if hint}<span class="hint">{hint}</span>{/if}
</div>

<style>
  .field { display: grid; gap: 6px; }
  .label { font-size: 13px; color: var(--muted); }
  .row { display: flex; gap: 8px; align-items: stretch; }
  code { flex: 1; min-width: 0; background: var(--bg); border: 1px solid var(--border); border-radius: 6px; padding: 7px 10px; overflow-x: auto; white-space: nowrap; font-size: 13px; }
  code.multi { white-space: pre-wrap; word-break: break-all; }
  .btn { flex: none; }
</style>
