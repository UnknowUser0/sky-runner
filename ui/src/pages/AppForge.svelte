<script>
  // Satu platform, GitLab atau Gitea: aplikasi OAuth untuk pengguna (ADR-0008), dan koneksi access token (ADR-0007).
  import { api } from '../lib/api.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import { platformName } from '../lib/platform.js'
  import CopyField from '../lib/CopyField.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import { tr, trh } from '../lib/i18n.js'

  let { app, forges, reload } = $props()
  const gitlab = $derived(app.kind === 'gitlab')
  const name = $derived(platformName(app.kind))
  // svelte-ignore state_referenced_locally -- isian awal; halaman dibuat ulang saat platform berganti
  let form = $state({ base_url: app.base_url || (app.kind === 'gitlab' ? 'https://gitlab.com' : ''), client_id: app.client_id, client_secret: '' })
  let conn = $state({ base_url: '', owner: '', token: '' })
  let msg = $state({ app: '', appOk: '', conn: '', connOk: '', list: '' })
  let busy = $state('')
  // Halaman pembuatan aplikasi di server yang sedang diisi.
  const page = $derived(/^https?:\/\/[^/\s]+/.test(form.base_url) ? form.base_url.trim().replace(/\/+$/, '') + (gitlab ? '/-/user_settings/applications' : '/user/settings/applications') : '')

  async function run(what, fn, ok) {
    msg[what] = msg[what + 'Ok'] = ''
    busy = what
    try {
      await fn()
      msg[what + 'Ok'] = ok
      await reload()
    } catch (x) {
      msg[what] = x.message
    } finally {
      busy = ''
    }
  }
  const saveApp = (e) => (e.preventDefault(), run('app', async () => {
    await api('PUT', '/forges/apps/' + app.kind, form)
    form.client_secret = ''
  }, tr('Masuk dengan {name} aktif.', { name })))
  const saveConn = (e) => (e.preventDefault(), run('conn', async () => {
    await api('POST', '/forges', { kind: app.kind, ...conn })
    conn.token = ''
  }, tr('Koneksi disimpan. Pasang webhook-nya dengan nilai di bawah.')))
  async function removeApp() {
    if (await confirmDialog({ title: tr('Matikan masuk dengan {name}?', { name }), message: tr('Pengguna tidak bisa masuk atau mengaktifkan repo lewat {name}. Job dari repo yang sudah aktif berhenti saat token mereka habis.', { name }), action: tr('Matikan'), danger: true })) run('app', () => api('DELETE', '/forges/apps/' + app.kind), '')
  }
  async function remove(f) {
    if (await confirmDialog({ title: tr('Putuskan koneksi?'), message: tr('Job baru dari {owner} tidak diterima lagi dan antreannya dibatalkan. Riwayat job tetap ada.', { owner: f.owner }), action: tr('Putuskan'), danger: true })) run('list', () => api('DELETE', '/forges/' + f.id), '')
  }
</script>

