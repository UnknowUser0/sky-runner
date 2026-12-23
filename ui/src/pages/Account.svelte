<script>
  // Akun untuk kedua workspace. user: tampilan pengguna (tanpa versi dan petunjuk CLI).
  import { setWs } from '../lib/workspace.svelte.js'
  import { userName } from '../lib/format.js'
  import { tr, trh } from '../lib/i18n.js'
  import CliDevices from '../lib/CliDevices.svelte'
  let { st, onlogout, user = false } = $props()
  const u = $derived(st.user)
</script>

<section class="narrow">
  <div class="sec"><h2>{user ? tr('Identitas') : tr('Akun')}</h2></div>
  <dl class="defs">
    {#if userName(u) === u.email}<dt>{tr('Email')}</dt><dd>{u.email}</dd>{/if}
    {#if !user}<dt>{tr('Peran')}</dt><dd>{tr('Admin')}</dd>{/if}
    <dt>GitHub</dt>
    <dd>
      {#if u.github_login}@{u.github_login}. {#if st.github_link}<a href="/auth/github/start">{tr('Kaitkan ulang')}</a>{/if}
      {:else if st.github_link}{@html trh('Belum dikaitkan. <a href="/auth/github/start">Kaitkan GitHub</a>')}
      {:else if user}{tr('Belum dikaitkan. Admin belum mengaktifkan pengaitan GitHub.')}
      {:else}{@html trh('Belum dikaitkan. <a href="#/settings/github">Aktifkan pengaitan dulu</a>')}{/if}
    </dd>
    {#if !user}<dt>{tr('Versi')}</dt><dd>sky-runner {st.version}</dd>{/if}
  </dl>
</section>
<CliDevices />
<section class="narrow">
  <div class="sec"><h2>{tr('Sesi')}</h2></div>
  {#if !user}<p style="margin-bottom: 18px">{@html trh('Lupa password? Jalankan <code>sky users set-password {email}</code> di mesin control plane.', { email: u.email })}</p>{/if}
  <div class="acts">
    {#if user && u.role === 'admin'}<button class="btn" onclick={() => setWs('admin')}>{tr('Buka workspace admin')}</button>{/if}
    <button class="btn" onclick={onlogout}>{tr('Keluar')}</button>
  </div>
</section>
