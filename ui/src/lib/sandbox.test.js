import { expect, test } from 'bun:test'
import { boxState, left, lost, sizeLabel, sizeName } from './sandbox.js'

test('yang terjadi bila sandbox dibiarkan', () => {
  const now = 1.8e12
  const at = (h) => new Date(now + h * 3600e3).toISOString()
  expect(left({ status: 'running', idle_hours: 4, sleep_at: at(3) }, now)).toBe('Tidur dalam 3 jam 0 mnt')
  expect(left({ status: 'running', idle_hours: 4, sleep_at: at(0) }, now + 1)).toBe('Segera tidur')
  expect(left({ status: 'running', idle_hours: null, sleep_at: null }, now)).toBe('Tidak pernah tidur')
  expect(left({ status: 'sleeping', delete_at: at(167) }, now)).toBe('Dihapus dalam 6 hari')
  expect(left({ status: 'sleeping', delete_at: at(5) }, now)).toBe('Dihapus dalam 5 jam 0 mnt')
  expect(left({ status: 'sleeping', waking: true, delete_at: at(5) }, now)).toBe('')
  expect(left({ status: 'booting', idle_hours: null }, now)).toBe('')
  expect(boxState({ status: 'sleeping', waking: true })[0]).toBe('prep')
  expect(boxState({ status: 'sleeping' })[0]).toBe('off')
})

test('host mati: cadangan yang sesuai tetap bisa dibuka', () => {
  const b = { status: 'sleeping', host_gone: true, backup_at: '2026-12-25T00:00:00Z' }
  expect(lost(b)).toBe(false)
  expect(lost({ ...b, backup_old: true })).toBe(true)
  expect(lost({ ...b, backup_at: null, backup_old: true })).toBe(true)
  expect(lost({ status: 'sleeping', backup_at: null, backup_old: true })).toBe(false)
  expect(boxState({ ...b, backup_old: true, waking: true })[0]).toBe('bad')
})

test('nama ukuran bawaan tetap satu kunci', () => {
  expect(sizeLabel('small')).toBe('Kecil')
  expect(sizeLabel('Uji beban')).toBe('Uji beban')
  expect(sizeName(' kecil ')).toBe('small')
  expect(sizeName(' Uji beban ')).toBe('Uji beban')
})
