<script>
  import PasswordInput from '../lib/PasswordInput.svelte'
  import { get, api } from '../lib/api.js'
  import CopyField from '../lib/CopyField.svelte'
  import Status from '../lib/Status.svelte'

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
      ook = 'Pengaitan akun GitHub aktif.'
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
      ok = `Terhubung ke GitHub App “${r.slug}”.`
      await load()
      await reloadState()
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

<h2>GitHub App</h2>
{#if d}
  {#if d.status.configured}
    <p class="done"><Status status="active" label="Terhubung" /> App ID {d.status.app_id}{d.status.slug ? `, ${d.status.slug}` : ''}</p>
    {#if d.install_url}<p class="soft">Minta pengguna memasang App ini di akun atau organisasinya: <a href={d.install_url} target="_blank" rel="noreferrer noopener">{d.install_url}</a></p>{/if}
  {:else}
    <p class="soft intro">Belum terhubung. Tanpa GitHub App, controller tidak menerima job. Ikuti langkah-langkah ini sekali saja.</p>
  {/if}

  {#if !d.public_reachable}
    <p class="warn" role="status">Alamat <code>{d.homepage_url}</code> bukan https publik, jadi GitHub tidak bisa mengirim webhook ke sana. Isi <code>SKY_PUBLIC_URL</code> dengan domain https atau tunnel agar job bisa masuk.</p>
  {/if}

  <ol class="steps">
    <li>
      <h3>Buat GitHub App</h3>
      <p class="soft">Buka <a href="https://github.com/settings/apps/new" target="_blank" rel="noreferrer noopener">pembuatan GitHub App</a> (untuk organisasi: Settings organisasi, lalu Developer settings). Isi kolom berikut dengan nilai di bawah.</p>
      <div class="fields">
        <CopyField label="Homepage URL" value={d.homepage_url} />
        <CopyField label="Callback URL" value={d.callback_url} hint="Centang “Request user authorization (OAuth) during installation”. Ini yang membuat pengguna bisa masuk dengan GitHub. Biarkan “Expire user tokens” dan “Enable Device Flow” tidak dicentang." />
        <CopyField label="Webhook URL" value={d.webhook_url} hint="Centang Active, dan biarkan SSL verification aktif." />
        <CopyField label="Webhook secret" value={d.webhook_secret} hint="Dibuat otomatis dan disimpan terenkripsi di database." />
      </div>
    </li>
    <li>
      <h3>Atur izin dan event</h3>
      <ul class="perm">
        <li>Repository, Actions: <b>Read-only</b></li>
        <li>Repository, Metadata: <b>Read-only</b></li>
        <li>Repository, Administration: <b>Read and write</b> (runner level repo, perlu bila dipasang di akun pribadi)</li>
        <li>Organization, Self-hosted runners: <b>Read and write</b></li>
        <li>Subscribe to events: centang <b>Workflow job</b></li>
        <li>Where can this GitHub App be installed: <b>Any account</b> bila dipakai akun lain, atau <b>Only on this account</b></li>
      </ul>
    </li>
    <li>
      <h3>Hubungkan ke controller</h3>
      <p class="soft">Setelah menekan Create GitHub App, salin <b>App ID</b> dari bagian atas halaman. Lalu pilih Generate a private key dan tempel isi file <code>.pem</code>-nya.</p>
      <form onsubmit={save}>
        <label class="field">App ID<input class="input" inputmode="numeric" bind:value={appId} required placeholder="123456" /></label>
        <label class="field">Private key (.pem)<textarea class="textarea" bind:value={key} required placeholder="-----BEGIN RSA PRIVATE KEY-----"></textarea></label>
        {#if err}<p class="error" role="alert">{err}</p>{/if}
        {#if ok}<p role="status">{ok}</p>{/if}
        <button class="btn primary" disabled={busy} style="justify-self:start">{busy ? 'Memeriksa ke GitHub…' : d.status.configured ? 'Ganti kredensial' : 'Simpan dan hubungkan'}</button>
        <p class="hint">Controller memeriksa pasangan App ID dan private key ke GitHub sebelum menyimpan. Hasilnya tersimpan terenkripsi di database.</p>
      </form>
    </li>
    <li>
      <h3>Aktifkan pengaitan akun GitHub</h3>
      <p class="soft">Di halaman App yang sama, bagian Client secrets, pilih Generate a new client secret. Salin <b>Client ID</b> dan secret-nya ke sini. Pengguna masuk dengan email, lalu memakai ini untuk mengaitkan akun GitHub mereka dan memilih repo sendiri.</p>
      <form onsubmit={saveOAuth}>
        <label class="field">Client ID<input class="input" bind:value={cid} required placeholder={d.status.client_id || 'Iv1.0123456789abcdef'} autocomplete="off" /></label>
        <label class="field">Client secret<PasswordInput bind:value={csec} autocomplete="off" /></label>
        {#if oerr}<p class="error" role="alert">{oerr}</p>{/if}
        {#if ook}<p role="status">{ook}</p>{/if}
        <button class="btn primary" disabled={obusy || !d.status.configured} style="justify-self:start">{obusy ? 'Menyimpan…' : d.status.oauth_configured ? 'Ganti kredensial' : 'Simpan'}</button>
        {#if !d.status.configured}<p class="hint">Hubungkan App ID dan private key dulu (langkah 3).</p>{/if}
        {#if d.status.oauth_configured}<p class="hint">Pengaitan GitHub aktif. Client ID tersimpan: <code>{d.status.client_id}</code>.</p>{/if}
      </form>
    </li>
  </ol>
{:else if err}
  <p class="error">{err}</p>
{/if}

<style>
  h2 { font-size: 22px; font-stretch: 108%; margin-bottom: 12px; }
  h3 { font-size: 16px; margin-bottom: 8px; }
  .done { display: flex; gap: 10px; margin-bottom: 8px; }
  .intro { margin-bottom: 8px; }
  .warn { margin: 16px 0; padding: 10px 12px; border-left: 3px solid var(--amber); background: color-mix(in srgb, var(--amber) 10%, transparent); }
  .steps { list-style: none; margin: 28px 0 0; padding: 0; display: grid; gap: 40px; counter-reset: s; }
  .steps > li { counter-increment: s; display: grid; gap: 12px; padding-left: 44px; position: relative; }
  .steps > li::before { content: counter(s); position: absolute; left: 0; top: -2px; width: 30px; height: 30px; border: 1.5px solid var(--ink); display: grid; place-items: center; font-weight: 600; font-stretch: 112%; }
  .fields, form { display: grid; gap: 16px; }
  .perm { margin: 0; padding-left: 18px; display: grid; gap: 6px; }
</style>
