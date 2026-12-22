<script>
  import { live } from '../lib/live.js'
  import { get, api, post } from '../lib/api.js'
  import { ago } from '../lib/format.js'
  import { passwordOk } from '../lib/password.js'
  import Modal from '../lib/Modal.svelte'
  import Head from '../lib/Head.svelte'
  import Status from '../lib/Status.svelte'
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
    (await confirmDialog({ title: 'Hapus akun?', message: `${u.email} tidak bisa masuk lagi. Tenant dan job-nya tidak ikut terhapus.`, action: 'Hapus akun', danger: true })) && act(() => api('DELETE', '/users/' + u.id))
  const revoke = (i) => act(() => api('DELETE', '/invites/' + i.id))
  const self = (u) => u.id === st.user?.id
</script>

{#snippet urow(u)}
  <div class="tr fold" style="--cols: minmax(240px, 1fr) 130px 230px">
    <span class="lead"><b>{u.email}{self(u) ? ' (Anda)' : ''}</b><small>{u.github_login ? `@${u.github_login}, ${u.tenants} akun atau organisasi` : 'GitHub belum dikaitkan'}, {u.last_login ? 'masuk ' + ago(u.last_login) : 'belum pernah masuk'}</small></span>
    {#if u.disabled}<Status kind="off" label="Nonaktif" />{:else}<Status kind="ok" label="Aktif" />{/if}
    {#if !self(u)}
      <span class="end full">
        <button class="btn text sm" onclick={() => toggle(u)} aria-label="{u.disabled ? 'Aktifkan' : 'Nonaktifkan'} {u.email}">{u.disabled ? 'Aktifkan' : 'Nonaktifkan'}</button>
        <button class="btn text sm danger" onclick={() => remove(u)} aria-label="Hapus {u.email}">Hapus</button>
      </span>
    {/if}
  </div>
{/snippet}

<div class="body">
  <Head title="Pengguna" sub="Admin mengelola semuanya. Pengguna hanya memilih repo miliknya sendiri.">
    <button class="btn" onclick={() => open('create')}>Buat akun</button><button class="btn main" onclick={() => open('invite')}>Undang lewat email</button>
  </Head>
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if invites.length}
    <section>
      <div class="sec"><h2>Undangan menunggu</h2></div>
      {#each invites as i (i.id)}
        <div class="tr fold" style="--cols: minmax(240px, 1fr) 130px 230px">
          <span class="lead"><b>{i.email}</b><small>Sebagai {i.role === 'admin' ? 'admin' : 'pengguna'}, berlaku sampai {new Date(i.expires_at).toLocaleDateString('id-ID', { day: 'numeric', month: 'long' })}</small></span>
          <Status kind="prep" label="Menunggu" />
          <span class="end full"><button class="btn text sm danger" onclick={() => revoke(i)} aria-label="Batalkan undangan {i.email}">Batalkan</button></span>
        </div>
      {/each}
    </section>
  {/if}
  {#if loaded}
    <section><div class="sec"><h2>Admin</h2></div>{#each admins as u (u.id)}{@render urow(u)}{/each}</section>
    <section>
      <div class="sec"><h2>Pengguna</h2></div>
      {#each people as u (u.id)}{@render urow(u)}{:else}<p class="soft">Belum ada pengguna. Undang lewat email, lalu mereka membuat password sendiri dan mengaitkan GitHub.</p>{/each}
    </section>
  {:else}<p class="soft">Memuat…</p>{/if}
</div>

{#if mode}
  <Modal title={mode === 'invite' ? 'Undang lewat email' : 'Buat akun'} onclose={() => (mode = '')}>
    {#if result}
      {#if result.sent}
        <p role="status">Undangan terkirim ke <b>{result.email}</b>. Tautannya berlaku 7 hari.</p>
      {:else}
        <p role="status">{result.error ?? 'SMTP belum diatur, jadi email tidak dikirim.'} Kirim tautan ini sendiri ke <b>{result.email}</b>. Berlaku 7 hari dan hanya bisa dipakai sekali.</p>
        <CopyField label="Tautan undangan" value={result.link} />
      {/if}
      <div class="acts end"><button class="btn main" onclick={() => (mode = '')}>Selesai</button></div>
    {:else}
      <form class="stack" onsubmit={submit}>
        <p>{mode === 'invite' ? 'Penerima mendapat tautan untuk membuat password sendiri. Tautan berlaku 7 hari.' : 'Akun langsung aktif. Bagikan password awalnya lewat jalur yang aman.'}</p>
        <label class="field">Email<input class="input" type="email" bind:value={f.email} required maxlength="254" autocomplete="off" /></label>
        <fieldset>
          <legend>Peran</legend>
          <label class="check"><input type="radio" bind:group={f.role} value="user" /><span>Pengguna<small>Memilih repo miliknya sendiri.</small></span></label>
          <label class="check"><input type="radio" bind:group={f.role} value="admin" /><span>Admin<small>Mengatur host, tenant, dan semua pengaturan.</small></span></label>
        </fieldset>
        {#if mode === 'create'}<PasswordInput label="Password awal" bind:value={f.password} autocomplete="new-password" rules />{/if}
        {#if ferr}<p class="error" role="alert">{ferr}</p>{/if}
        <div class="acts end"><button type="button" class="btn" onclick={() => (mode = '')}>Batal</button><button class="btn main" disabled={busy}>{busy ? 'Memproses…' : mode === 'invite' ? 'Kirim undangan' : 'Buat akun'}</button></div>
      </form>
    {/if}
  </Modal>
{/if}
