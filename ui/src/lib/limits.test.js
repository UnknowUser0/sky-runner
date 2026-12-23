import { expect, test } from 'bun:test'
import { LIMITS, fromUnit, showLimit, toUnit } from './limits.js'

test('memori tampil dalam GiB tetapi tersimpan utuh dalam MiB', () => {
  const div = LIMITS.find(([k]) => k === 'max_memory_mib')[4]
  expect(toUnit(16384, div)).toBe(16)
  for (const mib of [512, 16384, 5000, 4194304]) expect(Math.round(fromUnit(toUnit(mib, div), div))).toBe(mib)
  expect(fromUnit(null, div)).toBe(null)
  expect(toUnit(200)).toBe(200)
  expect(showLimit({ enabled: true, value: 1536 }, 'GiB', div)).toBe('1,5 GiB')
  expect(showLimit({ enabled: false, value: 1 }, 'GiB', div)).toBe('tanpa batas')
})
