<script>
  // Logo dipakai sebagai mask, jadi warnanya mengikuti `color` (terang/gelap otomatis).
  let { size = 28 } = $props()
</script>

<span class="logo" style:--s="{size}px" role="img" aria-label="sky-runner"></span>

<style>
  .logo { display: inline-block; flex: none; width: var(--s); height: var(--s); background: currentColor; -webkit-mask: url('/logo.png') center / contain no-repeat; mask: url('/logo.png') center / contain no-repeat; }
</style>
