<script>
  // Koneksi Gitea dan GitLab (ADR-0007).
  import { api, get } from '../lib/api.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import { platformName } from '../lib/platform.js'
  import CopyField from '../lib/CopyField.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import Select from '../lib/Select.svelte'
  import { tr, trh } from '../lib/i18n.js'

  const KINDS = [{ value: 'gitea', label: 'Gitea' }, { value: 'gitlab', label: 'GitLab' }]
  let d = $state(null)
  let form = $state({ kind: 'gitea', base_url: '', owner: '', token: '' })
  let err = $state('')
  let formErr = $state('')
  let ok = $state('')
  let busy = $state(false)

  const load = () => get('/forges').then((r) => ((d = r.forges), (err = '')), (e) => (err = e.message))
  load()

  async function save(e) {
    e.preventDefault()
    formErr = ok = ''
    busy = true
    try {
      await api('POST', '/forges', form)
      ok = tr('Koneksi disimpan. Pasang webhook-nya dengan nilai di atas.')
      form.token = ''
      await load()
    } catch (x) {
      formErr = x.message
    } finally {
      busy = false
    }
  }
  async function remove(f) {
    if (!(await confirmDialog({ title: tr('Putuskan koneksi?'), message: tr('Job baru dari {owner} tidak diterima lagi dan antreannya dibatalkan. Riwayat job tetap ada.', { owner: f.owner }), action: tr('Putuskan'), danger: true }))) return
    try {
      await api('DELETE', '/forges/' + f.id)
      await load()
    } catch (x) {
      err = x.message
    }
  }
</script>

<p class="soft">{tr('Jalankan job Gitea Actions dan GitLab CI di VM yang sama. Satu koneksi untuk satu organisasi, grup, atau pengguna.')}</p>
{#if err}<p class="error" role="alert">{err}</p>{/if}
{#each d ?? [] as f (f.id)}
  <section class="stack">
    <div class="sec"><h2>{platformName(f.kind)}, {f.owner}</h2><button class="btn sm" onclick={() => remove(f)}>{tr('Putuskan')}</button></div>
    <p class="soft">{f.base_url}</p>
    {#if f.broken}<div class="note bad"><p>{tr('Token tersimpan tidak bisa dibuka. Putuskan koneksi ini, lalu hubungkan lagi dan perbarui webhook secret.')}</p></div>
    {:else}
      <CopyField label="Webhook URL" value={f.webhook_url} />
      <CopyField label={f.kind === 'gitlab' ? 'Secret token' : 'Secret'} value={f.webhook_secret} secret hint={f.kind === 'gitlab' ? tr('Di Settings, Webhooks: centang hanya Job events. GitLab Free tidak punya webhook grup, jadi pasang di tiap project.') : tr('Di Settings, Webhooks, Add webhook, Gitea: pilih Custom Events lalu centang hanya Workflow Job.')} />
    {/if}
  </section>
{/each}

<section>
  <div class="sec"><h2>{tr('Tambah koneksi')}</h2></div>
  <form class="stack" style="max-width: 680px" onsubmit={save}>
    <div class="field"><span>{tr('Platform')}</span><Select bind:value={form.kind} label={tr('Platform')} options={KINDS} /></div>
    <label class="field">{tr('Alamat server')}<input class="input" type="url" bind:value={form.base_url} required placeholder={form.kind === 'gitlab' ? 'https://gitlab.com' : 'https://git.contoh.com'} /></label>
    <p class="hint">{tr('Alamat ini harus bisa dijangkau dari server sky-runner dan dari dalam VM. VM memblokir jaringan privat kecuali diizinkan di host.')}</p>
    <label class="field">{form.kind === 'gitlab' ? tr('Grup atau pengguna') : tr('Organisasi atau pengguna')}<input class="input" bind:value={form.owner} required autocomplete="off" /></label>
    <PasswordInput label="Access token" bind:value={form.token} autocomplete="off" />
    <p class="hint">{@html form.kind === 'gitlab' ? trh('Scope: <code>api</code>. Pemilik token harus Maintainer atau Owner di project yang dipakai.') : trh('Izin: repository <code>read and write</code>, organization <code>read</code>, user <code>read</code>. Pemilik token harus admin di repo yang dipakai.')}</p>
    {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
    <div class="acts"><button class="btn main" disabled={busy}>{busy ? tr('Memeriksa token…') : tr('Hubungkan')}</button><span role="status">{ok}</span></div>
    <p class="hint">{tr('Untuk mengganti token, isi lagi server dan pemilik yang sama. Webhook tidak berubah.')}</p>
  </form>
</section>
