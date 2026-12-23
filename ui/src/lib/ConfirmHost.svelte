<script>
  import Modal from './Modal.svelte'
  import { confirmState as s, answer } from './confirm.svelte.js'
  import { tr } from './i18n.js'
</script>

{#if s.open}
  <Modal title={s.title} onclose={() => answer(false)}>
    {#if s.message}<p>{s.message}</p>{/if}
    <div class="acts end">
      <button class="btn" onclick={() => answer(false)}>{tr('Batal')}</button>
      <button class="btn main" class:danger={s.danger} onclick={() => answer(true)}>{s.action}</button>
    </div>
  </Modal>
{/if}
