// Aturan password (sama dengan server): 8+ karakter, huruf kecil, huruf kapital, angka, simbol.
export const passwordChecks = (p = '') => [
  { label: 'Minimal 8 karakter', ok: [...p].length >= 8 },
  { label: 'Huruf kecil', ok: /\p{Ll}/u.test(p) },
  { label: 'Huruf kapital', ok: /\p{Lu}/u.test(p) },
  { label: 'Angka', ok: /\p{Nd}/u.test(p) },
  { label: 'Simbol', ok: /[^\p{L}\p{Nd}\s]/u.test(p) },
]
export const passwordOk = (p) => passwordChecks(p).every((c) => c.ok)
