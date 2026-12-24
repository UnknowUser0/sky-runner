import { expect, test } from 'bun:test'
import { screenLayout } from './screen.js'
import { PER_ROW, RACK, blocked, facing, plan, route, slot } from './datacenter.js'

test('denah: 8 server per rak, 8 rak per baris, semua di dalam ruang persegi', () => {
  for (const [n, racks] of [[0, 1], [1, 1], [8, 1], [9, 2], [64, 8], [65, 9], [1000, 125]]) {
    const p = plan(n)
    expect(p.racks.length).toBe(racks)
    const rows = new Map()
    for (const r of p.racks) {
      expect(Math.abs(r.x) + RACK.w / 2 < p.side / 2 && r.z - RACK.d / 2 > p.wall && r.z + RACK.d / 2 < p.side / 2).toBe(true)
    }
    for (const s of p.solids.filter((s) => s.h === RACK.h)) rows.set(s, p.racks.filter((r) => r.z > s.z0 && r.z < s.z1 && r.x > s.x0 && r.x < s.x1).length)
    expect([...rows.values()].reduce((a, b) => a + b, 0)).toBe(racks)
    expect(Math.max(...rows.values()) <= PER_ROW).toBe(true)
    expect(blocked(p, p.start.x, p.start.z)).toBe(false)
  }
  expect(plan(1000).side).toBeLessThan(60) // tidak memanjang satu blok saja
})

test('slot: tiap server punya tempat sendiri', () => {
  const p = plan(200)
  const seen = new Set(Array.from({ length: 200 }, (_, i) => { const s = slot(p, i); return [s.x, s.y, s.z].map((v) => v.toFixed(2)).join() }))
  expect(seen.size).toBe(200)
  expect(slot(p, 8).rack).toBe(1)
  expect(slot(p, 7).y).toBeGreaterThan(0.1)
})

test('route: sampai ke depan tiap rak dan ke layar tanpa menembus apa pun', () => {
  for (const n of [1, 70, 1000]) {
    const p = plan(n)
    for (const to of [p.screen, p.watch, ...p.racks.map((r) => ({ x: r.x, z: r.z + 2 }))]) {
      const way = route(p, p.start, to)
      expect(way.at(-1)).toEqual(to)
      let a = p.start
      for (const b of way) {
        for (let t = 0; t <= 1; t += 0.05) expect(blocked(p, a.x + (b.x - a.x) * t, a.z + (b.z - a.z) * t, 0.4)).toBe(false)
        a = b
      }
    }
    p.racks.forEach((r, i) => expect(facing(p, r.x, r.z + 2)).toBe(i))
  }
  expect(route(plan(1), plan(1).start, plan(1).racks[0])).toEqual([])
})

test('layar: melebar mengikuti jumlah server, petak baru mengecil setelah dinding penuh', () => {
  let last = 0
  for (const n of [0, 1, 4, 12, 20, 40, 64, 200, 1000, 5000]) {
    const max = plan(n).side - 2, L = screenLayout(n, max)
    expect(L.cols * L.rows >= n && L.w <= max && L.cols * L.tw <= L.w && L.h <= 4.9).toBe(true)
    expect(L.w >= last - 2).toBe(true)
    if (n && L.tw < 1.7) expect(L.w).toBeGreaterThan(max * 0.85)
    last = L.w
  }
  expect(screenLayout(40, 99).w).toBeGreaterThan(screenLayout(20, 99).w * 1.8)
})
