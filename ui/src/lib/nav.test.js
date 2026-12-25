import { expect, test } from 'bun:test'
import { activeKey, place } from './nav.js'

test('activeKey memilih kunci terpanjang yang cocok', () => {
  const keys = ['', 'jobs', 'repos', 'repos/12', 'settings/apps', 'settings/account']
  const at = (path) => activeKey(keys, path.split('/').filter(Boolean))
  expect(at('')).toBe('')
  expect(at('jobs/9')).toBe('jobs')
  expect(at('logs/9')).toBe('jobs')
  expect(at('repos/12')).toBe('repos/12')
  expect(at('repos/123')).toBe('repos')
  expect(at('settings')).toBe('settings/apps')
  expect(at('settings/apps/gitlab')).toBe('settings/apps')
  expect(at('notifications')).toBe(null)
})

test('place memisahkan halaman publik, dashboard, dan alamat lama', () => {
  expect(place('/', [])).toBe('public')
  expect(place('/', ['capacity'])).toBe('public')
  expect(place('/', ['docs', 'jobs'])).toBe('public')
  expect(place('/', ['invite', 'tok'])).toBe('move')
  expect(place('/', ['jobs', '1'])).toBe('move')
  expect(place('/dashboard', [])).toBe('dash')
  expect(place('/dashboard/', ['invite', 'tok'])).toBe('dash')
  expect(place('/dashboardx', [])).toBe('public')
})
