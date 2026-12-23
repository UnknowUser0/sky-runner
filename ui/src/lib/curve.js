// Hitungan murni untuk grafik, terpisah dari DOM supaya bisa dites.
const clamp = (n, lo, hi) => Math.min(hi, Math.max(lo, n))

// Baris di antara prev dan next pada kemajuan p (0..1), merambat dari kiri ke kanan.
// Jumlah baris boleh berbeda: prev dicuplik ulang; prev kosong berarti tumbuh dari nol.
export function blend(prev, next, p) {
  const last = Math.max(1, next.length - 1)
  return next.map((row, i) => {
    const from = prev.length ? prev[Math.round((i / last) * (prev.length - 1))] : null
    const k = clamp(p * 1.5 - (i / last) * 0.5, 0, 1)
    return row.map((v, j) => { const a = from?.[j] ?? 0; return a + (v - a) * k })
  })
}

// Jarak garis bantu yang enak dibaca (1, 2, 5 kali pangkat sepuluh), paling banyak lima garis di atas nol.
export function gridStep(max) {
  if (!(max > 0)) return 1
  const p = 10 ** Math.floor(Math.log10(max / 5))
  return [1, 2, 5, 10].map((m) => m * p).find((s) => max / s <= 5)
}
