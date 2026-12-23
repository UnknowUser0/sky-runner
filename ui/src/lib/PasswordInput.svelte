<script>
  // Kolom password dengan tombol mata. rules=true menampilkan daftar syarat yang terpenuhi.
  import Icon from './Icon.svelte'
  import { passwordChecks } from './password.js'
  import { tr } from './i18n.js'
  let { label, value = $bindable(''), autocomplete = 'current-password', rules = false, required = true, placeholder = '' } = $props()
  let show = $state(false)
  const id = $props.id()
</script>

<div class="field">
  <label for={id}>{label}</label>
  <span class="pw">
    <input {id} class="input" type={show ? 'text' : 'password'} bind:value {autocomplete} {required} {placeholder} />
    <button type="button" aria-label={tr('Tampilkan password')} aria-pressed={show} onclick={() => (show = !show)}><Icon name={show ? 'eyeoff' : 'eye'} size={22} /></button>
  </span>
  {#if rules}
    <ul aria-label={tr('Syarat password')}>
      {#each passwordChecks(value) as c}<li class:ok={c.ok}><Icon name={c.ok ? 'check' : 'dot'} size={17} />{c.label}<span class="sr">, {c.ok ? tr('terpenuhi') : tr('belum terpenuhi')}</span></li>{/each}
    </ul>
  {/if}
</div>

<style>
  .pw { position: relative; display: block; }
  .pw .input { padding-right: 56px; }
  button { position: absolute; right: 4px; top: 2px; width: 44px; height: 44px; display: grid; place-items: center; border: 0; background: none; }
  ul { display: flex; flex-wrap: wrap; gap: 4px 18px; margin-top: 4px; font-size: 16px; font-weight: 400; color: var(--soft); }
  li { display: flex; align-items: center; gap: 6px; }
  .ok { color: var(--ink); }
</style>
