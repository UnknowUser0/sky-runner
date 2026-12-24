<script>
  // Persetujuan login sky-sandbox-cli: perintah `login` membuka halaman ini di browser.
  import { get, post } from '../../lib/api.js'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import { tr, trh } from '../../lib/i18n.js'
  let { code } = $props()
  let device = $state('')
  let state = $state('load') // load | ask | done | gone
  let err = $state('')
  const path = $derived('/me/cli/login/' + encodeURIComponent(code))
  $effect(() => {
    get(path).then((r) => ((device = r.device), (state = 'ask')), (e) => (e.status === 404 ? (state = 'gone') : (err = e.message)))
  })
  const allow = () => post(path).then(() => (state = 'done'), (e) => (e.status === 404 ? (state = 'gone') : (err = e.message)))
</script>

<div class="body">
  <Head title={tr('Masuk ke sky-sandbox-cli')} />
  {#if err}<p class="error" role="alert">{err}</p>{/if}
  {#if state === 'ask'}
    <section class="narrow stack">
      <p>{@html trh('Perangkat <b>{device}</b> meminta masuk ke akun Anda. Ia akan bisa membuka semua sandbox Anda lewat SSH selama 30 hari.', { device })}</p>
      <p>{@html trh('Pastikan kode di terminal Anda sama: <b class="mono">{code}</b>', { code })}</p>
      <div class="note warn"><p>{tr('Izinkan hanya bila Anda sendiri yang baru saja menjalankan perintah login. Jangan membuka tautan ini dari orang lain.')}</p></div>
      <div class="acts"><button class="btn main" onclick={allow}>{tr('Izinkan')}</button><a class="btn" href="#/sandboxes">{tr('Tolak')}</a></div>
    </section>
  {:else if state === 'done'}<Empty title={tr('Perangkat sudah masuk')} text={tr('Kembali ke terminal Anda. Izin ini bisa dicabut kapan saja di halaman Akun.')}><a class="btn main" href="#/sandboxes">{tr('Buka sandbox')}</a></Empty>
  {:else if state === 'gone'}<Empty title={tr('Kode ini tidak berlaku')} text={tr('Kode hanya berlaku 10 menit dan sekali pakai. Jalankan perintah login lagi.')} />
  {:else if !err}<p class="soft wait">{tr('Memuat…')}</p>{/if}
</div>
