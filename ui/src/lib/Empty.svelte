<script>
  // Keadaan kosong: apa yang belum ada, dan langkah berikutnya.
  import Mini from './Mini.svelte'
  let { title, text = '', children = undefined } = $props()
</script>

<section>
  <Mini size={72} />
  <h2>{title}</h2>
  {#if text}<p>{text}</p>{/if}
  {#if children}<div class="acts">{@render children()}</div>{/if}
</section>

<style>
  section { display: grid; justify-items: start; gap: 12px; max-width: 640px; padding: 8px 0; }
  .acts { margin-top: 8px; }
</style>
