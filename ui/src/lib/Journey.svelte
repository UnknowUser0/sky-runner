<script>
  // Perjalanan job. steps: [{ t, w, d?, s }], s: 0 belum, 1 selesai, 2 sedang, 3 gagal.
  import Icon from './Icon.svelte'
  let { steps } = $props()
</script>

<ol style:--n={steps.length}>
  {#each steps as { t, w, d, s }, i}
    <li>
      <span class="rail"><span class="dot s{s}">{#if s === 3}<Icon name="x" size={18} />{/if}</span>{#if i < steps.length - 1}<span class="line" class:on={steps[i + 1].s > 0}></span>{/if}</span>
      <span class="txt"><b>{t}</b><span class="soft">{w}</span>{#if d}<small>{d}</small>{/if}</span>
    </li>
  {/each}
</ol>

<style>
  ol { display: grid; grid-template-columns: repeat(var(--n), 1fr); }
  .rail { display: flex; align-items: center; height: 32px; }
  .dot { width: 24px; height: 24px; flex: none; display: grid; place-items: center; border-radius: 50%; background: var(--h2); color: var(--bg); }
  .s0 { background: none; border: 3px solid var(--edge); }
  .s2 { width: 32px; height: 32px; background: var(--sun); }
  .s3 { width: 32px; height: 32px; background: var(--bad); }
  .line { flex: 1; height: 6px; background: var(--track); }
  .on { background: var(--h2); }
  .txt { display: grid; margin-top: 10px; padding-right: 12px; }
  @container main (max-width: 760px) {
    ol { grid-template-columns: 1fr; }
    li { display: flex; gap: 14px; }
    .rail { flex-direction: column; width: 32px; height: auto; }
    .line { width: 6px; min-height: 18px; }
    .txt { margin: 0; padding-bottom: 16px; }
  }
</style>
