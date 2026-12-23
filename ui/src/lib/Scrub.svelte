<script>
  // Lapisan geser di atas grafik: tetikus, sentuhan, dan tombol panah lewat <input type="range"> bawaan.
  // at = indeks yang ditunjuk, null saat dilepas. band: tiap titik punya lajur selebar 1/n.
  let { n, at = $bindable(null), label, text, band = false } = $props()
  function point(e) {
    const r = e.currentTarget.getBoundingClientRect()
    const x = (e.clientX - r.left) / r.width
    at = Math.min(n - 1, Math.max(0, band ? Math.floor(x * n) : Math.round(x * (n - 1))))
  }
  // Saat ditekan, posisi diambil dari point(); oninput hanya untuk papan ketik.
  const key = (e) => { if (!e.currentTarget.matches(':active')) at = +e.currentTarget.value }
</script>

<input type="range" min="0" max={n - 1} value={at ?? n - 1} aria-label={label} aria-valuetext={text} oninput={key} onpointerdown={point} onpointermove={point} onpointerleave={() => (at = null)} onblur={() => (at = null)} />

<style>
  input { position: absolute; inset: 0; z-index: 2; width: 100%; height: 100%; margin: 0; appearance: none; background: none; cursor: ew-resize; touch-action: pan-y; }
  input:focus-visible { outline-offset: -4px; }
  input::-webkit-slider-thumb { appearance: none; width: 1px; height: 1px; }
  input::-moz-range-thumb { width: 1px; height: 1px; border: 0; background: none; }
  input::-moz-range-track { background: none; }
</style>
