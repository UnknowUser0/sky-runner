<script>
  let { title, children } = $props()
</script>

<div class="head">
  <h1>{title}</h1>
  <div class="actions">{@render children?.()}</div>
</div>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap; margin-bottom: 24px; }
  h1 { font-size: 28px; font-weight: 400; }
  .actions { display: flex; gap: 10px; align-items: center; }
</style>
