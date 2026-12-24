<script>
  import { get } from '../lib/api.js'
  import { live } from '../lib/live.js'
  import { ago } from '../lib/format.js'
  import { tr, trh, trs } from '../lib/i18n.js'

  let d = $state(null)
  let err = $state('')
  const load = () => get('/updates').then((r) => ((d = r), (err = '')), (e) => (err = e.message))
  $effect(() => {
    load()
    return live(['notifications'], load)
  })
  const s = $derived(d?.status)
  const v = $derived(s?.latest?.version?.replace(/^v/, ''))
</script>

{#if err}<p class="error" role="alert">{err}</p>{:else if !d}<p class="soft wait">{tr('Memuat…')}</p>{:else}
  <section class="stack narrow" style="gap: 24px">
    <h2>{s?.err ? tr('Rilis terbaru tidak bisa diperiksa') : s?.available ? tr('Versi {v} tersedia', { v }) : s?.latest ? tr('Anda memakai versi terbaru') : tr('Belum diperiksa')}</h2>
    {#if s?.err}<p class="error">{trs(s.err)}</p>{/if}
    <dl class="defs">
      <dt>{tr('Versi sekarang')}</dt><dd>{d.current}</dd>
      {#if s?.latest}<dt>{tr('Versi terbaru')}</dt><dd>{s.latest.published_at ? tr('{v}, terbit {published_at}', { v, published_at: ago(s.latest.published_at) }) : v}</dd>{/if}
      <dt>{tr('Diperiksa')}</dt><dd>{tr('Otomatis, tiap beberapa menit. Pembaruan tidak dipasang sendiri.')}</dd>
    </dl>
    {#if s?.available && !s.err}
      {#if s.latest.notes}<div class="panel"><b>{tr('Isi rilis')}</b><p class="notes">{s.latest.notes}</p></div>{/if}
      <h2>{tr('Cara memperbarui')}</h2>
      <ol>
        <li>{@html trh('Ubah <code>SKY_VERSION</code> di <code>.env</code> menjadi <code>{v}</code>. Di Dokploy, ubah lewat tab Environment.', { v })}</li>
        <li>{tr('Deploy ulang control plane.')}</li>
        <li>{@html trh('Buka halaman <a href="#/hosts">Host</a>. Hanya host bertanda “Agent lama” yang perlu di-upgrade: buka host-nya, lalu tekan Upgrade agent.')}</li>
      </ol>
      <div class="acts"><a class="btn" href={s.latest.url} target="_blank" rel="noreferrer noopener">{tr('Buka catatan rilis di GitHub')}</a></div>
    {/if}
  </section>
{/if}

<style>
  .notes { margin-top: 8px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 420px; overflow-y: auto; }
  ol { list-style: decimal; padding-left: 24px; display: grid; gap: 10px; }
</style>
