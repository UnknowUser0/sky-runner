// Bahasa konsol. tr('teks {n}', { n }) untuk teks biasa, trh() untuk teks dengan tag di katalog,
// trs() untuk pesan dari server. Cara menambah bahasa: docs/translating.md.
import { languages } from '../locales/index.js'
import { pickLang, serverText, translate } from './translate.js'

const KEY = 'sky.lang'
const known = Object.keys(languages)
const inBrowser = typeof localStorage !== 'undefined'
const saved = inBrowser ? localStorage.getItem(KEY) : 'id' // bun test memakai teks sumber
export const lang = known.includes(saved) ? saved : pickLang(navigator.languages ?? [], known)
// Format tanggal dan angka mengikuti daerah browser bila bahasanya sama (en-GB, en-AU, …).
export const locale = (inBrowser && navigator.languages?.find((l) => l.split('-')[0] === lang.split('-')[0])) || lang
if (inBrowser) document.documentElement.lang = lang

// Bahasa sumber tidak butuh katalog. Kunci yang belum diterjemahkan jatuh ke Inggris, lalu ke teks sumber.
const load = (l) => import(`../locales/${l}.json`).then((m) => m.default, () => ({}))
const books = lang === 'id' ? [] : await Promise.all([...new Set([lang, 'en'])].map(load))

const rules = new Intl.PluralRules(locale)
const ui = books.map((b) => b.ui)
const nf = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 })
export const num = (v) => nf.format(v)
const show = (v) => (typeof v === 'number' ? num(v) : String(v))
const esc = (v) => show(v).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)

export const tr = (s, params) => translate(ui, (n) => rules.select(n), s, params, show)
// Hasilnya dipakai dengan {@html}: tag hanya boleh berasal dari katalog, nilai selalu di-escape.
export const trh = (s, params) => translate(ui, (n) => rules.select(n), s, params, esc)
export const trs = serverText(Object.assign({}, ...books.toReversed().map((b) => b.server)))

const lf = new Intl.ListFormat(locale)
export const list = (l) => lf.format(l)
export const either = (l) => new Intl.ListFormat(locale, { type: 'disjunction' }).format(l)
// Jam selalu 24 jam supaya muat di muka jam.
export const date = (t, options) => new Date(t).toLocaleString(locale, { hourCycle: 'h23', ...options })

// Angka sebagai kata untuk judul. Bahasa tanpa daftar "numbers", dan angka di atas daftar, memakai angka.
const ONES = ['nol', 'satu', 'dua', 'tiga', 'empat', 'lima', 'enam', 'tujuh', 'delapan', 'sembilan', 'sepuluh', 'sebelas']
export const words = (n) => (lang === 'id' ? (n < 12 ? ONES[n] : n < 20 ? ONES[n - 10] + ' belas' : num(n)) : books[0].numbers?.[n] ?? num(n))

// Teks di luar komponen dihitung sekali saat dimuat, jadi ganti bahasa memuat ulang halaman.
export function setLang(l) {
  if (l === lang) return
  localStorage.setItem(KEY, l)
  location.reload()
}
