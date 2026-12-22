<script>
  import { post } from '../lib/api.js'
  import AuthFrame from '../lib/AuthFrame.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import { passwordOk } from '../lib/password.js'
  let { mode, version, ondone } = $props()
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
      err = 'Password belum memenuhi semua syarat di bawah kolomnya.'
      return
    }
    if (setup && password !== confirm) {
      err = 'Kedua password harus sama. Ketik ulang di kolom terakhir.'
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

<AuthFrame {version} weather={setup ? 'dusk' : 'partly'} title={setup ? 'Buat akun admin pertama' : 'Masuk'}
  text={setup ? 'Akun ini memegang semua pengaturan. Pakai email yang Anda baca dan password yang tidak dipakai di tempat lain.' : 'Belum punya akun? Minta admin mengundang Anda.'}>
  <form class="stack" onsubmit={submit}>
    <label class="field">Email<input class="input" type={setup ? 'email' : 'text'} bind:value={email} autocomplete="username" required maxlength="254" placeholder="nama@contoh.com" /></label>
    <PasswordInput label="Password" bind:value={password} autocomplete={setup ? 'new-password' : 'current-password'} rules={setup} />
    {#if setup}<PasswordInput label="Ketik ulang password" bind:value={confirm} autocomplete="new-password" />{/if}
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    <button class="btn main" disabled={busy}>{busy ? 'Memproses…' : setup ? 'Buat akun' : 'Masuk'}</button>
  </form>
</AuthFrame>
