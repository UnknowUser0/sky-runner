<script>
  // Akun untuk kedua workspace. user: tampilan pengguna (tanpa versi dan petunjuk CLI).
  import { theme, setTheme } from '../lib/theme.svelte.js'
  import { setWs } from '../lib/workspace.svelte.js'
  let { st, onlogout, user = false } = $props()
  const u = $derived(st.user)
</script>

<section class="narrow">
  <div class="sec"><h2>{user ? 'Identitas' : 'Akun'}</h2></div>
  <dl class="defs">
    <dt>Email</dt><dd>{u.email}</dd>
    {#if !user}<dt>Peran</dt><dd>Admin</dd>{/if}
    <dt>GitHub</dt>
    <dd>
      {#if u.github_login}@{u.github_login}. {#if st.github_link}<a href="/auth/github/start">Kaitkan ulang</a>{/if}
      {:else if st.github_link}Belum dikaitkan. <a href="/auth/github/start">Kaitkan GitHub</a>
      {:else if user}Belum dikaitkan. Admin belum mengaktifkan pengaitan GitHub.
      {:else}Belum dikaitkan. <a href="#/settings/github">Aktifkan pengaitan dulu</a>{/if}
    </dd>
    {#if !user}<dt>Versi</dt><dd>sky-runner {st.version}</dd>{/if}
  </dl>
</section>
<section>
  <div class="sec"><h2>Tampilan</h2></div>
  <div class="chips" role="group" aria-label="Tema">
    {#each [['light', 'Siang'], ['dark', 'Malam'], ['auto', 'Ikuti perangkat']] as [k, label]}<button class="chip" aria-pressed={theme.mode === k} onclick={() => setTheme(k)}>{label}</button>{/each}
  </div>
  <p class="soft" style="margin-top: 12px">Hanya berlaku di browser ini.</p>
</section>
<section class="narrow">
  <div class="sec"><h2>Sesi</h2></div>
  {#if !user}<p style="margin-bottom: 18px">Lupa password? Jalankan <code>sky users set-password {u.email}</code> di mesin control plane.</p>{/if}
  <div class="acts">
    {#if user && u.role === 'admin'}<button class="btn" onclick={() => setWs('admin')}>Buka workspace admin</button>{/if}
    <button class="btn" onclick={onlogout}>Keluar</button>
  </div>
</section>
