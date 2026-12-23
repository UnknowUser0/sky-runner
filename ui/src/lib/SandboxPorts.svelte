<script>
  // Port HTTP sebuah sandbox yang dibagikan lewat Cloudflare.
  import { api, post } from './api.js'
  import CopyBtn from './CopyBtn.svelte'
  import Icon from './Icon.svelte'
  import { tr } from './i18n.js'
  let { box, max, reload } = $props()
  let port = $state(null)
  let busy = $state(0) // port yang sedang dibuka atau ditutup
  let err = $state('')
  const path = (p) => `/me/sandboxes/${box.id}/ports/${p}`
  async function act(p, fn) {
    busy = p
    err = ''
    try {
      await fn()
      await reload()
      return true
    } catch (x) {
      err = x.message
    } finally {
      busy = 0
    }
  }
  async function open(e) {
    e.preventDefault()
    if (await act(port, () => post(path(port)))) port = null
  }
</script>

<div>
  {#each box.ports as p (p.port)}
    <div class="p">
      <b>{p.port}</b><a href={p.url} target="_blank" rel="noreferrer noopener">{p.url.replace('https://', '')}</a>
      <span><CopyBtn value={p.url} label={tr('Salin alamat port {port}', { port: String(p.port) })} /><button class="btn text sm danger" disabled={!!busy} onclick={() => act(p.port, () => api('DELETE', path(p.port)))} aria-label={tr('Tutup port {port}', { port: String(p.port) })}>{tr('Tutup')}</button></span>
    </div>
  {/each}
  {#if box.ports.length < max}
    <form onsubmit={open}>
      <label for="port-{box.id}">{tr('Bagikan port')}</label>
      <input id="port-{box.id}" class="input" type="number" min="1" max="65535" placeholder="3000" bind:value={port} required disabled={!!busy} />
      <button class="btn sm" disabled={!!busy}><Icon name="globe" />{busy ? tr('Menunggu Cloudflare, bisa sampai semenit…') : tr('Bagikan')}</button>
    </form>
  {/if}
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  <p class="hint">{tr('Siapa pun yang punya alamatnya bisa membukanya. Alamat berubah setiap kali port dibagikan lagi.')}</p>
</div>

<style>
  div { display: grid; gap: 10px; }
  .p { grid-template-columns: 60px minmax(0, 1fr) auto; align-items: center; gap: 4px 12px; min-height: 48px; }
  .p a { overflow-wrap: anywhere; font-weight: 500; }
  .p span { display: flex; }
  form { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
  form label { font-weight: 700; }
  form input { width: 120px; }
  @container main (max-width: 760px) { .p { grid-template-columns: 60px minmax(0, 1fr); } .p span { grid-column: 1 / -1; } }
</style>
