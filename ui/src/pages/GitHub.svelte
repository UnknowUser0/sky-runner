<script>
  import { get, api } from '../lib/api.js'
  import Header from '../lib/Header.svelte'
  import CopyField from '../lib/CopyField.svelte'
  import Icon from '../lib/Icon.svelte'

  let { reloadState } = $props()
  let d = $state(null)
  let appId = $state('')
  let key = $state('')
  let err = $state('')
  let ok = $state('')
  let busy = $state(false)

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

<Header title="GitHub App" />

{#if d}
  {#if d.status.configured}
    <div class="card done">
      <span class="dot ok"></span>
      <div>
        <strong>Terhubung</strong> · App ID {d.status.app_id}{d.status.slug ? ` · ${d.status.slug}` : ''}
        {#if d.install_url}<div class="hint">Minta pengguna memasang App di akun/organisasinya: <a href={d.install_url} target="_blank" rel="noreferrer noopener">{d.install_url}</a></div>{/if}
        {#if d.status.locked}<div class="hint">Kredensial diatur lewat env/file di server, jadi tidak bisa diubah dari sini.</div>{/if}
      </div>
    </div>
  {/if}

  {#if !d.public_reachable}
    <div class="warn" role="status"><Icon name="warn" size={14} /><span>Alamat <code>{d.homepage_url}</code> bukan https publik, jadi GitHub tidak bisa mengirim webhook ke sana. Isi <code>SKY_PUBLIC_URL</code> dengan domain https (atau tunnel) agar job bisa masuk.</span></div>
  {/if}

  {#if !d.status.locked}
    <ol class="steps">
      <li>
        <h2>1. Buat GitHub App</h2>
        <p class="muted">Buka <a href="https://github.com/settings/apps/new" target="_blank" rel="noreferrer noopener">GitHub → Settings → Developer settings → GitHub Apps → New</a> (untuk organisasi: Settings organisasi → Developer settings). Isi kolom berikut dengan nilai di bawah.</p>
        <div class="fields card">
          <CopyField label="Homepage URL" value={d.homepage_url} />
          <CopyField label="Callback URL / Redirect URI" value={d.callback_url} hint="Dipakai GitHub untuk login pengguna lewat OAuth. sky-runner memakai akun lokal, jadi biarkan “Request user authorization (OAuth) during installation”, “Enable Device Flow”, dan “Expire user tokens” tidak dicentang." />
          <CopyField label="Webhook URL" value={d.webhook_url} hint="Centang Webhook → Active dan SSL verification: Enable." />
          <CopyField label="Webhook secret" value={d.webhook_secret} hint="Dibuat otomatis dan disimpan terenkripsi di database." />
        </div>
      </li>
      <li>
        <h2>2. Izin dan event</h2>
        <ul class="perm">
          <li><b>Repository → Actions</b>: Read-only</li>
          <li><b>Repository → Metadata</b>: Read-only</li>
          <li><b>Repository → Administration</b>: Read and write (runner level repo, perlu bila dipasang di akun pribadi)</li>
          <li><b>Organization → Self-hosted runners</b>: Read and write</li>
          <li><b>Subscribe to events</b>: centang <b>Workflow job</b></li>
          <li><b>Where can this GitHub App be installed?</b>: <i>Any account</i> bila dipakai akun lain, atau <i>Only on this account</i></li>
        </ul>
      </li>
      <li>
        <h2>3. Hubungkan</h2>
        <p class="muted">Setelah <b>Create GitHub App</b>: salin <b>App ID</b> dari bagian atas halaman, lalu <b>Generate a private key</b> dan tempel isi file <code>.pem</code>-nya.</p>
        <form class="card form" onsubmit={save}>
          <label class="field">App ID<input class="input" inputmode="numeric" bind:value={appId} required placeholder="123456" /></label>
          <label class="field">Private key (.pem)<textarea class="textarea" bind:value={key} required placeholder="-----BEGIN RSA PRIVATE KEY-----"></textarea></label>
          {#if err}<p class="error" role="alert">{err}</p>{/if}
          {#if ok}<p class="okmsg" role="status">{ok}</p>{/if}
          <button class="btn primary" disabled={busy}>{busy ? 'Memeriksa ke GitHub…' : d.status.configured ? 'Ganti kredensial' : 'Simpan dan hubungkan'}</button>
          <p class="hint">Disimpan terenkripsi di database controller. Controller memeriksa pasangan App ID + private key ke GitHub sebelum menyimpan.</p>
        </form>
      </li>
    </ol>
  {/if}
{:else if err}
  <p class="error">{err}</p>
{/if}

<style>
  .done { display: flex; gap: 12px; align-items: flex-start; padding: 14px; margin-bottom: 20px; font-size: 14px; }
  .done .dot { margin-top: 8px; }
  .warn { display: flex; gap: 8px; align-items: flex-start; padding: 8px 12px; border-radius: 6px; margin-bottom: 20px; background: rgba(245, 184, 61, 0.08); color: var(--warn); font-size: 13px; }
  .steps { list-style: none; margin: 0; padding: 0; display: grid; gap: 32px; max-width: 760px; }
  h2 { font-size: 16px; font-weight: 600; margin-bottom: 8px; }
  .fields, .form { padding: 16px; display: grid; gap: 16px; margin-top: 12px; }
  .perm { margin: 10px 0 0; padding-left: 18px; display: grid; gap: 6px; font-size: 14px; }
  .okmsg { color: var(--ok); font-size: 14px; }
  .btn { justify-self: start; }
  a { color: #b58cf0; }
</style>
