<script>
  import { tone, statusLabel } from './format.js'
  let { status, label = undefined, bare = false } = $props()
  const t = $derived(tone(status))
</script>

<span class="st {t}"><i aria-hidden="true"></i>{#if !bare}{label ?? statusLabel[status] ?? status}{/if}</span>

<style>
  .st { display: inline-flex; align-items: center; gap: 7px; white-space: nowrap; }
  i { width: 9px; height: 9px; flex: none; border: 2px solid var(--c); }
  .ok { --c: var(--cobalt); } .ok i { background: var(--c); border-radius: 50%; }
  .wait { --c: var(--amber); } .wait i { border-radius: 50%; }
  .bad { --c: var(--red); } .bad i { background: var(--c); border-radius: 1px; }
  .idle { --c: var(--soft); } .idle i { border-radius: 50%; border-style: dotted; }
</style>
