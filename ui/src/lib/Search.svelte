<script>
  // Kolom cari. Pencariannya di server, jadi onsearch baru dipanggil setelah berhenti mengetik sebentar.
  let { value = '', onsearch, label, width = '300px' } = $props()
  let text = $state('')
  let wait = null
  $effect(() => {
    const v = value
    if (!wait) text = v // alamat berubah dari luar, mis. tombol Kembali
  })
  $effect(() => () => clearTimeout(wait))
  function input() {
    clearTimeout(wait)
    wait = setTimeout(() => ((wait = null), onsearch(text.trim())), 250)
  }
</script>

<input class="input" style="width: {width}; max-width: 100%" type="search" maxlength="100" bind:value={text} oninput={input} placeholder={label} aria-label={label} />
