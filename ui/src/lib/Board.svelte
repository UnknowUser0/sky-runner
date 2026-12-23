<script>
  // Papan kuning pembuka halaman: judul besar, muka jam, dan daftar. Dipakai semua halaman yang berpusat pada jam.
  // side: isi di bawah judul; children: daftar di kanan. Prop lain diteruskan ke Dial.
  import Dial from './Dial.svelte'
  let { title, text = '', side = undefined, children = undefined, ...dial } = $props()
</script>

<section class="ground">
  <div class="txt">
    <div><h1>{title}</h1>{#if text}<p>{text}</p>{/if}</div>
    {@render side?.()}
  </div>
  <div class="dial"><Dial {...dial} /></div>
  <div class="list">{@render children?.()}</div>
</section>

<style>
  section { display: grid; grid-template-columns: minmax(230px, 1fr) minmax(0, 620px) minmax(300px, 1.25fr); gap: 32px 48px; padding: 18px var(--pad) 40px; }
  section:only-child { min-height: calc(100vh - 72px); align-content: start; }
  .txt { align-self: start; min-height: min(620px, 43cqw); display: flex; flex-direction: column; justify-content: space-between; gap: 28px; padding-top: 18px; }
  h1 { font-size: 62px; line-height: 0.92; letter-spacing: -0.05em; }
  p { margin-top: 18px; font-size: 18px; text-wrap: pretty; }
  .list { display: flex; flex-direction: column; gap: 22px; padding-top: 14px; min-width: 0; }
  @container main (max-width: 1180px) {
    section { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
    .txt { min-height: 0; grid-column: 1 / -1; flex-flow: row wrap; align-items: flex-end; }
    .txt > :global(*) { flex: 1 1 300px; }
  }
  @container main (max-width: 760px) {
    section { grid-template-columns: minmax(0, 1fr); padding: 8px 20px 32px; gap: 24px; }
    .txt { padding-top: 8px; gap: 20px; }
    h1 { font-size: 46px; }
    p { margin-top: 12px; }
  }
</style>
