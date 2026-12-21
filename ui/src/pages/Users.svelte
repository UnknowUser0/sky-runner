<script>
  import { live } from '../lib/live.js'
  import { get, api, post } from '../lib/api.js'
  import { ago } from '../lib/format.js'
  import { passwordOk } from '../lib/password.js'
  import Modal from '../lib/Modal.svelte'
  import Select from '../lib/Select.svelte'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import CopyField from '../lib/CopyField.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'

  let { st } = $props()
  let users = $state([])
  let invites = $state([])
  let loaded = $state(false)
  let err = $state('')
  let mode = $state('') // '' | 'invite' | 'create'
  let f = $state({ email: '', role: 'user', password: '' })
  let ferr = $state('')
  let busy = $state(false)
  let result = $state(null) // hasil undangan

  async function load() {
    try {
      ;[users, invites] = await Promise.all([get('/users'), get('/invites')])
      err = ''
    } catch (e) {
      err = e.message
    }
    loaded = true
  }
  $effect(() => {
    load()
    return live(['users'], load, 60000)
  })

  const admins = $derived(users.filter((u) => u.role === 'admin'))
  const people = $derived(users.filter((u) => u.role !== 'admin'))

  function open(m) {
    mode = m
    f = { email: '', role: 'user', password: '' }
    ferr = ''
    result = null
  }
  async function submit(e) {
    e.preventDefault()
    ferr = ''
    if (mode === 'create' && !passwordOk(f.password)) return (ferr = 'Password belum memenuhi semua syarat di bawah kolomnya.')
    busy = true
    try {
      if (mode === 'invite') {
        result = await post('/users/invite', { email: f.email, role: f.role })
      } else {
        await post('/users', f)
        mode = ''
      }
      await load()
    } catch (x) {
      ferr = x.message
    } finally {
      busy = false
    }
  }
  async function act(fn) {
    err = ''
    try {
      await fn()
      await load()
    } catch (x) {
      err = x.message
    }
  }
  const toggle = (u) => act(() => api('PATCH', '/users/' + u.id, { disabled: !u.disabled }))
  const remove = async (u) =>
    (await confirmDialog({ title: 'Hapus akun?', message: `${u.email} tidak bisa masuk lagi. Tenant dan job-nya tidak ikut terhapus.`, action: 'Hapus', danger: true })) && act(() => api('DELETE', '/users/' + u.id))
  const revoke = (i) => act(() => api('DELETE', '/invites/' + i.id))
  const self = (u) => u.id === st.user?.id
</script>

