<script>
  import { post } from '../lib/api.js'
  import Logo from '../lib/Logo.svelte'
  let { mode, version, ondone } = $props()
  let username = $state('')
  let password = $state('')
  let confirm = $state('')
  let err = $state('')
  let busy = $state(false)
  const setup = $derived(mode === 'setup')

  async function submit(e) {
    e.preventDefault()
    err = ''
    if (setup && password !== confirm) {
      err = 'Kedua password harus sama. Ketik ulang di kolom terakhir.'
      return
    }
    busy = true
    try {
      await post(setup ? '/setup' : '/login', { username, password })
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
        ? 'Control plane ini masih kosong. Akun pertama memegang semua pengaturan, jadi pakai password yang panjang dan unik.'
        : 'Masuk dengan akun admin control plane ini.'}
    </p>
    <form onsubmit={submit}>
      <label class="field">Username
        <input class="input" bind:value={username} autocomplete="username" required minlength="3" maxlength="32" />
      </label>
      <label class="field">Password
        <input class="input" type="password" bind:value={password} autocomplete={setup ? 'new-password' : 'current-password'} required minlength={setup ? 10 : 1} />
        {#if setup}<span class="hint">Minimal 10 karakter.</span>{/if}
      </label>
      {#if setup}
        <label class="field">Ketik ulang password
          <input class="input" type="password" bind:value={confirm} autocomplete="new-password" required />
        </label>
      {/if}
      {#if err}<p class="error" role="alert">{err}</p>{/if}
      <button class="btn primary" disabled={busy}>{busy ? 'Memproses…' : setup ? 'Buat akun' : 'Masuk'}</button>
    </form>
    <p class="hint">sky-runner {version}</p>
  </section>
</main>

<style>
  main { min-height: 100%; display: grid; place-items: center; padding: 24px; }
  section { width: min(400px, 100%); display: grid; gap: 18px; }
  h1 { font-size: 30px; font-stretch: 112%; letter-spacing: -0.01em; }
  form { display: grid; gap: 16px; margin-top: 4px; }
  .btn { justify-content: center; min-height: 40px; }
</style>
