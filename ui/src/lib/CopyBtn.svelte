<script>
  import { copy } from './format.js'
  import { animate } from 'motion'
  import Icon from './Icon.svelte'
  let { value, text = 'Salin', label = undefined, cls = 'text sm' } = $props()
  let done = $state(false)
  const pop = (el) => void animate(el, { scale: [0.4, 1], rotate: [-25, 0] }, { type: 'spring', stiffness: 500, damping: 14 })
  async function run() {
    await copy(value)
    done = true
    setTimeout(() => (done = false), 1500)
  }
</script>

<button type="button" class="btn {cls}" onclick={run} aria-label={done ? undefined : label}>{#if done}<span class="ok" use:pop><Icon name="check" /></span>{:else}<Icon name="copy" />{/if}{done ? 'Tersalin' : text}</button>

<style>
  .ok { display: grid; }
</style>