{#snippet urow(u)}
  <div class="row urow">
    <span class="who">{#if u.avatar}<img src={u.avatar} alt="" width="28" height="28" />{/if}<span><b>{u.email}</b>{#if self(u)}<span class="soft"> (Anda)</span>{/if}
      <small class="soft">{u.github_login ? '@' + u.github_login + ' · ' + u.tenants + ' akun/organisasi' : 'GitHub belum dikaitkan'} · masuk {u.last_login ? ago(u.last_login) : 'belum tercatat'}</small></span></span>
    <span class="soft">{u.disabled ? 'nonaktif' : 'aktif'}</span>
    <span class="act">
      {#if !self(u)}
        <button class="btn quiet" onclick={() => toggle(u)}>{u.disabled ? 'Aktifkan' : 'Nonaktifkan'}</button>
        <button class="btn quiet danger" onclick={() => remove(u)}>Hapus</button>
      {/if}
    </span>
  </div>
{/snippet}

<div class="page">
  <div class="pagehead">
    <div><h1>Pengguna</h1><p class="soft">Admin mengelola control plane ini. Pengguna masuk dengan email, lalu mengaitkan akun GitHub untuk memilih repo yang boleh memakai runner.</p></div>
    <span class="head-act"><button class="btn" onclick={() => open('create')}>Buat akun</button><button class="btn primary" onclick={() => open('invite')}>Undang lewat email</button></span>
  </div>
  {#if err}<p class="error" role="alert">{err}</p>{/if}

  {#if invites.length}
    <section>
      <h2>Undangan menunggu</h2>
      <div class="rows">
        {#each invites as i (i.id)}
          <div class="row urow">
            <span><b>{i.email}</b><small class="soft">sebagai {i.role === 'admin' ? 'admin' : 'pengguna'} · berlaku sampai {new Date(i.expires_at).toLocaleDateString('id-ID')}</small></span>
            <span class="soft">menunggu</span>
            <span class="act"><button class="btn quiet danger" onclick={() => revoke(i)}>Batalkan</button></span>
          </div>
        {/each}
      </div>
    </section>
  {/if}

  <section>
    <h2>Admin</h2>
    <div class="rows">{#each admins as u (u.id)}{@render urow(u)}{/each}</div>
  </section>

  <section>
    <h2>Pengguna</h2>
    {#if loaded && people.length === 0}
      <p class="empty">Belum ada pengguna. Undang lewat email: mereka membuat password sendiri dari tautan di email, lalu mengaitkan GitHub.</p>
    {:else}
      <div class="rows">{#each people as u (u.id)}{@render urow(u)}{/each}</div>
    {/if}
  </section>
</div>

{#if mode}
  <Modal title={mode === 'invite' ? 'Undang lewat email' : 'Buat akun'} onclose={() => (mode = '')}>
    {#if result}
      <div class="form">
        {#if result.sent}
          <p role="status">Undangan terkirim ke <b>{result.email}</b>. Tautan di email berlaku 7 hari.</p>
        {:else}
          <p>{result.error ?? 'SMTP belum diatur, jadi email tidak dikirim.'} Kirim tautan ini sendiri ke <b>{result.email}</b>; berlaku 7 hari dan hanya bisa dipakai sekali.</p>
          <CopyField label="Tautan undangan" value={result.link} />
        {/if}
        <button class="btn" onclick={() => (mode = '')} style="justify-self:start">Selesai</button>
      </div>
    {:else}
      <form onsubmit={submit} class="form">
        <p class="soft">{mode === 'invite' ? 'Penerima mendapat email berisi tombol untuk membuat akun. Mereka hanya perlu memilih password.' : 'Akun langsung aktif. Bagikan password awalnya lewat jalur yang aman.'}</p>
        <label class="field">Email<input class="input" type="email" bind:value={f.email} required maxlength="254" autocomplete="off" /></label>
        <label class="field">Peran
          <Select bind:value={f.role} label="Peran" options={[{ value: 'user', label: 'Pengguna (memilih repo sendiri)' }, { value: 'admin', label: 'Admin (semua pengaturan)' }]} />
        </label>
        {#if mode === 'create'}
          <label class="field">Password awal<PasswordInput bind:value={f.password} autocomplete="new-password" rules /></label>
        {/if}
        {#if ferr}<p class="error" role="alert">{ferr}</p>{/if}
        <button class="btn primary" disabled={busy} style="justify-self:start">{busy ? 'Memproses…' : mode === 'invite' ? 'Kirim undangan' : 'Buat akun'}</button>
      </form>
    {/if}
  </Modal>
{/if}

<style>
  section { margin-bottom: 40px; }
  h2 { font-size: 17px; font-stretch: 108%; margin-bottom: 10px; }
  .urow { grid-template-columns: 1fr 90px auto; }
  small { display: block; font-size: 13px; }
  .act { display: flex; gap: 2px; justify-content: flex-end; min-width: 170px; }
  .who { display: flex; align-items: center; gap: 12px; }
  .who img { border-radius: 50%; border: 1px solid var(--rule-strong); }
  .head-act { display: flex; gap: 8px; flex-wrap: wrap; }
  .form { display: grid; gap: 16px; }
  @media (max-width: 720px) { .urow { grid-template-columns: 1fr auto; } .act { grid-column: 1 / -1; justify-content: flex-start; } }
</style>
