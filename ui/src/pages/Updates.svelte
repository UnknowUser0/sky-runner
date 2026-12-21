<script>
  import { get } from '../lib/api.js'
  import Header from '../lib/Header.svelte'

  let d = $state(null)
  let err = $state('')
  get('/updates').then((r) => (d = r), (e) => (err = e.message))
</script>

<Header title="Pembaruan" />
{#if err}<p class="error">{err}</p>{/if}
{#if d}
  <div class="card box">
    <p>Versi berjalan: <code>{d.current}</code></p>
    {#if !d.enabled}
      <p class="muted">Pemeriksaan pembaruan dimatikan (<code>SKY_UPDATE_CHECK=off</code>).</p>
    {:else if d.status.err}
      <p class="error">Gagal memeriksa rilis terbaru: {d.status.err}</p>
    {:else if d.status.available}
      <p><span class="badge wait">Tersedia</span> <b>{d.status.latest.version}</b> · {d.status.latest.name}</p>
      <p class="hint">Upgrade: ubah <code>SKY_VERSION</code> (atau tarik tag baru) lalu deploy ulang. Controller tidak memperbarui dirinya sendiri.</p>
      <a class="btn" href={d.status.latest.url} target="_blank" rel="noreferrer noopener">Catatan rilis</a>
      <pre>{d.status.latest.notes}</pre>
    {:else if d.status.latest}
      <p><span class="badge ok">Terbaru</span> {d.status.latest.version}</p>
    {:else}
      <p class="muted">Belum diperiksa.</p>
    {/if}
  </div>
{/if}

<style>
  .box { padding: 16px; display: grid; gap: 12px; max-width: 760px; font-size: 14px; }
  pre { margin: 0; white-space: pre-wrap; font-family: inherit; font-size: 13px; color: var(--muted); max-height: 320px; overflow: auto; }
  .btn { justify-self: start; text-decoration: none; }
</style>
