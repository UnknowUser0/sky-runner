<script>
  import { post } from '../lib/api.js'
  import Logo from '../lib/Logo.svelte'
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

<main>
  <section>
    <Logo size={64} />
    <h1>{setup ? 'Buat akun admin pertama' : 'Masuk'}</h1>
    <p class="soft">
      {setup
        ? 'Control plane ini masih kosong. Akun pertama memegang semua pengaturan, jadi pakai email yang Anda baca dan password yang panjang dan unik.'
        : 'Masuk dengan email dan password akun Anda. Belum punya akun? Minta admin mengundang Anda.'}
    </p>
    <form onsubmit={submit}>
      <label class="field">Email
        <input class="input" type={setup ? 'email' : 'text'} bind:value={email} autocomplete="username" required maxlength="254" />
      </label>
      <label class="field">Password
        <PasswordInput bind:value={password} autocomplete={setup ? 'new-password' : 'current-password'} rules={setup} />
      </label>
      {#if setup}
        <label class="field">Ketik ulang password
          <PasswordInput bind:value={confirm} autocomplete="new-password" />
        </label>
      {/if}
      {#if err}<p class="error" role="alert">{err}</p>{/if}
      <button class="btn primary" disabled={busy}>{busy ? 'Memproses…' : setup ? 'Buat akun' : 'Masuk'}</button>
    </form>
    <p class="hint">sky-runner {version}</p>
  </section>
</main>

<style>
  main { min-height: 100vh; display: grid; place-items: center; padding: 24px; }
  section { width: min(400px, 100%); display: grid; gap: 18px; }
  h1 { font-size: 30px; font-stretch: 112%; letter-spacing: -0.01em; }
  form { display: grid; gap: 16px; margin-top: 4px; }
  .btn { justify-content: center; min-height: 40px; }
</style>
