<script>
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
  <div class="cf">
    <code class={multiline ? 'multi' : ''}>{value}</code>
    <button class="btn" onclick={doCopy} aria-label={'Salin ' + label}>{done ? 'Tersalin' : 'Salin'}</button>
  </div>
  {#if hint}<span class="hint">{hint}</span>{/if}
</div>

<style>
  .field { display: grid; gap: 6px; }
  .label { font-weight: 500; }
  .cf { display: flex; gap: 8px; align-items: stretch; }
  code { flex: 1; min-width: 0; background: var(--paper); border: 1px solid var(--rule); border-radius: 6px; padding: 8px 10px; overflow-x: auto; white-space: nowrap; }
  code.multi { white-space: pre-wrap; word-break: break-all; }
  .btn { flex: none; }
  .hint { font-weight: 400; }
</style>
