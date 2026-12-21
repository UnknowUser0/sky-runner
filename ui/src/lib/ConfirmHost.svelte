<script>
  import Modal from './Modal.svelte'
  import { confirmState as s, answer } from './confirm.svelte.js'
</script>

{#if s.open}
  <Modal title={s.title} onclose={() => answer(false)}>
    <div class="body">
      {#if s.message}<p>{s.message}</p>{/if}
      <div class="acts">
        <button class="btn" onclick={() => answer(false)}>Batal</button>
        <button class="btn {s.danger ? 'danger' : 'primary'}" onclick={() => answer(true)}>{s.action}</button>
      </div>
    </div>
  </Modal>
{/if}

<style>
  .body { display: grid; gap: 20px; }
  .acts { display: flex; gap: 8px; justify-content: flex-end; }
</style>
