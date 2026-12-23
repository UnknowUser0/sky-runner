import { expect, test } from 'bun:test'
import { resized, typed } from './term.js'

test('bingkai terminal', () => {
  expect([...typed('ls\r')[0]]).toEqual([100, 0, 3, 108, 115, 13])
  expect([...typed('é')[0]]).toEqual([100, 0, 2, 0xc3, 0xa9])
  expect([...resized(300, 45)]).toEqual([114, 0, 4, 1, 44, 0, 45])
  expect(typed('')).toEqual([])
  const long = typed('x'.repeat(70000))
  expect(long.map((f) => f.length - 3)).toEqual([32768, 32768, 4464])
  expect([...long[0].subarray(0, 3)]).toEqual([100, 128, 0])
})
