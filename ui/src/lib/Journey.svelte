<script>
  // Perjalanan job. steps: [{ t, w, d?, s }], s: 0 belum, 1 selesai, 2 sedang, 3 gagal.
  import { animate } from 'motion'
  import Icon from './Icon.svelte'
  import { loop } from './motion.js'
  let { steps } = $props()
  // Jalur terisi berurutan, dan titik yang sedang berjalan berdenyut.
  function fill(el, i) {
    const down = el.offsetHeight > el.offsetWidth // HP: jalur tegak
    animate(el, { [down ? 'scaleY' : 'scaleX']: [0, 1] }, { duration: 0.45, delay: i * 0.25, ease: 'easeInOut' })
  }
  const pulse = (el) => ({ destroy: loop(el, { scale: [1, 1.9], opacity: [0.6, 0] }, { duration: 1.6, ease: 'easeOut' }) })
</script>

<ol style:--n={steps.length}>
  {#each steps as { t, w, d, s }, i}
    <li>
      <span class="rail"><span class="dot s{s}">{#if s === 2}<i use:pulse></i>{:else if s === 3}<Icon name="x" size={18} />{/if}</span>{#if i < steps.length - 1}<span class="line">{#if steps[i + 1].s > 0}<i use:fill={i}></i>{/if}</span>{/if}</span>
      <span class="txt"><b>{t}</b><span class="soft">{w}</span>{#if d}<small>{d}</small>{/if}</span>
    </li>
  {/each}
</ol>

<style>
  ol { display: grid; grid-template-columns: repeat(var(--n), 1fr); }
  .rail { display: flex; align-items: center; height: 32px; }
  .dot { width: 24px; height: 24px; flex: none; display: grid; place-items: center; border-radius: 50%; background: var(--run); color: var(--bg); }
  .s0 { background: none; border: 3px solid var(--edge); }
  .s2 { width: 32px; height: 32px; background: var(--sun); }
  .s3 { width: 32px; height: 32px; background: var(--bad); }
  .line { flex: 1; height: 6px; background: var(--track); }
  .line i { display: block; width: 100%; height: 100%; background: var(--run); transform-origin: 0 0; }
  .dot i { width: 32px; height: 32px; border-radius: 50%; background: var(--sun); }
  .txt { display: grid; margin-top: 10px; padding-right: 12px; }
  @container main (max-width: 760px) {
    ol { grid-template-columns: 1fr; }
    li { display: flex; gap: 14px; }
    .rail { flex-direction: column; width: 32px; height: auto; }
    .line { width: 6px; min-height: 18px; }
    .txt { margin: 0; padding-bottom: 16px; }
  }
</style>
