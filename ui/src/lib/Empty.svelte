<script>
  // Keadaan kosong: apa yang belum ada, dan langkah berikutnya.
  import Weather from './Weather.svelte'
  let { kind = 'partly', title, text = '', children = undefined } = $props()
</script>

<section class="panel">
  <Weather {kind} width={84} />
  <h2>{title}</h2>
  {#if text}<p>{text}</p>{/if}
  {#if children}<div class="acts">{@render children()}</div>{/if}
</section>

<style>
  section { display: grid; justify-items: start; gap: 12px; max-width: 640px; }
</style>
