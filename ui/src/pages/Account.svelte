<script>
  import { theme, setTheme } from '../lib/theme.svelte.js'
  let { st, onlogout } = $props()
  const modes = [['auto', 'Ikuti sistem'], ['light', 'Terang'], ['dark', 'Gelap']]
</script>

<h2>Akun</h2>
<dl class="defs" style="margin-top:16px">
  <dt>Masuk sebagai</dt><dd>{st.user?.username}</dd>
  <dt>Versi</dt><dd>sky-runner {st.version}</dd>
</dl>

<h3>Tampilan</h3>
<div class="chips" role="group" aria-label="Tema" style="margin-top:10px">
  {#each modes as [k, label]}
    <button class="chip" aria-pressed={theme.mode === k} onclick={() => setTheme(k)}>{label}</button>
  {/each}
</div>
<p class="hint" style="margin-top:8px">Pilihan ini hanya berlaku di browser ini.</p>

<h3>Sesi</h3>
<p class="soft" style="margin:10px 0 14px">Keluar mencabut sesi di server. Lupa password? Reset lewat CLI di mesin control plane: <code>sky users set-password {st.user?.username}</code>.</p>
<button class="btn" onclick={onlogout}>Keluar</button>

<style>
  h2 { font-size: 22px; font-stretch: 108%; }
  h3 { font-size: 15px; margin-top: 36px; }
</style>
