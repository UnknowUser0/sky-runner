<script>
  import { post } from '../lib/api.js'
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
      err = 'Konfirmasi password tidak sama.'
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
  <form class="card" onsubmit={submit}>
    <div class="logo" aria-hidden="true"></div>
    <h1>{setup ? 'Buat akun super admin' : 'Masuk ke sky-runner'}</h1>
    <p class="muted">
      {setup
        ? 'Database masih kosong. Akun ini memegang seluruh control plane, jadi pakai password yang kuat.'
        : 'Masukkan akun admin control plane.'}
    </p>
    <label class="field">Username
      <input class="input" bind:value={username} autocomplete="username" required minlength="3" maxlength="32" />
    </label>
    <label class="field">Password
      <input class="input" type="password" bind:value={password} autocomplete={setup ? 'new-password' : 'current-password'} required minlength={setup ? 10 : 1} />
    </label>
    {#if setup}
      <label class="field">Ulangi password
        <input class="input" type="password" bind:value={confirm} autocomplete="new-password" required />
      </label>
      <p class="hint">Minimal 10 karakter.</p>
    {/if}
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    <button class="btn primary" disabled={busy}>{setup ? 'Buat akun dan lanjut' : 'Masuk'}</button>
    <p class="hint ver">sky-runner {version}</p>
  </form>
</main>

<style>
  main { min-height: 100%; display: grid; place-items: center; padding: 24px; }
  form { width: min(400px, 100%); padding: 28px; display: grid; gap: 14px; }
  .logo { width: 28px; height: 28px; border-radius: 50%; background: var(--primary); }
  h1 { font-size: 22px; font-weight: 400; }
  .btn { justify-content: center; padding: 8px 12px; }
  .ver { text-align: center; }
</style>
