<script>
  import { post } from '../lib/api.js'
  import AuthFrame from '../lib/AuthFrame.svelte'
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
      location.replace('#/') // buang token dari alamat dan riwayat
      await ondone()
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
</script>

{#if bad}
  <AuthFrame {version} weather="storm" title="Undangan tidak berlaku" text={bad}><a class="btn main" href="#/">Ke halaman masuk</a></AuthFrame>
{:else}
  <AuthFrame {version} weather="sunny" title="Buat akun Anda" text={email ? `Anda diundang sebagai ${email}. Pilih password untuk menyelesaikannya.` : 'Memeriksa undangan…'}>
    {#if email}
      <form class="stack" onsubmit={submit}>
        <input class="sr" type="email" value={email} readonly autocomplete="username" tabindex="-1" aria-hidden="true" />
        <PasswordInput label="Password" bind:value={password} autocomplete="new-password" rules />
        <PasswordInput label="Ketik ulang password" bind:value={confirm} autocomplete="new-password" />
        {#if err}<p class="error" role="alert">{err}</p>{/if}
        <button class="btn main" disabled={busy}>{busy ? 'Memproses…' : 'Buat akun dan masuk'}</button>
      </form>
    {/if}
  </AuthFrame>
{/if}
