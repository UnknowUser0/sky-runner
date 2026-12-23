import { expect, test } from 'bun:test'
import { arc, since, toneOf } from './dial.js'

const now = Date.UTC(2026, 0, 1, 12)
const ago = (m) => new Date(now - m * 60000).toISOString()

test('busur dan lama', () => {
  expect(arc(100, 0, 15)).toBe('M400.0 300.0A100 100 0 0 0 300.0 400.0')
  expect(arc(100, 0, -45)).toContain(' 0 1 1 ')
  expect(since(ago(0.2), now)).toBe('<1 mnt')
  expect(since(ago(64), now)).toBe('1 jam 4 mnt')
})

test('warna pemilik: lima terbanyak saat pemilik lebih banyak daripada warna', () => {
  const few = toneOf([{ name: 'b', n: 2 }, { name: 'a', n: 1 }])
  expect(few('a')).not.toBe(few('b'))
  const many = toneOf([...'defghabc'].map((name, i) => ({ name, n: i < 5 ? 2 : 1 })))
  expect(new Set([...'defgh'].map(many)).size).toBe(5)
  expect(many('a')).toBe(many('c'))
})
