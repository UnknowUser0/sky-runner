<script>
  // Akun untuk kedua workspace. user: tampilan pengguna (tanpa versi dan petunjuk CLI).
  import { api } from '../lib/api.js'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import { linkable, logins, platformName } from '../lib/platform.js'
  import { setWs } from '../lib/workspace.svelte.js'
  import { userName } from '../lib/format.js'
  import { tr, trh } from '../lib/i18n.js'
  import CliDevices from '../lib/CliDevices.svelte'
  import Icon from '../lib/Icon.svelte'
  let { st, onlogout, reload, user = false } = $props()
  const u = $derived(st.user)
  const mine = $derived(logins(u))
  const shown = $derived(['github', 'gitlab', 'gitea'].filter((p) => mine[p] || linkable(st).includes(p)))
  let err = $state('')

  async function unlink(p) {
    const name = platformName(p)
    if (!(await confirmDialog({ title: tr('Putuskan {name}?', { name }), message: tr('Semua repo {name} Anda berhenti memakai runner dan webhook-nya dihapus. Riwayat job tetap ada.', { name }), action: tr('Putuskan'), danger: true }))) return
    err = ''
    try {
      await api('DELETE', '/me/logins/' + p)
      await reload()
    } catch (x) {
      err = x.message
    }
  }
</script>

<div class="cols" style="--min: 420px">
  <section>
    <div class="sec"><h2>{user ? tr('Identitas') : tr('Akun')}</h2></div>
    <dl class="defs">
      {#if userName(u) === u.email}<dt>{tr('Email')}</dt><dd>{u.email}</dd>{/if}
      {#if !user}<dt>{tr('Peran')}</dt><dd>{tr('Admin')}</dd>{/if}
      {#if !user}<dt>{tr('Versi')}</dt><dd>sky-runner {st.version}</dd>{/if}
    </dl>
    {#if !user}<p style="margin: 18px 0 0">{@html trh('Lupa password? Jalankan <code>sky users set-password {email}</code> di mesin control plane.', { email: u.email })}</p>{/if}
    <div class="acts" style="margin-top: 18px">
      {#if user && u.role === 'admin'}<button class="btn" onclick={() => setWs('admin')}>{tr('Buka workspace admin')}</button>{/if}
      <button class="btn" onclick={onlogout}>{tr('Keluar')}</button>
    </div>
  </section>
  <section>
    <div class="sec"><h2>{tr('Akun terkait')}</h2></div>
    <p class="soft">{user ? tr('Kaitkan sampai tiga platform ke satu akun, lalu masuk lewat yang mana saja.') : tr('Repo dari akun yang dikaitkan bisa memakai runner. Admin yang punya password tetap masuk dengan password itu.')}</p>
    {#each shown as p (p)}
      <div class="tr" style="--cols: 24px minmax(0, 1fr) auto">
        <Icon name={p} size={24} />
        <span><b>{platformName(p)}</b><small>{mine[p] ? '@' + mine[p] : tr('Belum dikaitkan')}</small></span>
        <span class="end">
          {#if linkable(st).includes(p)}<a class="btn sm" class:text={mine[p]} href="/auth/{p}/start" aria-label={mine[p] ? tr('Kaitkan ulang {name}', { name: platformName(p) }) : tr('Kaitkan {name}', { name: platformName(p) })}>{mine[p] ? tr('Kaitkan ulang') : tr('Kaitkan')}</a>{/if}
          {#if mine[p] && p !== 'github'}<button class="btn text sm danger" onclick={() => unlink(p)} aria-label={tr('Putuskan {name}', { name: platformName(p) })}>{tr('Putuskan')}</button>{/if}
        </span>
      </div>
    {:else}<p style="margin-top: 14px">{#if user}{tr('Admin belum menghubungkan satu platform pun.')}{:else}{@html trh('Belum ada platform yang bisa dikaitkan. <a href="#/settings/apps">Hubungkan dulu</a>')}{/if}</p>{/each}
    {#if err}<p class="error" role="alert">{err}</p>{/if}
  </section>
</div>
<CliDevices />
