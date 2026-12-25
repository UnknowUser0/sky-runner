<script>
  import { api, post } from '../lib/api.js'
  import { ago, userName } from '../lib/format.js'
  import { passwordOk } from '../lib/password.js'
  import { pageNo, paged, qs } from '../lib/paged.svelte.js'
  import { href, replaceQuery, route } from '../lib/router.svelte.js'
  import Modal from '../lib/Modal.svelte'
  import Head from '../lib/Head.svelte'
  import Pager from '../lib/Pager.svelte'
  import Search from '../lib/Search.svelte'
  import Status from '../lib/Status.svelte'
  import { confirmDialog } from '../lib/confirm.svelte.js'
  import CopyField from '../lib/CopyField.svelte'
  import PasswordInput from '../lib/PasswordInput.svelte'
  import { either, date, lang, tr, trh, trs } from '../lib/i18n.js'
  import { linkable, logins, platformName } from '../lib/platform.js'

  let { st, reload } = $props()
  let err = $state('')
  let mode = $state('') // '' | 'invite' | 'create'
  let f = $state({ email: '', role: 'user', password: '' })
  let ferr = $state('')
  let busy = $state(false)
  let result = $state(null) // hasil undangan

  // Tiga daftar, masing-masing dengan halamannya sendiri di alamat; pencarian berlaku untuk ketiganya.
  const q = $derived(route.q.q ?? '')
  const admins = paged(() => '/users' + qs({ role: 'admin', q, page: pageNo('admin') }), ['users'], 60000)
  const people = paged(() => '/users' + qs({ role: 'user', q, page: pageNo('user') }), ['users'], 60000)
  const invites = paged(() => '/invites' + qs({ q, page: pageNo('invite') }), ['users'], 60000)
  const load = () => Promise.all([admins, people, invites].map((l) => l.reload()))
  const failed = $derived(err || admins.err || people.err || invites.err)
  const link = (key) => (page) => href('/users', { ...route.q, [key]: page })

  function open(m) {
    mode = m
    f = { email: '', role: 'user', password: '' }
    ferr = ''
    result = null
  }
  async function submit(e) {
    e.preventDefault()
    ferr = ''
    if (mode === 'create' && !passwordOk(f.password)) return (ferr = tr('Password belum memenuhi semua syarat di bawah kolomnya.'))
    busy = true
    try {
      if (mode === 'invite') {
        result = await post('/users/invite', { email: f.email, role: f.role, lang })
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
    (await confirmDialog({ title: tr('Hapus akun?'), message: tr('{name} tidak bisa masuk lagi. Tenant dan job-nya tidak ikut terhapus.', { name: userName(u) }), action: tr('Hapus akun'), danger: true })) && act(() => api('DELETE', '/users/' + u.id))
  // Naik jadi admin hanya untuk akun aktif yang pernah masuk; server tetap memeriksa ulang.
  const promotable = (u) => u.role === 'user' && !u.disabled && u.last_login
  const setRole = async (u, role) => {
    const name = userName(u)
    const ok = await confirmDialog(role === 'admin'
      ? { title: tr('Jadikan {name} admin?', { name }), message: tr('{name} bisa mengatur host, tenant, pengguna, dan semua pengaturan.', { name }) + (u.has_password ? '' : ' ' + tr('Akun ini masuk tanpa password, jadi siapa pun yang menguasai {accounts} juga menguasai konsol ini.', { accounts: accounts(u) })), action: tr('Jadikan admin') }
      : { title: tr('Jadikan {name} pengguna?', { name }), message: tr('Sesi admin {name} langsung berakhir. Setelah itu ia hanya bisa memilih repo miliknya sendiri.', { name }), action: tr('Jadikan pengguna') })
    if (ok) act(() => api('PATCH', '/users/' + u.id, { role }))
  }
  const via = $derived(linkable(st))
  const accounts = (u) => Object.entries(logins(u)).map(([p, name]) => `${platformName(p)} @${name}`).join(', ')
  const revoke = (i) => act(() => api('DELETE', '/invites/' + i.id))
  async function signup(e) {
    const el = e.currentTarget, open = el.checked
    el.checked = !open // berubah setelah server menyetujui
    if (open && !(await confirmDialog({ title: tr('Buka pendaftaran untuk siapa saja?'), message: tr('Semua orang yang punya akun {platforms} bisa mendaftar sendiri dan menjalankan job di host Anda. Batas di halaman Limit tetap berlaku untuk mereka.', { platforms: either(via.map(platformName)) }), action: tr('Buka pendaftaran') }))) return
    act(async () => {
      await api('PUT', '/signup', { open })
      await reload()
    })
  }
  const until = (i) => date(i.expires_at, { day: 'numeric', month: 'long' })
  const self = (u) => u.id === st.user?.id
</script>

{#snippet urow(u)}
  <div class="tr fold" style="--cols: minmax(240px, 1fr) 130px 340px">
    <span class="lead"><b>{self(u) ? tr('{name} (Anda)', { name: userName(u) }) : userName(u)}</b><small>{#if u.super_admin}{tr('Super admin')},{' '}{/if}{#if !u.has_password}{tr('tanpa password')},{' '}{/if}{accounts(u) || tr('belum mengaitkan akun')}, {u.last_login ? tr('masuk {last_login}', { last_login: ago(u.last_login) }) : tr('belum pernah masuk')}</small></span>
    {#if u.disabled}<Status kind="off" label={tr('Nonaktif')} />{:else}<Status kind="ok" label={tr('Aktif')} />{/if}
    {#if u.super_admin && !self(u)}
      <span class="end full soft">{tr('Tidak bisa diubah admin lain')}</span>
    {:else if !self(u)}
      <span class="end full">
        {#if u.role === 'admin'}<button class="btn text sm" onclick={() => setRole(u, 'user')} aria-label={tr('Jadikan {name} pengguna', { name: userName(u) })}>{tr('Jadikan pengguna')}</button>
        {:else if promotable(u)}<button class="btn text sm" onclick={() => setRole(u, 'admin')} aria-label={tr('Jadikan {name} admin', { name: userName(u) })}>{tr('Jadikan admin')}</button>{/if}
        <button class="btn text sm" onclick={() => toggle(u)} aria-label={u.disabled ? tr('Aktifkan {name}', { name: userName(u) }) : tr('Nonaktifkan {name}', { name: userName(u) })}>{u.disabled ? tr('Aktifkan') : tr('Nonaktifkan')}</button>
        <button class="btn text sm danger" onclick={() => remove(u)} aria-label={tr('Hapus {name}', { name: userName(u) })}>{tr('Hapus')}</button>
      </span>
    {/if}
  </div>
{/snippet}

<div class="body">
  <Head title={tr('Pengguna')} sub={tr('Admin mengelola semuanya. Pengguna hanya memilih repo miliknya sendiri.')}>
    <button class="btn" onclick={() => open('create')}>{tr('Buat akun')}</button><button class="btn main" onclick={() => open('invite')}>{tr('Undang lewat email')}</button>
  </Head>
  {#if failed}<p class="error" role="alert">{failed}</p>{/if}
  <section class="narrow">
    <div class="sec"><h2>{tr('Pendaftaran')}</h2></div>
    <label class="check"><input type="checkbox" role="switch" checked={st.open_signup} disabled={!via.length && !st.open_signup} onchange={signup} /><span>{tr('Siapa saja boleh mendaftar sendiri')}<small>{st.open_signup && via.length ? tr('Terbuka. Orang yang masuk dengan {platforms} langsung mendapat akun pengguna.', { platforms: either(via.map(platformName)) }) : tr('Tertutup. Akun baru hanya lewat undangan atau dibuat admin.')}</small></span></label>
    {#if !via.length}<p class="hint">{@html trh('Belum ada cara mendaftar. <a href="#/settings/apps">Hubungkan GitHub, GitLab, atau Gitea</a> lebih dulu.')}</p>{/if}
  </section>
  <Search value={q} label={tr('Cari email atau nama akun')} onsearch={(q) => replaceQuery({ q, admin: '', user: '', invite: '' })} />
  {#if invites.d?.total}
    <section>
      <div class="sec"><h2>{tr('Undangan menunggu')}</h2></div>
      {#each invites.d.items as i (i.id)}
        <div class="tr fold" style="--cols: minmax(240px, 1fr) 130px 230px">
          <span class="lead"><b>{i.email}</b><small>{i.role === 'admin' ? tr('Sebagai admin, berlaku sampai {date}', { date: until(i) }) : tr('Sebagai pengguna, berlaku sampai {date}', { date: until(i) })}</small></span>
          <Status kind="prep" label={tr('Menunggu')} />
          <span class="end full"><button class="btn text sm danger" onclick={() => revoke(i)} aria-label={tr('Batalkan undangan {email}', { email: i.email })}>{tr('Batalkan')}</button></span>
        </div>
      {/each}
      <Pager d={invites.d} label={tr('Halaman undangan')} link={link('invite')} />
    </section>
  {/if}
  {#if admins.d && people.d}
    <section><div class="sec"><h2>{tr('Admin')}</h2></div>{#each admins.d.items as u (u.id)}{@render urow(u)}{:else}<p class="soft">{tr('Tidak ada yang cocok dengan “{q}”.', { q })}</p>{/each}<Pager d={admins.d} label={tr('Halaman daftar admin')} link={link('admin')} /></section>
    <section>
      <div class="sec"><h2>{tr('Pengguna')}</h2></div>
      {#each people.d.items as u (u.id)}{@render urow(u)}{:else}<p class="soft">{q ? tr('Tidak ada yang cocok dengan “{q}”.', { q }) : tr('Belum ada pengguna. Undang lewat email, lalu mereka membuat password sendiri dan mengaitkan GitHub.')}</p>{/each}
      <Pager d={people.d} label={tr('Halaman daftar pengguna')} link={link('user')} />
    </section>
  {:else if !failed}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>

{#if mode}
  <Modal title={mode === 'invite' ? tr('Undang lewat email') : tr('Buat akun')} onclose={() => (mode = '')}>
    {#if result}
      {#if result.sent}
        <p role="status">{@html trh('Undangan terkirim ke <b>{email}</b>. Tautannya berlaku 7 hari.', { email: result.email })}</p>
      {:else}
        <p role="status">{result.error ? trs(result.error) : tr('SMTP belum diatur, jadi email tidak dikirim.')}</p>
        <p>{@html trh('Kirim tautan ini sendiri ke <b>{email}</b>. Berlaku 7 hari dan hanya bisa dipakai sekali.', { email: result.email })}</p>
        <CopyField label={tr('Tautan undangan')} value={result.link} />
      {/if}
      <div class="acts end"><button class="btn main" onclick={() => (mode = '')}>{tr('Selesai')}</button></div>
    {:else}
      <form class="stack" onsubmit={submit}>
        <p>{mode === 'invite' ? tr('Penerima mendapat tautan untuk membuat password sendiri. Tautan berlaku 7 hari.') : tr('Akun langsung aktif. Bagikan password awalnya lewat jalur yang aman.')}</p>
        <label class="field">{tr('Email')}<input class="input" type="email" bind:value={f.email} required maxlength="254" autocomplete="off" /></label>
        <fieldset>
          <legend>{tr('Peran')}</legend>
          <label class="check"><input type="radio" bind:group={f.role} value="user" /><span>{tr('Pengguna')}<small>{tr('Memilih repo miliknya sendiri.')}</small></span></label>
          <label class="check"><input type="radio" bind:group={f.role} value="admin" /><span>{tr('Admin')}<small>{tr('Mengatur host, tenant, dan semua pengaturan.')}</small></span></label>
        </fieldset>
        {#if mode === 'create'}<PasswordInput label={tr('Password awal')} bind:value={f.password} autocomplete="new-password" rules />{/if}
        {#if ferr}<p class="error" role="alert">{ferr}</p>{/if}
        <div class="acts end"><button type="button" class="btn" onclick={() => (mode = '')}>{tr('Batal')}</button><button class="btn main" disabled={busy}>{busy ? tr('Memproses…') : mode === 'invite' ? tr('Kirim undangan') : tr('Buat akun')}</button></div>
      </form>
    {/if}
  </Modal>
{/if}
