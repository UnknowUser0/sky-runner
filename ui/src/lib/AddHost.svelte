<script>
  // Tambah host: beri nama, lalu tampilkan perintah sekali pakai dan tunggu mesinnya terhubung.
  import { get, post } from './api.js'
  import { go } from './router.svelte.js'
  import Modal from './Modal.svelte'
  import CopyBtn from './CopyBtn.svelte'
  import Icon from './Icon.svelte'
  import { tr } from './i18n.js'
  let { onclose, onadded } = $props()

  let name = $state('')
  let err = $state('')
  let busy = $state(false)
  let add = $state(null) // { id, command, register, state, until }
  let mode = $state('install') // 'install' mesin baru, 'register' mesin yang sudah punya sky-agent
  let now = $state(Date.now())
  const over = (s) => ['online', 'expired', 'revoked'].includes(s)

  async function create(e) {
    e.preventDefault()
    err = ''
    busy = true
    try {
      const r = await post('/hosts', { name: name.trim() })
      add = { id: r.id, command: r.command, register: r.register_command, state: 'waiting', until: Date.now() + (r.expires_in ?? 3600) * 1000 }
    } catch (x) {
      err = x.message
    } finally {
      busy = false
    }
  }
  const id = $derived(add?.id)
  $effect(() => {
    if (!id) return
    const clock = setInterval(() => (now = Date.now()), 1000)
    const poll = setInterval(async () => {
      if (over(add.state)) return
      try {
        const s = await get('/hosts/join/' + id)
        add.state = s.state
        if (s.state === 'online') (add.host = s.host_id, onadded())
      } catch {}
    }, 3000)
    return () => (clearInterval(clock), clearInterval(poll))
  })
  const cmd = $derived(mode === 'register' ? add?.register : add?.command)
  const left = $derived(Math.max(0, Math.ceil(((add?.until ?? 0) - now) / 60000)))
  // Langkah yang sudah lewat: perintah dijalankan (registered), lalu host online.
  const step = $derived(add?.state === 'online' ? 4 : add?.state === 'registered' ? 3 : 2)
  const text = $derived({
    waiting: ['warn', tr('Menunggu mesin terhubung.'), tr('Perintah berlaku {left} menit lagi. Biarkan jendela ini terbuka.', { left })],
    registered: ['warn', tr('Mesin terdaftar.'), tr('Menunggu kabar pertama dari agent.')],
    online: ['', tr('Host online.'), tr('Tinggal pilih image yang boleh dijalankan di mesin ini. Agent mengunduhnya setelah dipilih.')],
    expired: ['bad', tr('Perintah kedaluwarsa.'), tr('Tutup jendela ini, lalu tambahkan host lagi.')],
    revoked: ['bad', tr('Host dicabut.'), tr('Tambahkan host lagi untuk mendapat perintah baru.')],
  }[add?.state] ?? ['', add?.state, ''])
</script>

{#if !add}
  <Modal title={tr('Tambah host')} {onclose}>
    <form class="stack" onsubmit={create}>
      <label class="field">{tr('Nama host')}
        <input class="input mono" bind:value={name} required maxlength="63" pattern="[a-z0-9][a-z0-9._\-]*" placeholder="kvm-sg-01" autocomplete="off" />
        <span class="hint">{tr('Nama ini yang tampil di konsol. Pakai huruf kecil, angka, titik, minus, atau garis bawah.')}</span>
      </label>
      {#if err}<p class="error" role="alert">{err}</p>{/if}
      <div class="acts end"><button type="button" class="btn" onclick={onclose}>{tr('Batal')}</button><button class="btn main" disabled={busy}>{busy ? tr('Membuat…') : tr('Buat perintah')}</button></div>
    </form>
  </Modal>
{:else}
  <Modal title={tr('Pasang {name}', { name: name.trim() })} {onclose} width={680}>
    <div class="chips" role="group" aria-label={tr('Cara pemasangan')}>
      <button class="chip" aria-pressed={mode === 'install'} onclick={() => (mode = 'install')}>{tr('Mesin baru')}</button>
      <button class="chip" aria-pressed={mode === 'register'} onclick={() => (mode = 'register')}>{tr('Sudah ada sky-agent')}</button>
    </div>
    <p>{mode === 'install' ? tr('Jalankan perintah ini di mesin Linux x86_64 atau ARM64 yang mendukung KVM. Perintah hanya bisa dipakai sekali.') : tr('Hanya mendaftarkan mesin ini lalu me-restart layanan sky-agent. Tidak ada yang dipasang ulang.')}</p>
    <div class="code"><pre>{cmd}</pre><CopyBtn value={cmd} text={tr('Salin perintah')} cls="sm" /></div>
    <ol aria-label={tr('Langkah pemasangan')}>
      {#each [tr('Salin perintah'), tr('Jalankan di mesin'), tr('Host online')] as t, i}
        <li class:done={step > i + 1} class:on={step === i + 1}><span>{#if step > i + 1}<Icon name="check" size={18} />{:else}{i + 1}{/if}</span>{t}</li>
      {/each}
    </ol>
    <div class="note {text[0]}" aria-live="polite"><p><b>{text[1]}</b> {text[2]}</p></div>
    <div class="acts end"><button class="btn" onclick={onclose}>{tr('Tutup')}</button>{#if add.state === 'online' && add.host}<button class="btn main" onclick={() => go('/hosts/' + add.host)}>{tr('Pilih image')}</button>{/if}</div>
  </Modal>
{/if}

<style>
  ol { display: flex; flex-wrap: wrap; gap: 14px 28px; }
  li { display: flex; align-items: center; gap: 10px; font-weight: 600; color: var(--soft); }
  li span { width: 32px; height: 32px; display: grid; place-items: center; border: 2px solid var(--edge); border-radius: 50%; }
  .on, .done { color: var(--ink); }
  .on span { border-color: var(--btn); }
  .done span { background: var(--btn); border-color: var(--btn); color: var(--btn-t); }
</style>
