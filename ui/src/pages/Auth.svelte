<script>
  import { post } from '../lib/api.js'
  import AuthFrame from '../lib/AuthFrame.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import Icon from '../lib/Icon.svelte'
  import { linkError } from '../lib/flash.js'
  import { platformName, signins } from '../lib/platform.js'
  import { passwordOk } from '../lib/password.js'
  import { either, tr, trh } from '../lib/i18n.js'
  let { mode, st, ondone } = $props()
  let email = $state('')
  let password = $state('')
  let confirm = $state('')
  let err = $state('')
  let busy = $state(false)
  const setup = $derived(mode === 'setup')
  const via = $derived(setup ? [] : signins(st))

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
  text={setup ? tr('Akun ini memegang semua pengaturan. Pakai email yang Anda baca dan password yang tidak dipakai di tempat lain.') : st.open_signup && via.length ? tr('Belum punya akun? Masuk dengan {platforms}, akun Anda langsung dibuat.', { platforms: either(via.map(platformName)) }) : tr('Belum punya akun? Minta admin mengundang Anda.')}>
  {#if linkError}<p class="error" role="alert">{linkError}</p>{/if}
  {#if via.length}<div class="via">{#each via as p}<a class="btn main" href="/auth/{p}/start"><Icon name={p} />{tr('Masuk dengan {platform}', { platform: platformName(p) })}</a>{/each}</div><p class="or soft">{tr('atau dengan email')}</p>{/if}
  <form class="stack" onsubmit={submit}>
    <label class="field">{tr('Email')}<input class="input" type={setup ? 'email' : 'text'} bind:value={email} autocomplete="username" required maxlength="254" placeholder={tr('nama@contoh.com')} /></label>
    <PasswordInput label={tr('Password')} bind:value={password} autocomplete={setup ? 'new-password' : 'current-password'} rules={setup} />
    {#if setup}<PasswordInput label={tr('Ketik ulang password')} bind:value={confirm} autocomplete="new-password" />{/if}
    {#if err}<p class="error" role="alert">{err}</p>{/if}
    <button class="btn" class:main={!via.length} disabled={busy}>{busy ? tr('Memproses…') : setup ? tr('Buat akun') : tr('Masuk')}</button>
  </form>
  {#if !setup}<p class="soft">{@html trh('Tanpa masuk, Anda tetap bisa melihat <a href="/">runner aktif</a>, <a href="/#/capacity">kapasitas</a>, dan <a href="/#/docs">dokumentasi</a>.')}</p>{/if}
</AuthFrame>

<style>
  .via { display: grid; gap: 10px; }
  .or { display: flex; align-items: center; gap: 14px; }
  .or::before, .or::after { content: ''; flex: 1; height: 1px; background: var(--line); }
</style>
