<script>
  // Si Kubus, maskot konsol. look: arah pandang, -1 kiri sampai 1 kanan.
  // edge: garis tepi gelap, untuk latar yang sama kuningnya.
  let { look = 1, edge = false } = $props()
</script>

<svg viewBox="0 0 64 64" overflow="visible" aria-hidden="true">
  {#if edge}<path d="M-1 -1h66v64H53v6H11v-6H-1z" fill="#17150f" />{/if}
  <path d="M17 58v8M47 58v8" stroke="#ffc61a" stroke-width="8" />
  <rect x="2" y="2" width="60" height="58" fill="#ffc61a" />
  <rect x="2" y="50" width="60" height="10" fill="#d29e00" />
  <g class="eyes" style="transform: translateX({look * 7}px)">
    <rect x="17" y="17" width="9" height="16" fill="#17150f" /><rect x="38" y="17" width="9" height="16" fill="#17150f" />
    <path d="M26 41h12" stroke="#17150f" stroke-width="4" />
  </g>
</svg>

<style>
  svg { display: block; width: 100%; height: 100%; transform-origin: 50% 100%; }
  .eyes { transition: transform 180ms; }
  .eyes rect { transform-box: fill-box; transform-origin: center; animation: blink 4.2s infinite; }
  @keyframes blink { 0%, 95%, 100% { transform: scaleY(1); } 97.5% { transform: scaleY(0.1); } }
  @media (prefers-reduced-motion: reduce) { .eyes { transition: none; } .eyes rect { animation: none; } }
</style>
