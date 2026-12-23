import { expect, test } from 'bun:test'
import { fleetWeather, hostWeather, labelBlock, userWeather } from './weather.js'

const h = (status, vcpu, used_vcpu) => ({ status, vcpu, used_vcpu })
const fleet = (hosts, pending = 0, configured = true) => fleetWeather({ configured, hosts, o: { vms_by_status: { running: 1 }, pending_requests: pending } }).kind

test('cuaca armada', () => {
  expect(fleet([h('active', 32, 4)])).toBe('sunny')
  expect(fleet([h('active', 10, 6)])).toBe('partly')
  expect(fleet([h('active', 32, 4), h('unhealthy', 8, 0)])).toBe('partly')
  expect(fleet([h('active', 32, 4), h('revoked', 8, 0)])).toBe('sunny')
  expect(fleet([h('active', 8, 8)], 2)).toBe('cloudy')
  expect(fleet([h('active', 8, 8)])).toBe('partly') // penuh tetapi tidak ada yang menunggu
  expect(fleet([h('unhealthy', 8, 0)])).toBe('storm')
  expect(fleet([h('active', 32, 4)], 0, false)).toBe('storm')
  expect(fleet([])).toBe('dusk')
  expect(hostWeather(h('active', 0, 0)).kind).toBe('sunny')
  const img = (i) => ({ ...h('active', 8, 0), images: [i] })
  expect(fleet([img({ selected: true, version: 'v1' })])).toBe('sunny')
  expect(fleet([img({ selected: false, version: 'v1' })])).toBe('dusk') // host baru, atau image-nya dilepas
  expect(hostWeather(img({ selected: true, version: '' })).text).toBe('Menunggu image')
})

test('cuaca pengguna', () => {
  const t = { login: 'a', max_parallel: 4, active_vms: 1, max_jobs: 10, jobs_today: 0, max_minutes: 0, minutes_today: 99 }
  const me = (x = {}, inst = [t]) => ({ user: { github_login: 'o' }, app_ready: true, hosts_ready: true, installations: inst, ...x })
  const kind = (m) => userWeather({ me: m, running: 0 }).kind
  expect(kind(me())).toBe('sunny')
  expect(kind(me({ user: {} }))).toBe('dusk')
  expect(kind(me({}, []))).toBe('partly')
  expect(kind(me({ hosts_ready: false }))).toBe('storm')
  expect(kind(me({}, [{ ...t, suspended: true }]))).toBe('storm')
  expect(kind(me({}, [{ ...t, jobs_today: 10 }]))).toBe('cloudy')
  expect(kind(me({}, [{ ...t, jobs_today: 10 }, t]))).toBe('partly')
})

test('label dan batas akun', () => {
  const label = { vcpu: 8, memory_mib: 16384, disk_gib: 80 }
  expect(labelBlock(label, { limits: { max_vcpu: { enabled: true, value: 4 } } })).toBe('4 vCPU')
  expect(labelBlock(label, { limits: { max_vcpu: { enabled: false, value: 4 }, max_memory_mib: { enabled: true, value: 16384 } } })).toBe('')
})
