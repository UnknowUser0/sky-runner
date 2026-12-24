import { expect, test } from 'bun:test'
import { blocks, perches } from './blocks.js'

test('peta blok selalu penuh, di dalam bidang, dan tidak bertumpuk', () => {
  for (const [w, h] of [[280, 420], [350, 420], [1000, 470], [1840, 470]])
    for (const owners of [1, 2, 7, 48, 300, 5000])
      for (const runners of [owners, 1000, 5000].filter((n) => n >= owners)) {
        const n = Array(owners).fill(1)
        for (let i = owners; i < runners; i++) n[Math.floor(owners * ((i * 0.618) % 1) ** 2.2)]++
        const l = blocks(n.sort((a, b) => b - a).map((n, i) => ({ name: 'o' + i, n })), w, h)
        expect(l.length).toBeLessThanOrEqual(40)
        expect(l.reduce((s, b) => s + b.n, 0)).toBe(runners)
        expect(l.reduce((s, b) => s + b.w * b.h, 0)).toBeCloseTo(10000, 4)
        for (const b of l) {
          expect(Math.min(b.x, b.y)).toBeGreaterThanOrEqual(0)
          expect(Math.max(b.x + b.w, b.y + b.h)).toBeLessThanOrEqual(100.0001)
          expect(Math.min((b.w * w) / 74, (b.h * h) / 50)).toBeGreaterThan(99.999) // nama selalu muat
          for (const c of l) if (c !== b) expect(Math.min(b.x + b.w, c.x + c.w) - Math.max(b.x, c.x) > 1e-6 && Math.min(b.y + b.h, c.y + c.h) - Math.max(b.y, c.y) > 1e-6).toBe(false)
        }
      }
  // Server hanya mengirim yang terbanyak: sisanya tetap masuk hitungan blok gabungan.
  const top = Array.from({ length: 100 }, (_, i) => ({ name: 'o' + i, n: 10 }))
  const l = blocks(top, 1000, 470, 1500, 600)
  expect(l.reduce((s, b) => s + b.n, 0)).toBe(1500)
  expect(l.find((b) => b.rest).rest).toBe(600 - l.length + 1)
  expect(blocks([], 100, 100)).toEqual([])
  expect(blocks([{ name: 'a', n: 1 }], 0, 0)).toEqual([])
})

test('perches: di dalam blok dan tidak menutupi tulisan', () => {
  const l = [{ x: 0, y: 0, w: 400, h: 300, right: 120, bottom: 200 }, { x: 400, y: 0, w: 200, h: 80, right: 90, bottom: 60 }, { x: 600, y: 0, w: 90, h: 50, right: 80, bottom: 40 }]
  const p = perches(l, 60)
  expect(p.length).toBe(4)
  for (const s of p) {
    const b = l.find((b) => s.x >= b.x && s.x + 60 <= b.x + b.w)
    expect(s.y >= b.y && s.y + 60 <= b.y + b.h).toBe(true)
    expect(s.x - b.x >= b.right || s.y - b.y >= b.bottom).toBe(true)
  }
})
