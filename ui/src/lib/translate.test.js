import { expect, test } from 'bun:test'
import { readdirSync } from 'node:fs'
import { Glob } from 'bun'
import { languages } from '../locales/index.js'
import en from '../locales/en.json'
import { pickLang, serverText, translate } from './translate.js'

const src = import.meta.dir + '/../'
const marks = (s) => [...new Set(s.match(/\{\w+\}/g))].sort().join()
const tags = (s) => (s.match(/<[^>]+>/g) ?? []).sort().join()

test('katalog lengkap dan cocok dengan teks di kode', async () => {
  const used = new Set()
  for (const f of new Glob('**/*.{svelte,js}').scanSync(src)) {
    if (/\.test\.js$|i18n\.js$/.test(f)) continue
    for (const m of (await Bun.file(src + f).text()).matchAll(/\btrh?\(\s*'((?:\\.|[^'\\])*)'/g)) used.add(m[1].replace(/\\(.)/g, '$1'))
  }
  expect(used.size).toBeGreaterThan(500)
  // Setiap berkas punya baris di index.js dan sebaliknya; id adalah bahasa sumber.
  const files = readdirSync(src + 'locales').filter((f) => f.endsWith('.json')).map((f) => f.slice(0, -5))
  expect(files.sort()).toEqual(Object.keys(languages).filter((l) => l !== 'id').sort())
  expect([...used].filter((k) => !en.ui[k])).toEqual([]) // Inggris harus lengkap: ia cadangan bahasa lain

  for (const l of files) {
    const d = await Bun.file(`${src}locales/${l}.json`).json()
    const wrong = []
    for (const [part, known] of [['ui', used], ['server', new Set(Object.keys(en.server))]]) {
      for (const [k, v] of Object.entries(d[part])) {
        if (!known.has(k)) wrong.push(`${l}: kunci tidak dipakai lagi: ${k}`)
        if (typeof v === 'object' && !v.other) wrong.push(`${l}: bentuk "other" tidak ada: ${k}`)
        for (const t of typeof v === 'object' ? Object.values(v) : [v]) if (marks(t) !== marks(k) || tags(t) !== tags(k)) wrong.push(`${l}: {…} atau tag berbeda: ${k}`)
      }
    }
    expect(wrong).toEqual([])
  }
})

test('translate: jamak, cadangan, dan nilai', () => {
  const plural = (n) => (n === 1 ? 'one' : 'other')
  const d = { '{a} job di {b}': { one: '{a} job on {b}', other: '{a} jobs on {b}' } }
  expect(translate([d], plural, '{a} job di {b}', { a: 1, b: 'x' })).toBe('1 job on x')
  expect(translate([{}, d], plural, '{a} job di {b}', { a: 2, b: '{a}' })).toBe('2 jobs on {a}')
  expect(translate([d], plural, 'belum ada {n}', { n: 3 })).toBe('belum ada 3')
})

test('serverText mengenali pesan yang sudah terisi', () => {
  const t = serverText(en.server)
  expect(t('belum masuk')).toBe('not signed in')
  expect(t('Job ditolak: build')).toBe('Job rejected: build')
  expect(t('acme/app: kuota harian 200 job tercapai')).toBe('acme/app: the daily quota of 200 jobs is reached')
  expect(t('Email tidak terkirim: SKY_SMTP_FROM tidak valid')).toBe('Email not sent: invalid SKY_SMTP_FROM')
  expect(t('170 dari 200 job terpakai (hari UTC). Job berikutnya ditolak setelah batas tercapai.')).toStartWith('170 of 200 jobs used')
  expect(t('sesuatu yang (baru) {x}')).toBe('sesuatu yang (baru) {x}')
  expect(t('')).toBe('')
})

test('pickLang', () => {
  expect(pickLang(['fr', 'en-GB'], ['id', 'en'])).toBe('en')
  expect(pickLang(['id-ID', 'en'], ['id', 'en'])).toBe('id')
  expect(pickLang(['pt-br'], ['en', 'pt-BR'])).toBe('pt-BR')
  expect(pickLang(['fr'], ['id', 'en'])).toBe('en')
})
