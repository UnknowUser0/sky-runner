// Aturan password (sama dengan server): 8+ karakter, huruf kecil, huruf kapital, angka, simbol.
import { tr } from './i18n.js'
export const passwordChecks = (p = '') => [
  { label: tr('Minimal 8 karakter'), ok: [...p].length >= 8 },
  { label: tr('Huruf kecil'), ok: /\p{Ll}/u.test(p) },
  { label: tr('Huruf kapital'), ok: /\p{Lu}/u.test(p) },
  { label: tr('Angka'), ok: /\p{Nd}/u.test(p) },
  { label: tr('Simbol'), ok: /[^\p{L}\p{Nd}\s]/u.test(p) },
]
export const passwordOk = (p) => passwordChecks(p).every((c) => c.ok)
