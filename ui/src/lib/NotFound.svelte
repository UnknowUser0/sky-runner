<script>
  import { route } from './router.svelte.js'
  import Empty from './Empty.svelte'
  let { title = 'Halaman tidak ditemukan', text = `Alamat #/${route.seg.join('/')} tidak ada.`, back = ['#/', 'Ke halaman utama'] } = $props()
</script>

<div class="body"><Empty kind="cloudy" {title} {text}><a class="btn main" href={back[0]}>{back[1]}</a></Empty></div>
