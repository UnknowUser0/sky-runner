<script>
  // <dialog> bawaan: fokus terkurung, Esc menutup, latar tidak bisa diklik.
  import { animate } from 'motion'
  import Icon from './Icon.svelte'
  import { spring } from './motion.js'
  import { tr } from './i18n.js'
  let { title, onclose, width = 560, children } = $props()
  const open = (el) => (el.showModal(), void animate(el, { opacity: [0, 1], y: [28, 0], scale: [0.97, 1] }, spring))
</script>

<dialog use:open style:max-width="{width}px" aria-label={title} oncancel={(e) => (e.preventDefault(), onclose())} onmousedown={(e) => e.target === e.currentTarget && onclose()}>
  <div class="in">
    <header><h2>{title}</h2><button class="x" onclick={onclose} aria-label={tr('Tutup')}><Icon name="x" size={24} /></button></header>
    {@render children()}
  </div>
</dialog>

<style>
  dialog { --top: clamp(16px, 9dvh, 80px); width: calc(100% - 32px); margin: var(--top) auto auto; max-height: calc(100dvh - var(--top) - 16px); overscroll-behavior: contain; padding: 0; border: 0; background: var(--bg); color: var(--ink); overflow: auto; }
  dialog::backdrop { background: rgb(23 21 15 / 0.6); }
  .in { display: grid; grid-template-columns: minmax(0, 1fr); gap: 20px; padding: 26px clamp(20px, 5vw, 32px) 32px; }
  header { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
  .x { width: 44px; height: 44px; flex: none; display: grid; place-items: center; border: 0; border-radius: 50%; background: none; }
  .x:hover { background: var(--fill); }
</style>
