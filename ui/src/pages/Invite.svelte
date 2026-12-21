<script>
  import { post } from '../lib/api.js'
  import Logo from '../lib/Logo.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import { passwordOk } from '../lib/password.js'
  let { token, version, ondone } = $props()
  let email = $state('')
  let bad = $state('')
  let password = $state('')
  let confirm = $state('')
  let err = $state('')
  let busy = $state(false)

  post('/invite/lookup', { token }).then((r) => (email = r.email), (e) => (bad = e.message))

  async function submit(e) {
    e.preventDefault()
    err = ''
    if (!passwordOk(password)) return (err = 'Password belum memenuhi semua syarat di bawah kolomnya.')
    if (password !== confirm) return (err = 'Kedua password harus sama. Ketik ulang di kolom terakhir.')
    busy = true
    try {
      await post('/invite/accept', { token, password })
      history.replaceState(null, '', location.pathname) // buang token dari alamat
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
    {#if bad}
      <h1>Undangan tidak berlaku</h1>
      <p class="error" role="alert">{bad}</p>
    {:else}
      <h1>Buat akun Anda</h1>
      <p class="soft">{email ? `Anda diundang sebagai ${email}. Pilih password untuk menyelesaikan akun.` : 'Memeriksa undangan…'}</p>
      {#if email}
        <form onsubmit={submit}>
          <label class="field">Email<input class="input" value={email} readonly autocomplete="username" /></label>
          <label class="field">Password<PasswordInput bind:value={password} autocomplete="new-password" rules /></label>
          <label class="field">Ketik ulang password<PasswordInput bind:value={confirm} autocomplete="new-password" /></label>
          {#if err}<p class="error" role="alert">{err}</p>{/if}
          <button class="btn primary" disabled={busy}>{busy ? 'Memproses…' : 'Buat akun dan masuk'}</button>
        </form>
      {/if}
    {/if}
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
