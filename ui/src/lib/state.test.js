import { expect, test } from 'bun:test'
import { fleetState, hostState, labelBlock, userState } from './state.js'

const h = (status, vcpu, used_vcpu) => ({ status, vcpu, used_vcpu })
const fleet = (f, pending = 0, configured = true) => fleetState({ configured, o: { vms_by_status: { running: 1 }, pending_requests: pending, fleet: { total: 1, open: 1, no_image: 0, down: 0, open_vcpu: 32, free_vcpu: 28, ...f } } }).kind

test('keadaan armada', () => {
  expect(fleet({})).toBe('ok')
  expect(fleet({ open_vcpu: 10, free_vcpu: 4 })).toBe('busy')
  expect(fleet({ total: 2, down: 1 })).toBe('busy')
  expect(fleet({ free_vcpu: 0 }, 2)).toBe('full')
  expect(fleet({ free_vcpu: 0 })).toBe('busy') // penuh tetapi tidak ada yang menunggu
  expect(fleet({ open: 0, down: 1 })).toBe('bad')
  expect(fleet({}, 0, false)).toBe('bad')
  expect(fleet({ total: 0, open: 0 })).toBe('todo')
  expect(fleet({ open: 0, no_image: 1 })).toBe('todo') // host baru, atau image-nya dilepas
  expect(hostState(h('active', 0, 0)).kind).toBe('ok')
  expect(hostState({ ...h('active', 8, 0), images: [{ selected: true, version: '' }] }).text).toBe('Menunggu image')
})

test('keadaan pengguna', () => {
  const t = { login: 'a', max_parallel: 4, active_vms: 1, max_jobs: 10, jobs_today: 0, max_minutes: 0, minutes_today: 99 }
  const me = (x = {}, inst = [t]) => ({ user: { github_login: 'o' }, app_ready: true, hosts_ready: true, installations: inst, ...x })
  const kind = (m) => userState({ me: m, running: 0 }).kind
  expect(kind(me())).toBe('ok')
  expect(kind(me({ user: {} }))).toBe('todo')
  expect(kind(me({}, []))).toBe('busy')
  const gl = { ...t, provider: 'gitlab' }
  expect(kind(me({ user: { logins: { gitlab: 'g' } }, app_ready: false }, [{ ...gl, repo_count: 0 }]))).toBe('busy') // belum ada repo aktif
  expect(kind(me({ user: { logins: { gitlab: 'g' } }, app_ready: false }, [{ ...gl, repo_count: 1 }]))).toBe('ok')
  expect(kind(me({ app_ready: false }))).toBe('bad')
  expect(kind(me({ hosts_ready: false }))).toBe('bad')
  expect(kind(me({}, [{ ...t, suspended: true }]))).toBe('bad')
  expect(kind(me({}, [{ ...t, jobs_today: 10 }]))).toBe('full')
  expect(kind(me({}, [{ ...t, jobs_today: 10 }, t]))).toBe('busy')
})

test('label dan batas akun', () => {
  const label = { vcpu: 8, memory_mib: 16384, disk_gib: 80 }
  expect(labelBlock(label, { limits: { max_vcpu: { enabled: true, value: 4 } } })).toBe('4 vCPU')
  expect(labelBlock(label, { limits: { max_vcpu: { enabled: false, value: 4 }, max_memory_mib: { enabled: true, value: 16384 } } })).toBe('')
})
