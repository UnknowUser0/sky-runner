import { expect, test } from 'bun:test'
import { hoursFor, hoursLeft, left, parseHours, sizeLabel, sizeName } from './sandbox.js'

test('pilihan lama sandbox', () => {
  expect(hoursFor([1, 4, 12, 24], 24)).toEqual([1, 4, 12, 24])
  expect(hoursFor([1, 4, 12], 6)).toEqual([1, 4])
  expect(hoursFor([4, 12], 3)).toEqual([3])
  expect(parseHours('12, 2 2,6', 24)).toEqual([2, 6, 12])
  for (const bad of ['', '0', '25', '1.5', '1 jam', '1 2 3 4 5 6 7 8 9']) expect(parseHours(bad, 24)).toBe(null)
  const at = (h) => new Date(h * 3600e3).toISOString()
  expect(hoursLeft({ created_at: at(0), expires_at: at(4) }, 24)).toBe(20)
  expect(hoursLeft({ created_at: at(0), expires_at: at(24) }, 24)).toBe(0)
  expect(hoursLeft({ created_at: at(0), expires_at: at(23.5) }, 24)).toBe(1)
  expect(hoursLeft({ created_at: at(0), expires_at: at(24) }, 12)).toBe(0) // admin menurunkan batas
  expect(hoursFor([1, 4], 0)).toEqual([])
  expect(hoursLeft({ created_at: at(0), expires_at: null }, 24)).toBe(0)
  expect(left({ expires_at: null }, 0)).toBe('Tanpa batas waktu')
})

test('nama ukuran bawaan tetap satu kunci', () => {
  expect(sizeLabel('small')).toBe('Kecil')
  expect(sizeLabel('Uji beban')).toBe('Uji beban')
  expect(sizeName(' kecil ')).toBe('small')
  expect(sizeName(' Uji beban ')).toBe('Uji beban')
})
