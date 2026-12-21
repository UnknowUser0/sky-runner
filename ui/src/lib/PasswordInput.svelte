<script>
  // Kolom password dengan tombol mata. rules=true menampilkan daftar syarat yang terpenuhi.
  import Icon from './Icon.svelte'
  import { passwordChecks } from './password.js'
  let { value = $bindable(''), autocomplete = 'current-password', rules = false, required = true } = $props()
  let show = $state(false)
  const checks = $derived(passwordChecks(value))
</script>

<span class="pw">
  <input class="input" type={show ? 'text' : 'password'} bind:value {autocomplete} {required} />
  <button type="button" class="eye" aria-label={show ? 'Sembunyikan password' : 'Tampilkan password'} aria-pressed={show} onclick={() => (show = !show)}>
    <Icon name={show ? 'eyeoff' : 'eye'} size={17} />
  </button>
</span>
{#if rules}
  <ul class="rules" aria-label="Syarat password">
    {#each checks as c}<li class:ok={c.ok}><span aria-hidden="true">{c.ok ? '✓' : '○'}</span> {c.label}</li>{/each}
  </ul>
{/if}

<style>
  .pw { position: relative; display: block; }
  .pw .input { width: 100%; padding-right: 42px; }
  .eye { position: absolute; right: 2px; top: 50%; transform: translateY(-50%); width: 38px; height: 34px; display: grid; place-items: center; background: none; border: 0; color: var(--soft); cursor: pointer; }
  .eye:hover, .eye[aria-pressed='true'] { color: var(--ink); }
  .rules { list-style: none; margin: 8px 0 0; padding: 0; display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 13px; color: var(--soft); }
  .rules li.ok { color: var(--green, #2f7d4f); }
</style>