<div class="cols" style="--min: 420px">
  <section>
    <div class="sec"><h2>{tr('1. Buat aplikasi di {name}', { name })}</h2></div>
    <div class="stack">
      <p class="soft">{#if page}{@html trh('Buka <a href="{page}" target="_blank" rel="noreferrer noopener">halaman aplikasi {name}</a>, lalu isi kolomnya dengan nilai ini.', { page, name })}{:else}{tr('Di {name}, buka Settings, Applications, lalu isi kolomnya dengan nilai ini.', { name })}{/if}</p>
      <CopyField label={tr('Nama aplikasi')} value="sky-runner" />
      <CopyField label={gitlab ? 'Redirect URI' : 'Redirect URIs'} value={app.callback_url} />
      <div>
        {#each gitlab ? [['Confidential', tr('dicentang')], ['Scopes', 'api']] : [['Confidential Client', tr('dicentang')]] as [a, b]}
          <div class="tr" style="--cols: minmax(0, 1fr) 150px; min-height: 52px"><span>{a}</span><b>{b}</b></div>
        {/each}
      </div>
      <p class="hint">{gitlab ? tr('Scope api dibutuhkan untuk memasang webhook dan membuat runner. Kosongkan scope lain.') : tr('Gitea 1.23 atau lebih baru membatasi izinnya ke repo saja. Versi lama memberi akses penuh ke akun pengguna.')}</p>
    </div>
  </section>
  <section>
    <div class="sec"><h2>{tr('2. Hubungkan ke sky-runner')}</h2>{#if app.connected}<button class="btn sm" disabled={!!busy} onclick={removeApp}>{tr('Matikan')}</button>{/if}</div>
    <form class="stack" onsubmit={saveApp}>
      <p class="soft">{@html trh('Pengguna memilih reponya sendiri dan webhook dipasang otomatis. Tombol Masuk dengan {name} muncul di halaman masuk setelah pendaftaran dibuka di <a href="#/users">Pengguna</a>.', { name })}</p>
      <label class="field">{tr('Alamat server')}<input class="input" type="url" bind:value={form.base_url} required placeholder={gitlab ? 'https://gitlab.com' : 'https://git.contoh.com'} /></label>
      <label class="field">{gitlab ? 'Application ID' : 'Client ID'}<input class="input mono" bind:value={form.client_id} required autocomplete="off" /></label>
      <PasswordInput label={gitlab ? 'Secret' : 'Client Secret'} bind:value={form.client_secret} autocomplete="off" required={!app.connected} placeholder={app.connected ? tr('Tersimpan. Isi untuk mengganti.') : ''} />
      {#if msg.app}<p class="error" role="alert">{msg.app}</p>{/if}
      <div class="acts"><button class="btn main" disabled={!!busy}>{busy === 'app' ? tr('Memeriksa…') : app.connected ? tr('Simpan perubahan') : tr('Simpan dan hubungkan')}</button><span role="status">{msg.appOk}</span></div>
      <p class="hint">{tr('Alamat ini harus bisa dijangkau dari server sky-runner dan dari dalam VM. VM memblokir jaringan privat kecuali diizinkan di host.')}</p>
    </form>
  </section>
</div>

<div class="cols" style="--min: 420px">
  <section>
    <div class="sec"><h2>{tr('Koneksi access token')}</h2></div>
    <form class="stack" onsubmit={saveConn}>
      <p class="soft">{gitlab ? tr('Tidak wajib. Untuk satu grup yang Anda urus sendiri, tanpa login pengguna. Webhook dipasang manual.') : tr('Tidak wajib. Untuk satu organisasi yang Anda urus sendiri, tanpa login pengguna. Webhook dipasang manual.')}</p>
      <label class="field">{tr('Alamat server')}<input class="input" type="url" bind:value={conn.base_url} required placeholder={gitlab ? 'https://gitlab.com' : 'https://git.contoh.com'} /></label>
      <label class="field">{gitlab ? tr('Grup atau pengguna') : tr('Organisasi atau pengguna')}<input class="input" bind:value={conn.owner} required autocomplete="off" /></label>
      <PasswordInput label="Access token" bind:value={conn.token} autocomplete="off" />
      <p class="hint">{@html gitlab ? trh('Scope: <code>api</code>. Pemilik token harus Maintainer atau Owner di project yang dipakai.') : trh('Izin: repository <code>read and write</code>, organization <code>read</code>, user <code>read</code>. Pemilik token harus admin di repo yang dipakai.')}</p>
      {#if msg.conn}<p class="error" role="alert">{msg.conn}</p>{/if}
      <div class="acts"><button class="btn" disabled={!!busy}>{busy === 'conn' ? tr('Memeriksa token…') : tr('Tambah koneksi')}</button><span role="status">{msg.connOk}</span></div>
      <p class="hint">{tr('Untuk mengganti token, isi lagi server dan pemilik yang sama. Webhook tidak berubah.')}</p>
    </form>
  </section>
  {#if forges.length}
  <section>
    <div class="sec"><h2>{tr('Koneksi tersimpan')}</h2></div>
    <div class="stack">
      {#if msg.list}<p class="error" role="alert">{msg.list}</p>{/if}
      {#each forges as f (f.id)}
        <article class="stack">
          <div class="acts between"><span><b>{f.owner}</b><small class="soft">{f.base_url}</small></span><button class="btn sm" disabled={!!busy} onclick={() => remove(f)}>{tr('Putuskan')}</button></div>
          {#if f.broken}<div class="note bad"><p>{tr('Token tersimpan tidak bisa dibuka. Putuskan koneksi ini, lalu hubungkan lagi dan perbarui webhook secret.')}</p></div>
          {:else}
            <CopyField label="Webhook URL" value={f.webhook_url} />
            <CopyField label={gitlab ? 'Secret token' : 'Secret'} value={f.webhook_secret} secret hint={gitlab ? tr('Di Settings, Webhooks: centang hanya Job events. GitLab Free tidak punya webhook grup, jadi pasang di tiap project.') : tr('Di Settings, Webhooks, Add webhook, Gitea: pilih Custom Events lalu centang hanya Workflow Job.')} />
          {/if}
        </article>
      {/each}
    </div>
  </section>
  {/if}
</div>

<style>
  .between { justify-content: space-between; }
  article + article { padding-top: 20px; border-top: 1px solid var(--line); }
</style>
