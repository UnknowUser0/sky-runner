<script>
  import { theme, setTheme } from '../lib/theme.svelte.js'
  import { githubError } from '../lib/flash.js'
  let { st, onlogout } = $props()
  const modes = [['auto', 'Ikuti sistem'], ['light', 'Terang'], ['dark', 'Gelap']]
</script>

<h2>Akun</h2>
<dl class="defs" style="margin-top:16px">
  <dt>Masuk sebagai</dt><dd>{st.user?.email}</dd>
  <dt>GitHub</dt>
  <dd>
    {#if st.user?.github_login}@{st.user.github_login} <a href="/auth/github/start">Kaitkan ulang</a>
    {:else if st.github_link}Belum dikaitkan. <a href="/auth/github/start">Kaitkan GitHub</a>
    {:else}Belum dikaitkan. Isi Client ID dan secret di Pengaturan, GitHub App, supaya pengaitan tersedia.{/if}
  </dd>
  <dt>Versi</dt><dd>sky-runner {st.version}</dd>
</dl>
{#if githubError}<p class="error" role="alert" style="margin-top:10px">{githubError}</p>{/if}

<h3>Tampilan</h3>
<div class="chips" role="group" aria-label="Tema" style="margin-top:10px">
  {#each modes as [k, label]}
    <button class="chip" aria-pressed={theme.mode === k} onclick={() => setTheme(k)}>{label}</button>
  {/each}
</div>
<p class="hint" style="margin-top:8px">Pilihan ini hanya berlaku di browser ini.</p>

<h3>Sesi</h3>
<p class="soft" style="margin:10px 0 14px">Keluar mencabut sesi di server. Lupa password? Reset lewat CLI di mesin control plane: <code>sky users set-password {st.user?.email}</code>.</p>
<button class="btn" onclick={onlogout}>Keluar</button>

<style>
  h2 { font-size: 22px; font-stretch: 108%; }
  h3 { font-size: 15px; margin-top: 36px; }
</style>
