<script>
  import { post } from '../lib/api.js'
  import AuthFrame from '../lib/AuthFrame.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import { passwordOk } from '../lib/password.js'
  import { tr } from '../lib/i18n.js'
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
    if (!passwordOk(password)) return (err = tr('Password belum memenuhi semua syarat di bawah kolomnya.'))
    if (password !== confirm) return (err = tr('Kedua password harus sama. Ketik ulang di kolom terakhir.'))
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
  <AuthFrame {version} title={tr('Undangan tidak berlaku')} text={bad}><a class="btn main" href="#/">{tr('Ke halaman masuk')}</a></AuthFrame>
{:else}
  <AuthFrame {version} title={tr('Buat akun Anda')} text={email ? tr('Anda diundang sebagai {email}. Pilih password untuk menyelesaikannya.', { email }) : tr('Memeriksa undangan…')}>
    {#if email}
      <form class="stack" onsubmit={submit}>
        <input class="sr" type="email" value={email} readonly autocomplete="username" tabindex="-1" aria-hidden="true" />
        <PasswordInput label={tr('Password')} bind:value={password} autocomplete="new-password" rules />
        <PasswordInput label={tr('Ketik ulang password')} bind:value={confirm} autocomplete="new-password" />
        {#if err}<p class="error" role="alert">{err}</p>{/if}
        <button class="btn main" disabled={busy}>{busy ? tr('Memproses…') : tr('Buat akun dan masuk')}</button>
      </form>
    {/if}
  </AuthFrame>
{/if}
