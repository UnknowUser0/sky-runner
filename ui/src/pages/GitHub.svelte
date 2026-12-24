<script>
  import PasswordInput from '../lib/PasswordInput.svelte'
  import { get, api } from '../lib/api.js'
  import CopyField from '../lib/CopyField.svelte'
  import { tr, trh } from '../lib/i18n.js'

  let { reloadState } = $props()
  let d = $state(null)
  let appId = $state('')
  let key = $state('')
  let err = $state('')
  let ok = $state('')
  let busy = $state(false)
  let cid = $state('')
  let csec = $state('')
  let oerr = $state('')
  let ook = $state('')
  let obusy = $state(false)

  async function saveOAuth(e) {
    e.preventDefault()
    oerr = ook = ''
    obusy = true
    try {
      await api('PUT', '/github/oauth', { client_id: cid, client_secret: csec })
      csec = ''
      ook = tr('Masuk dengan GitHub aktif.')
      await load()
      await reloadState()
    } catch (x) {
      oerr = x.message
    } finally {
      obusy = false
    }
  }

  async function load() {
    try {
      d = await get('/github')
    } catch (e) {
      err = e.message
    }
  }
  load()

  async function save(e) {
    e.preventDefault()
    err = ok = ''
    busy = true
    try {
      const r = await api('PUT', '/github', { app_id: Number(appId), private_key: key })
      key = ''
      ok = tr('Terhubung ke {slug}.', { slug: r.slug })
      await load()
      await reloadState()
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

{#if d}
  {#if d.status.configured}
    <div class="note"><p><b>{tr('Terhubung ke GitHub.')}</b> App ID {d.status.app_id}{d.status.slug ? `, ${d.status.slug}` : ''}. {#if d.install_url}{@html trh('Bagikan <a href="{url}" target="_blank" rel="noreferrer noopener">tautan pemasangan</a> ke pengguna yang ingin memakai runner.', { url: d.install_url })}{/if}</p></div>
  {:else}
    <div class="note bad"><p>{@html trh('<b>Belum terhubung.</b> Tanpa GitHub App, sky-runner tidak menerima job. Ikuti empat langkah ini sekali saja.')}</p></div>
  {/if}
  {#if !d.public_reachable}
    <div class="note warn"><p><b>{tr('GitHub tidak bisa menjangkau server ini.')}</b> {@html trh('<code>{homepage_url}</code> bukan alamat https publik. Isi <code>SKY_PUBLIC_URL</code> dengan domain https atau tunnel supaya job bisa masuk.', { homepage_url: d.homepage_url })}</p></div>
  {/if}

  <ol class="steps">
    <li><span class="n" aria-hidden="true">1</span><div>
      <h2>{tr('Buat GitHub App')}</h2>
      <p class="soft">{@html trh('Buka <a href="https://github.com/settings/apps/new" target="_blank" rel="noreferrer noopener">pembuatan GitHub App</a>, lalu isi kolomnya dengan nilai ini. Untuk organisasi, buka lewat Settings organisasi, Developer settings.')}</p>
      <CopyField label="Homepage URL" value={d.homepage_url} />
      <CopyField label="Callback URL" value={d.callback_url} hint={tr('Centang Request user authorization (OAuth) during installation. Biarkan Expire user tokens dan Enable Device Flow kosong.')} />
      <CopyField label="Webhook URL" value={d.webhook_url} hint={tr('Centang Active dan biarkan SSL verification aktif.')} />
      <CopyField label="Webhook secret" value={d.webhook_secret} secret hint={tr('Dibuat otomatis dan disimpan terenkripsi.')} />
    </div></li>
    <li><span class="n" aria-hidden="true">2</span><div>
      <h2>{tr('Atur izin')}</h2>
      <div>
        {#each [['Repository, Actions', 'Read-only'], ['Repository, Metadata', 'Read-only'], ['Repository, Administration', 'Read and write'], ['Organization, Self-hosted runners', 'Read and write'], ['Subscribe to events', 'Workflow job'], [tr('Bisa dipasang di'), 'Any account']] as [a, b]}
          <div class="tr" style="--cols: minmax(0, 1fr) 150px; min-height: 52px"><span>{a}</span><b>{b}</b></div>
        {/each}
      </div>
      <p class="hint">{tr('Izin Actions juga dipakai untuk menampilkan log job. Pilih Only on this account bila runner hanya untuk akun Anda sendiri; pendaftaran terbuka butuh Any account.')}</p>
    </div></li>
    <li><span class="n" aria-hidden="true">3</span><div>
      <h2>{tr('Hubungkan ke sky-runner')}</h2>
      <p class="soft">{tr('Salin App ID, lalu buat private key dan tempel isi berkas .pem di sini.')}</p>
      <form class="stack" onsubmit={save}>
        <label class="field" style="max-width: 260px">App ID<input class="input" inputmode="numeric" bind:value={appId} required placeholder={d.status.app_id ? String(d.status.app_id) : '123456'} /></label>
        <label class="field">Private key (.pem)<textarea class="input mono" rows="4" bind:value={key} required placeholder="-----BEGIN RSA PRIVATE KEY-----"></textarea></label>
        {#if err}<p class="error" role="alert">{err}</p>{/if}
        <div class="acts"><button class="btn main" disabled={busy}>{busy ? tr('Memeriksa ke GitHub…') : d.status.configured ? tr('Ganti kredensial') : tr('Simpan dan hubungkan')}</button><span role="status">{ok}</span></div>
      </form>
    </div></li>
    <li><span class="n" aria-hidden="true">4</span><div>
      <h2>{tr('Aktifkan masuk dengan GitHub')}</h2>
      <p class="soft">{tr('Buat client secret di halaman App yang sama. Pengguna memakainya untuk masuk dengan GitHub, mengaitkan akun, dan memilih repo.')}</p>
      <form class="stack" onsubmit={saveOAuth}>
        <label class="field">Client ID<input class="input mono" bind:value={cid} required placeholder={d.status.client_id || 'Iv1.0123456789abcdef'} autocomplete="off" /></label>
        <PasswordInput label="Client secret" bind:value={csec} autocomplete="off" placeholder={d.status.oauth_configured ? tr('Tersimpan. Isi untuk mengganti.') : ''} />
        {#if oerr}<p class="error" role="alert">{oerr}</p>{/if}
        <div class="acts"><button class="btn main" disabled={obusy || !d.status.configured}>{obusy ? tr('Menyimpan…') : d.status.oauth_configured ? tr('Ganti kredensial') : tr('Simpan')}</button><span role="status">{ook}</span></div>
        {#if !d.status.configured}<p class="hint">{tr('Selesaikan langkah 3 dulu.')}</p>{/if}
      </form>
    </div></li>
  </ol>
{:else if err}<p class="error" role="alert">{err}</p>{:else}<p class="soft wait">{tr('Memuat…')}</p>{/if}

<style>
  .steps { display: grid; gap: 48px; }
  .steps > li { display: grid; grid-template-columns: 44px minmax(0, 1fr); gap: 20px; }
  .steps > li > div { display: grid; gap: 18px; padding-top: 6px; max-width: 680px; }
  .n { width: 44px; height: 44px; display: grid; place-items: center; border-radius: 50%; background: var(--btn); color: var(--btn-t); font-size: 20px; font-weight: 700; }
  @container main (max-width: 760px) { .steps > li { grid-template-columns: minmax(0, 1fr); gap: 8px; } }
</style>
