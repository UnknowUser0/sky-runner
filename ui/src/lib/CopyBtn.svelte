<script>
  import { copy } from './format.js'
  import Icon from './Icon.svelte'
  let { value, text = 'Salin', label = undefined, cls = 'text sm' } = $props()
  let done = $state(false)
  async function run() {
    await copy(value)
    done = true
    setTimeout(() => (done = false), 1500)
  }
</script>

<button type="button" class="btn {cls}" onclick={run} aria-label={done ? undefined : label}><Icon name={done ? 'check' : 'copy'} />{done ? 'Tersalin' : text}</button>
