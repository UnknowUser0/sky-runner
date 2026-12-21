<script>
  import { get } from '../lib/api.js'
  import { ago } from '../lib/format.js'
  import Status from '../lib/Status.svelte'

  let d = $state(null)
  let err = $state('')
  get('/updates').then((r) => (d = r), (e) => (err = e.message))
</script>

<h2>Pembaruan</h2>
{#if err}<p class="error">{err}</p>{/if}
{#if d}
  <p class="soft" style="margin:8px 0 20px">Versi berjalan: <b>{d.current}</b>. Controller mengecek rilis terbaru di GitHub tiap jam. Ia tidak memperbarui dirinya sendiri.</p>
  {#if d.status?.err}
    <p class="error">Gagal memeriksa rilis terbaru: {d.status.err}</p>
  {:else if d.status?.available}
    <p><Status status="queued" label="Tersedia" /> <b>{d.status.latest.version}</b> {d.status.latest.published_at ? `(terbit ${ago(d.status.latest.published_at)})` : ''}</p>
    {#if d.status.latest.notes}<pre>{d.status.latest.notes}</pre>{/if}
    <h3>Cara memperbarui</h3>
    <p class="soft" style="margin:8px 0 14px">Ubah <code>SKY_VERSION</code> di <code>.env</code> (atau Environment di Dokploy) ke versi baru, lalu deploy ulang. Host agent memperbarui diri dengan menjalankan ulang perintah pemasangan dari halaman Host.</p>
    <a class="btn" href={d.status.latest.url} target="_blank" rel="noreferrer noopener">Buka catatan rilis di GitHub</a>
  {:else if d.status?.latest}
    <p><Status status="active" label="Sudah terbaru" /> {d.status.latest.version}</p>
  {:else}
    <p class="soft">Belum diperiksa. Coba lagi beberapa saat.</p>
  {/if}
{/if}

<style>
  h2 { font-size: 22px; font-stretch: 108%; }
  h3 { font-size: 15px; margin-top: 28px; }
  pre { margin: 14px 0 0; padding: 14px; background: var(--paper); border: 1px solid var(--rule); white-space: pre-wrap; font: 13px/1.5 'IBM Plex Mono', monospace; max-height: 240px; overflow: auto; }
</style>
