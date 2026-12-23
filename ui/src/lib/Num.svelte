<script>
  // Angka yang menghitung ke nilai barunya saat berubah; saat pertama muncul langsung benar.
  import { untrack } from 'svelte'
  import { grow } from './motion.js'
  import { num } from './i18n.js'
  let { value, fmt = (n) => num(Math.round(n)) } = $props()
  let rows = $state.raw(untrack(() => [[value]]))
  $effect(() => { const v = value; return grow(untrack(() => rows), [[v]], (r) => (rows = r)) })
</script>

{fmt(rows[0][0])}
