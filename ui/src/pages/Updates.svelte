<script>
  import { get } from '../lib/api.js'
  import { ago } from '../lib/format.js'

  let d = $state(null)
  let err = $state('')
  get('/updates').then((r) => (d = r), (e) => (err = e.message))
  const s = $derived(d?.status)
  const v = $derived(s?.latest?.version?.replace(/^v/, ''))
</script>

{#if err}<p class="error" role="alert">{err}</p>{:else if !d}<p class="soft">Memuat…</p>{:else}
  <section class="stack narrow" style="gap: 24px">
    <h2>{s?.err ? 'Rilis terbaru tidak bisa diperiksa' : s?.available ? `Versi ${v} tersedia` : s?.latest ? 'Anda memakai versi terbaru' : 'Belum diperiksa'}</h2>
    {#if s?.err}<p class="error">{s.err}</p>{/if}
    <dl class="defs">
      <dt>Versi sekarang</dt><dd>{d.current}</dd>
      {#if s?.latest}<dt>Versi terbaru</dt><dd>{v}{s.latest.published_at ? `, terbit ${ago(s.latest.published_at)}` : ''}</dd>{/if}
      <dt>Diperiksa</dt><dd>Tiap jam. Pembaruan tidak dipasang otomatis.</dd>
    </dl>
    {#if s?.available && !s.err}
      {#if s.latest.notes}<div class="panel"><b>Isi rilis</b><p class="notes">{s.latest.notes}</p></div>{/if}
      <h2>Cara memperbarui</h2>
      <ol>
        <li>Ubah <code>SKY_VERSION</code> di <code>.env</code> menjadi <code>{v}</code>. Di Dokploy, ubah lewat tab Environment.</li>
        <li>Deploy ulang control plane.</li>
        <li>Buka halaman <a href="#/hosts">Host</a>. Hanya host bertanda “Agent lama” yang perlu di-upgrade: buka host-nya, lalu tekan Upgrade agent.</li>
      </ol>
      <div class="acts"><a class="btn" href={s.latest.url} target="_blank" rel="noreferrer noopener">Buka catatan rilis di GitHub</a></div>
    {/if}
  </section>
{/if}

<style>
  .notes { margin-top: 8px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 420px; overflow-y: auto; }
  ol { list-style: decimal; padding-left: 24px; display: grid; gap: 10px; }
</style>
