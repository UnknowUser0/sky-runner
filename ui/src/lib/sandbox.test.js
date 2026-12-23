import { expect, test } from 'bun:test'
import { hoursFor, hoursLeft } from './sandbox.js'

test('pilihan lama sandbox', () => {
  expect(hoursFor(24)).toEqual([1, 4, 12, 24])
  expect(hoursFor(6)).toEqual([1, 4, 6])
  expect(hoursFor(1)).toEqual([1])
  const at = (h) => new Date(h * 3600e3).toISOString()
  expect(hoursLeft({ created_at: at(0), expires_at: at(4) }, 24)).toBe(20)
  expect(hoursLeft({ created_at: at(0), expires_at: at(24) }, 24)).toBe(0)
  expect(hoursLeft({ created_at: at(0), expires_at: at(23.5) }, 24)).toBe(1)
  expect(hoursLeft({ created_at: at(0), expires_at: at(24) }, 12)).toBe(0) // admin menurunkan batas
  expect(hoursFor(0)).toEqual([])
})
