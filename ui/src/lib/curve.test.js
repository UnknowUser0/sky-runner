import { expect, test } from 'bun:test'
import { blend, gridStep } from './curve.js'

test('blend mulai dari data lama dan selalu berakhir tepat di data baru', () => {
  const next = [[1, 2], [3, 4], [5, 6]]
  expect(blend([], next, 0)).toEqual([[0, 0], [0, 0], [0, 0]])
  expect(blend([[9, 9]], next, 0)).toEqual([[9, 9], [9, 9], [9, 9]])
  expect(blend([[9, 9], [7, 7]], next, 1)).toEqual(next)
  expect(blend([], [], 0.5)).toEqual([])
})

test('gridStep bulat dan tidak pernah lebih dari lima garis', () => {
  expect([0, 4, 17, 23, 3.6, 480].map(gridStep)).toEqual([1, 1, 5, 5, 1, 100])
})
