<script>
  import { route } from './router.svelte.js'
  import Empty from './Empty.svelte'
  import { tr } from './i18n.js'
  let { title = tr('Halaman tidak ditemukan'), text = tr('Alamat #/{path} tidak ada.', { path: route.seg.join('/') }), back = ['#/', tr('Ke halaman utama')] } = $props()
</script>

<div class="body"><Empty {title} {text}><a class="btn main" href={back[0]}>{back[1]}</a></Empty></div>
