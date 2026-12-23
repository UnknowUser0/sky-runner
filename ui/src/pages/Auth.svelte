<script>
  import { post } from '../lib/api.js'
  import AuthFrame from '../lib/AuthFrame.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import Icon from '../lib/Icon.svelte'
  import { githubError } from '../lib/flash.js'
  import { passwordOk } from '../lib/password.js'
  import { tr, trh } from '../lib/i18n.js'
  let { mode, st, ondone } = $props()
  let email = $state('')
  let password = $state('')
  let confirm = $state('')
  let err = $state('')
  let busy = $state(false)
  const setup = $derived(mode === 'setup')

  async function submit(e) {
    e.preventDefault()
    err = ''
    if (setup && !passwordOk(password)) {
      err = tr('Password belum memenuhi semua syarat di bawah kolomnya.')
      return
    }
    if (setup && password !== confirm) {
      err = tr('Kedua password harus sama. Ketik ulang di kolom terakhir.')
      return
    }
    busy = true
    try {
      await post(setup ? '/setup' : '/login', { email, password })
      await ondone()
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

<AuthFrame version={st.version} title={setup ? tr('Buat akun admin pertama') : tr('Masuk')}
  text={setup ? tr('Akun ini memegang semua pengaturan. Pakai email yang Anda baca dan password yang tidak dipakai di tempat lain.') : st.open_signup && st.github_signin ? tr('Belum punya akun? Masuk dengan GitHub, akun Anda langsung dibuat.') : tr('Belum punya akun? Minta admin mengundang Anda.')}>
  {#if githubError}<p class="error" role="alert">{githubError}</p>{/if}
  {#if !setup && st.github_signin}<a class="btn main" href="/auth/github/start"><Icon name="github" />{tr('Masuk dengan GitHub')}</a><p class="or soft">{tr('atau dengan email')}</p>{/if}
  <form class="stack" onsubmit={submit}>
    <label class="field">{tr('Email')}<input class="input" type={setup ? 'email' : 'text'} bind:value={email} autocomplete="username" required maxlength="254" placeholder={tr('nama@contoh.com')} /></label>
    <PasswordInput label={tr('Password')} bind:value={password} autocomplete={setup ? 'new-password' : 'current-password'} rules={setup} />
    {#if setup}<PasswordInput label={tr('Ketik ulang password')} bind:value={confirm} autocomplete="new-password" />{/if}
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    <button class="btn" class:main={setup || !st.github_signin} disabled={busy}>{busy ? tr('Memproses…') : setup ? tr('Buat akun') : tr('Masuk')}</button>
  </form>
  {#if !setup}<p class="soft">{@html trh('Tanpa masuk, Anda tetap bisa melihat <a href="/">runner aktif</a>, <a href="/#/capacity">kapasitas</a>, dan <a href="/#/docs">dokumentasi</a>.')}</p>{/if}
</AuthFrame>

<style>
  .or { display: flex; align-items: center; gap: 14px; }
  .or::before, .or::after { content: ''; flex: 1; height: 1px; background: var(--line); }
</style>
