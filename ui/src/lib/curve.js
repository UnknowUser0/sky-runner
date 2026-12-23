// Hitungan murni untuk bukit dan grafik, terpisah dari DOM supaya bisa dites.
const clamp = (n, lo, hi) => Math.min(hi, Math.max(lo, n))

// Tinggi (Y) punggung bukit di indeks pecahan f. ys = Y tiap titik; bentuknya sama dengan path() di Hills.
export function ridge(ys, f) {
  f = clamp(f, 0, ys.length - 1)
  const i = Math.min(Math.floor(f), ys.length - 2)
  if (i < 0) return ys[0]
  // Titik kendali di tengah: x(t) = 1,5t(1-t) + t^3, y(t) = 3t^2 - 2t^3. x(t) selalu naik, jadi cukup dibagi dua.
  let lo = 0, hi = 1
  for (let k = 0; k < 20; k++) {
    const t = (lo + hi) / 2
    if (1.5 * t * (1 - t) + t ** 3 < f - i) lo = t
    else hi = t
  }
  return ys[i] + (ys[i + 1] - ys[i]) * (3 * lo * lo - 2 * lo ** 3)
}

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
