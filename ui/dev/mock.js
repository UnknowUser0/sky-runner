import { createHash } from 'node:crypto'
// API palsu untuk `bun run dev`: mengisi UI dengan data armada contoh tanpa
// controller/Postgres. Hanya dipakai saat pengembangan, tidak ikut build produksi.
const min = (n) => new Date(Date.now() - n * 60_000).toISOString()
const sec = (n) => new Date(Date.now() - n * 1000).toISOString()

const hosts = [
  { id: 'h-q7k2m9x4', name: 'kvm-sg-01', status: 'active', vcpu: 32, memory_mib: 128000, disk_gib: 1800, agent_version: 'v0.5.1', last_heartbeat: sec(4), active_vms: 7, used_vcpu: 22, used_memory_mib: 90112, used_disk_gib: 60,
    info: { hostname: 'kvm-sg-01', os: 'Ubuntu 24.04.1 LTS', kernel: '6.8.0-45-generic', arch: 'amd64', cpu_model: 'AMD EPYC 7543 32-Core Processor', cpu_threads: 36, kvm: true, memory_total_mib: 131072, disk_total_gib: 1900, disk_free_gib: 1640, uptime_sec: '1234567' } },
  { id: 'h-b3n8t1v6', name: 'kvm-sg-02', status: 'active', vcpu: 32, memory_mib: 128000, disk_gib: 1800, agent_version: 'v0.5.0', can_upgrade: true, last_heartbeat: sec(7), active_vms: 3, used_vcpu: 10, used_memory_mib: 40960, used_disk_gib: 60 },
  { id: 'h-d5w0j2c8', name: 'kvm-jkt-01', status: 'draining', vcpu: 16, memory_mib: 64000, disk_gib: 900, agent_version: 'v0.4.6', last_heartbeat: sec(9), active_vms: 1, used_vcpu: 4, used_memory_mib: 16384, used_disk_gib: 60 },
  { id: 'h-z9p4r7s1', name: 'lab-bandung', status: 'unhealthy', vcpu: 8, memory_mib: 32000, disk_gib: 500, agent_version: 'v0.4.6', last_heartbeat: min(42), active_vms: 0, used_vcpu: 0, used_memory_mib: 0, used_disk_gib: 0 },
]
// kvm-sg-01 menjalankan keduanya, kvm-sg-02 host ARM, sisanya agent lama yang hanya mengenal x64.
const image = (id, o = {}) => ({ id, version: '', selected: false, emulated: false, blocked: '', ...o })
const old = 'Agent di host ini belum mendukung pilihan image. Upgrade agent dulu.'
hosts[0].images = [image('linux-x64', { selected: true, version: 'image-v0.5.0' }), image('linux-arm64', { selected: true, version: 'image-v0.5.0', emulated: true }), image('debian-x64', { selected: true, version: 'image-v0.8.0' }), image('debian-arm64', { emulated: true })]
hosts[1].images = [image('linux-x64', { blocked: 'Host ini tidak bisa menjalankan image x64.' }), image('linux-arm64', { selected: true, version: 'image-v0.5.0' })]
for (const h of hosts.slice(2)) h.images = [image('linux-x64', { selected: true, version: 'image-v0.5.0' }), image('linux-arm64', { emulated: true, blocked: old })]
const disk = (path, device, size_gib, free_gib, o = {}) => ({ path, mount: path || '/', device, size_gib, free_gib, vm_gib: Math.max(0, free_gib - 10), ready: true, selected: false, missing: false, used_gib: 0, ...o })
hosts[0].disks = [disk('', '/dev/nvme0n1p2', 960, 610, { selected: true, used_gib: 340 }), disk('/mnt/sky-1a2b3c4d', '/dev/nvme1n1', 1900, 1870, { selected: true, used_gib: 220 }), disk('/mnt/arsip', '/dev/sdb1', 3700, 1200, { ready: false }), disk('/media/usb', '/dev/sdc1', 230, 228, { ready: false, problem: 'Di-mount dengan opsi nodev.' })]
hosts[1].disks = [disk('', '/dev/sda2', 1900, 1810, { selected: true, used_gib: 60 }), disk('/mnt/data', '', 0, 0, { selected: true, missing: true })]
const labels = ['sky-runner-small', 'sky-runner-medium', 'sky-runner-large']
const repos = ['acme/api', 'acme/web', 'acme/mobile', 'budi-dev/portfolio', 'nusa-labs/ingest', 'nusa-labs/dashboard']
const statuses = ['running', 'running', 'running', 'queued', 'completed', 'completed', 'completed', 'completed', 'failed', 'rejected', 'completed']
const spec = { 'sky-runner-small': [2, 4096, 20], 'sky-runner-medium': [4, 8192, 40], 'sky-runner-large': [8, 16384, 80] }
const jobs = Array.from({ length: 42 }, (_, i) => {
  const status = statuses[i % statuses.length]
  const q = status === 'running' ? 1 + ((i * 5) % 23) : status === 'queued' ? 1 : 4 + i * 2
  const done = status === 'completed' || status === 'failed'
  const repo = repos[(i * 5) % repos.length]
  const label = labels[(i * 7) % 3]
  const [vcpu, memory_mib, disk_gib] = status === 'rejected' ? [0, 0, 0] : spec[label]
  return {
    id: 48210 - i, run_id: 9000 + i, workflow: ['CI', 'Deploy', 'Rilis'][i % 3], name: ['test', 'build', 'lint'][i % 3],
    installation_id: 11820001 + ['acme', 'nusa-labs', 'budi-dev'].indexOf(repo.split('/')[0]), tenant: repo.split('/')[0],
    vcpu, memory_mib, disk_gib, timeout_minutes: vcpu ? 360 : 0,
    repo,
    label,
    status,
    conclusion: status === 'completed' ? 'success' : status === 'failed' ? 'failure' : '',
    reject_reason: status === 'rejected' ? 'ukuran VM melebihi batas spesifikasi tenant' : '',
    vm_id: status === 'queued' || status === 'rejected' ? '' : `vm-${(48210 - i).toString(36)}`,
    host: status === 'queued' || status === 'rejected' ? '' : hosts[i % 3].name,
    queued_at: min(q),
    started_at: status === 'queued' || status === 'rejected' ? null : min(q - 0.4),
    completed_at: done ? min(Math.max(q - 3 - (i % 9) * 2, 0.2)) : null,
  }
})
Object.assign(jobs[1], { provider: 'gitea', installation_id: 4503599627370496, tenant: 'tim-gitea', repo: 'tim-gitea/api' })
let apps = { gitlab: { base_url: 'https://gitlab.com', client_id: '5f0c7d3e9b1a' }, gitea: null }
const appRows = () => ['gitlab', 'gitea'].map((kind) => ({ kind, callback_url: `https://runner.contoh.com/auth/${kind}/callback`, connected: !!apps[kind], base_url: '', client_id: '', ...apps[kind] }))
const glRepos = Array.from({ length: 14 }, (_, i) => ({ id: 700 + i, full_name: ['tim-web/situs', 'tim-web/internal/api', 'octocat/catatan'][i] ?? 'octocat/proyek-' + i, private: i % 3 === 0, selected: i === 1 }))
let glLinked = true
let forges = [{ id: 4503599627370496, kind: 'gitea', base_url: 'https://git.contoh.com', owner: 'tim-gitea', webhook_secret: 'contoh-rahasia-gitea', webhook_url: 'https://runner.contoh.com/webhook/4503599627370496', broken: false }]
const tenants = [
  { installation_id: 11820001, login: 'acme', type: 'Organization', suspended: false, allow_fork_jobs: false, active_vms: 9, max_parallel: 16, jobs_today: 143, max_jobs: 500, minutes_today: 812.4, max_minutes: 2400, max_timeout: 120, runner_group_id: 1 },
  { installation_id: 11820002, login: 'nusa-labs', type: 'Organization', suspended: false, allow_fork_jobs: false, active_vms: 2, max_parallel: 8, jobs_today: 61, max_jobs: 200, minutes_today: 188, max_minutes: 600, max_timeout: 60, runner_group_id: 1 },
  { installation_id: 11820003, login: 'budi-dev', type: 'User', suspended: false, allow_fork_jobs: false, active_vms: 0, max_parallel: 4, jobs_today: 12, max_jobs: 200, minutes_today: 34.5, max_minutes: 600, max_timeout: 60, runner_group_id: 0 },
  { installation_id: 11820004, login: 'spam-farm', type: 'User', suspended: true, allow_fork_jobs: false, active_vms: 0, max_parallel: 4, jobs_today: 200, max_jobs: 200, minutes_today: 600, max_minutes: 600, max_timeout: 60, runner_group_id: 0 },
  { installation_id: 4503599627370496, provider: 'gitea', login: 'tim-gitea', type: 'Organization', suspended: false, allow_fork_jobs: false, active_vms: 1, max_parallel: 4, jobs_today: 3, max_jobs: 200, minutes_today: 9, max_minutes: 600, max_timeout: 60, runner_group_id: 0 },
]
const L = (en, v) => ({ enabled: en, value: v })
const glob = { max_parallel: L(true, 4), max_jobs_per_day: L(true, 200), max_minutes_per_day: L(true, 600), max_job_timeout_minutes: L(true, 360), max_vcpu: L(false, 8), max_memory_mib: L(false, 16384), max_disk_gib: L(false, 100) }
const eff = (t) => ({ ...glob, ...t.overrides })
const labelRows = [{ name: 'sky-runner-small', vcpu: 2, memory_mib: 4096, disk_gib: 20, enabled: true }, { name: 'sky-runner-medium', vcpu: 4, memory_mib: 8192, disk_gib: 40, enabled: true }, { name: 'sky-runner-large', vcpu: 8, memory_mib: 16384, disk_gib: 80, enabled: true }, { name: 'sky-runner-xlarge', vcpu: 16, memory_mib: 32768, disk_gib: 160, enabled: false }, { name: 'sky-runner-arm', vcpu: 4, memory_mib: 8192, disk_gib: 40, enabled: true, image: 'linux-arm64' }]
for (const l of labelRows) l.image ??= 'linux-x64'
const sync = (t) => { t.limits = eff(t); t.max_parallel = t.limits.max_parallel.enabled ? t.limits.max_parallel.value : 0; t.max_jobs = t.limits.max_jobs_per_day.enabled ? t.limits.max_jobs_per_day.value : 0; t.max_minutes = t.limits.max_minutes_per_day.enabled ? t.limits.max_minutes_per_day.value : 0; t.max_timeout = t.limits.max_job_timeout_minutes.enabled ? t.limits.max_job_timeout_minutes.value : 0 }
tenants[0].overrides = { max_parallel: L(true, 16), max_jobs_per_day: L(true, 500), max_minutes_per_day: L(true, 2400) }
tenants[1].overrides = { max_minutes_per_day: L(false, 0) }
tenants[2].overrides = { max_vcpu: L(true, 4) }
for (const t of tenants) { t.overrides ??= {}; t.repo_mode = t.login === 'acme' ? 'selected' : 'all'; t.repo_count = t.login === 'acme' ? 3 : 0; sync(t) }
const users = [
  { id: 1, email: 'admin@contoh.com', role: 'admin', super_admin: true, has_password: true, disabled: false, created_at: min(9000), last_login: min(3), tenants: 0 },
  { id: 2, email: 'budi@contoh.com', role: 'admin', has_password: true, disabled: false, created_at: min(5000), last_login: min(600), tenants: 0 },
  { id: 3, email: 'octo@contoh.com', role: 'user', github_login: 'octocat', avatar: '', has_password: true, disabled: false, created_at: min(3000), last_login: min(90), tenants: 2 },
  { id: 4, email: 'nusa@contoh.com', role: 'user', github_login: 'nusa-dev', avatar: '', has_password: true, disabled: true, created_at: min(2000), last_login: min(4000), tenants: 1 },
  { id: 5, email: '9001+rina-dev@users.noreply.github.com', role: 'user', github_login: 'rina-dev', avatar: '', disabled: false, created_at: min(80), last_login: min(70), tenants: 1 },
]
const myRepos = ['octocat/hello-world', 'octocat/site', 'octocat/dotfiles', 'octocat/secret-lab'].map((n, i) => ({ full_name: n.replace('octocat', 'budi-dev'), private: i === 3, selected: i < 2 }))
let myMode = 'selected'
let notesUnread = 2
const invites = [{ id: 7, email: 'rina@contoh.com', role: 'user', expires_at: min(-9000), created_at: min(1200) }]
const adminNotes = [
  { kind: 'host_down', severity: 'error', title: 'Host mati: lab-bandung', body: 'Tidak ada heartbeat sejak 2026-12-21 08:10 UTC. VM di host ini ditandai gagal.', link: '#/hosts', created_at: min(5) },
  { kind: 'update', severity: 'info', title: 'Versi baru tersedia: v0.4.0', body: 'Anda memakai 0.3.2. Lihat catatan rilis sebelum memperbarui.', link: '#/settings/updates', created_at: min(60) },
  { kind: 'user_joined', severity: 'info', title: 'Pengguna baru bergabung', body: 'octo@contoh.com menerima undangan dan membuat akun.', link: '#/users', created_at: min(900) },
]
const userNotes = [
  { kind: 'job_failed', severity: 'error', title: 'Job gagal: build', body: 'acme/app · ci', link: '#/jobs/1', created_at: min(8) },
  { kind: 'quota_low', severity: 'warn', title: 'Kuota job hari ini hampir habis', body: '170 dari 200 job terpakai (hari UTC). Job berikutnya ditolak setelah batas tercapai.', link: '#/', created_at: min(40) },
  { kind: 'job_rejected', severity: 'error', title: 'Job ditolak: lint', body: 'acme/app: ukuran VM melebihi batas spesifikasi tenant', link: '#/jobs/2', created_at: min(300) },
]
// Host kedua belum pernah melapor (agent lama); yang lain sempat mati sebentar.
const usage = (id, range) => {
  const [step, n] = { '1h': [60, 60], '24h': [900, 96], '7d': [7200, 84] }[range]
  const wave = (i, k) => (Math.sin(i / 7 + k) + 1) / 2 + (i % 11) / 40
  const points = Array.from({ length: n }, (_, i) => {
    const t = new Date(Math.floor(Date.now() / 1000 / step) * step * 1000 - (n - 1 - i) * step * 1000).toISOString()
    return id === hosts[1].id || (i > 20 && i < 26) ? { t, cpu: null, mem: null, disk: null, read: null, write: null, rx: null, tx: null }
      : { t, cpu: 12 + 60 * wave(i, 0), mem: 40 + 25 * wave(i, 2), disk: 36 + i / n, read: 4e6 * wave(i, 1), write: 22e6 * wave(i, 3), rx: 9e6 * wave(i, 4), tx: 1.4e6 * wave(i, 5) }
  })
  const sum = (k) => points.reduce((a, p) => a + (p[k] ?? 0) * step, 0)
  return { step_sec: step, points, now: points.at(-1).cpu === null ? null : points.at(-1), rx_total: sum('rx'), tx_total: sum('tx') }
}

const stats = (range) => {
  const n = range === '24h' ? 24 : range === '7d' ? 28 : 30
  const step = range === '24h' ? 3600 : range === '7d' ? 21600 : 86400
  const t0 = Math.floor(Date.now() / 1000 / step) * step - (n - 1) * step
  const wave = (i, a, b) => Math.max(0, Math.round(a + b * Math.sin(i / 2.3) + ((i * 7) % 5)))
  const j = Array.from({ length: n }, (_, i) => ({ t: new Date((t0 + i * step) * 1000).toISOString(), succeeded: wave(i, 8, 6), failed: (i * 3) % 4, rejected: i % 9 === 0 ? 2 : 0, other: i > n - 3 ? 4 : 0 }))
  const v = Array.from({ length: n }, (_, i) => ({ t: j[i].t, vms: wave(i, 6, 4), vcpu: wave(i, 22, 12), boot_sec: 2 + ((i * 13) % 17) / 10, failed: 0 }))
  const tot = j.reduce((a, x) => a + x.succeeded + x.failed + x.other, 0)
  return { range, step_sec: step, jobs: j, vms: v,
    top_tenants: [['acme', 640, 22], ['nusa-labs', 301, 9], ['budi-dev', 88, 3], ['spam-farm', 40, 40]].map(([login, jobs, failed]) => ({ login, jobs, failed, minutes: jobs * 2.4 })),
    top_repos: repos.map((repo, i) => ({ repo, jobs: 300 - i * 41, failed: i * 3 })),
    totals: { jobs: tot, failed: j.reduce((a, x) => a + x.failed, 0), rejected: j.reduce((a, x) => a + x.rejected, 0), minutes: tot * 2.6, avg_boot_sec: 2.7, avg_wait_sec: 4.1 } }
}
const sum = (o) => Object.values(o).reduce((a, b) => a + b, 0)
const overview = () => ({
  hosts_by_status: { active: 2, draining: 1, unhealthy: 1 },
  vms_by_status: { running: 11, booting: 1, provisioning: 1 },
  jobs_by_status24h: { completed: 318, failed: 21, rejected: 6, running: 11, queued: 3 },
  pending_requests: 3, oldest_pending_sec: 18, avg_boot_sec1h: 2.7, failed_vms1h: 1, capacity_vcpu: 80, used_vcpu: 36,
  load: Array.from({ length: 49 }, (_, i) => ({ t: min((48 - i) * 30), vcpu: i === 48 ? 36 : Math.round(24 + 18 * Math.sin(i / 5) + ((i * 7) % 6)) })),
})
// Sama seperti server: repo privat hanya mengirim pemilik, status, dan waktu.
const isPrivate = (repo) => ['nusa-labs/ingest', 'budi-dev/portfolio'].includes(repo)
for (const j of jobs) j.private = isPrivate(j.repo)
const activeRunners = () => jobs.filter((j) => j.vm_id && j.status === 'running').map((j) => ({ owner: j.tenant, private: j.private, status: 'running', created_at: j.queued_at, started_at: j.started_at, ...(j.private ? {} : { job_id: j.id, repo: j.repo, workflow: j.workflow, name: j.name, label: j.label }) }))
// Armada besar untuk menguji tampilan: buka /?banyak=1000#/ (jumlah bebas), /?banyak=5000&pemilik=300#/ /?banyak=1000#/capacity, dan /dashboard?banyak=1000#/.
const manyRunners = (n, owners = 48) => Array.from({ length: n }, (_, i) => {
  const o = Math.floor(owners * ((i * 0.618) % 1) ** 2.2), owner = ['acme', 'budi-dev', 'nusa-labs', 'organisasi-dengan-nama-panjang-sekali'][o] ?? `tim-${o}`
  const start = min(0.3 - 14 * Math.log(1 - ((i * 0.7548) % 1) * 0.999)), priv = i % 10 < 3
  const [repo, workflow, name] = [['api', 'CI', 'test'], ['web', 'Rilis', 'lint'], ['mobile', 'Deploy', 'build'], ['pustaka-antarmuka-bersama', 'Pemeriksaan mingguan', 'test (ubuntu, node 24)']][i % 4]
  return { owner, private: priv, status: 'running', created_at: start, started_at: i % 40 ? start : null, ...(priv ? {} : { job_id: 900000 + i, repo: `${owner}/${repo}`, workflow, name, label: 'sky-runner-small' }) }
})
// Halaman daftar seperti newPage dan LivePage di internal/store/page.go.
const pageOf = (l, no, all = l.length) => { const page = Math.min(Math.max(1, +no || 1), Math.max(1, Math.ceil(l.length / 10))); return { items: l.slice((page - 1) * 10, page * 10), total: l.length, all, page, per_page: 10 } }
const has = (q, ...t) => t.join(' ').toLowerCase().includes((q ?? '').toLowerCase())
const start = (r) => r.started_at ?? r.created_at
const livePage = (l, sp) => {
  const by = sp.get('by') === 'repo' ? 'repo' : 'owner', pick = sp.get(by), q = sp.get('q')
  l = l.toSorted((a, b) => start(a).localeCompare(start(b)))
  const groups = Object.entries(Object.groupBy(l, (r) => r[by])).map(([name, g]) => ({ name, n: g.length, start: start(g[0]) })).sort((a, b) => b.n - a.n || a.name.localeCompare(b.name))
  return { ...pageOf(l.filter((r) => (!pick || r[by] === pick) && has(q, r.repo ?? r.owner, r.workflow, r.name, r.label)), sp.get('page'), l.length), hidden: l.filter((r) => r.private).length, oldest: l[0] ? start(l[0]) : null, groups: groups.slice(0, 100), group_count: groups.length }
}
const fleetOf = (all) => {
  const l = all.filter((h) => h.status !== 'revoked'), add = (x, f) => x.reduce((n, h) => n + f(h), 0)
  const down = l.filter((h) => h.status === 'unhealthy'), up = l.filter((h) => h.status !== 'unhealthy'), old = l.filter((h) => h.agent_version !== 'v0.5.1')
  const ready = (h) => h.images.some((i) => i.selected && i.version), open = up.filter((h) => h.status === 'active' && ready(h) && !h.upgrading)
  return { total: l.length, up: up.length, open: open.length, no_image: up.filter((h) => h.status === 'active' && !ready(h)).length, down: down.length, stale: old.length, vcpu: add(up, (h) => h.vcpu), used_vcpu: add(up, (h) => h.used_vcpu), open_vcpu: add(open, (h) => h.vcpu), free_vcpu: add(open, (h) => h.vcpu - h.used_vcpu), first_down: down[0] ?? null, first_stale: old[0] ?? null, top: l.toSorted((a, b) => (b.status === 'unhealthy') - (a.status === 'unhealthy') || b.used_vcpu / b.vcpu - a.used_vcpu / a.vcpu).slice(0, 6), images: [...new Set(l.flatMap((h) => h.images.filter((i) => i.selected).map((i) => i.id)))] }
}
// ?banyak: daftar lain ikut panjang, dibuat sekali.
const more = {
  hosts: Array.from({ length: 180 }, (_, i) => ({ ...hosts[0], id: 'h-banyak-' + i, name: `node-${String(i + 1).padStart(3, '0')}`, agent_version: 'v0.5.1', used_vcpu: (i * 7) % 33, active_vms: (i * 3) % 12, status: i % 60 === 9 ? 'unhealthy' : 'active' })),
  tenants: Array.from({ length: 260 }, (_, i) => ({ ...tenants[2], installation_id: 12000000 + i, login: `tim-${i + 1}`, jobs_today: (i * 13) % 200, suspended: i % 17 === 5 })),
  users: Array.from({ length: 340 }, (_, i) => ({ id: 100 + i, email: `orang${i + 1}@contoh.com`, role: i % 20 ? 'user' : 'admin', has_password: i % 5 > 0, disabled: i % 11 === 3, created_at: min(3000), last_login: i % 4 ? min(i * 9) : null, tenants: i % 3 })),
  invites: Array.from({ length: 24 }, (_, i) => ({ id: 100 + i, email: `undangan${i + 1}@contoh.com`, role: 'user', expires_at: min(-9000), created_at: min(i) })),
  repos: Array.from({ length: 640 }, (_, i) => ({ full_name: `budi-dev/layanan-${String(i + 1).padStart(3, '0')}`, private: i % 3 === 0, selected: i % 40 === 0 })),
}
const manyCapacity = { total: { vcpu: 6144, memory_mib: 25165824, disk_gib: 491520 }, used: { vcpu: 4212, memory_mib: 17252352, disk_gib: 84240 }, running: 1000, queued: 1284 }
// Keadaan tiap server untuk halaman publik, tanpa nama.
const publicServers = (l) => l.map((h) => ({ status: h.status === 'unhealthy' ? 'down' : h.active_vms ? 'running' : 'idle', vms: h.active_vms, vcpu: h.vcpu, used_vcpu: h.used_vcpu, memory_mib: h.memory_mib, used_memory_mib: h.used_memory_mib }))
const logOf = (j) => {
  const done = !!j.completed_at, bad = j.conclusion === 'failure'
  const names = ['Set up job', 'Run actions/checkout@v4', 'Pasang dependensi', 'Jalankan tes', 'Complete job']
  const steps = j.started_at ? names.map((name, i) => { const s = done || i < 3 ? 'completed' : i === 3 ? 'in_progress' : 'queued'; return { number: i + 1, name, status: s, conclusion: s !== 'completed' ? '' : bad && i === 3 ? 'failure' : 'success', started_at: s === 'queued' ? null : j.started_at, completed_at: s === 'completed' ? new Date(+new Date(j.started_at) + (i + 1) * 7000).toISOString() : null } }) : []
  const at = (i) => new Date(+new Date(j.started_at) + i * 400).toISOString().replace('Z', '0000Z ')
  const text = ['Current runner version: 2.330.0', '##[group]Operating System', 'Ubuntu', '24.04.1', '##[endgroup]', '##[group]Run npm ci', '##[command]npm ci', '\x1b[32madded 214 packages\x1b[0m in 6s', '##[endgroup]', '##[command]npm test', ...Array.from({ length: 60 }, (_, i) => `ok ${i + 1} - kasus uji <nomor> ${i + 1}`), ...(bad ? ['not ok 61 - total harus 10, didapat 9', '##[error]Process completed with exit code 1.'] : ['# pass 60', '# fail 0'])]
  return { steps, log: done ? text.map((t, i) => at(i) + t).join('\n') + '\n' : '', ready: done, truncated: false }
}
const vmsFor = (j) => j.vm_id ? [{ id: j.vm_id, host: j.host, status: j.status === 'running' ? 'running' : 'destroyed', failure_reason: j.status === 'failed' ? 'job timeout' : '', created_at: j.queued_at, booted_at: j.started_at, started_at: j.started_at, stopped_at: j.completed_at }] : []

const boxes = [
  { id: 'sb-abcdefgh23456777', name: 'coba-1', owner: 'octo@contoh.com', host_id: 'h-q7k2m9x4', host: 'kvm-sg-01', image: 'linux-x64', vcpu: 2, memory_mib: 4096, disk_gib: 20, status: 'running', ports: [{ port: 3000, url: 'https://contoh-kata-acak-saja.trycloudflare.com' }], created_at: min(95), idle_hours: 4, sleep_at: min(-145) },
  { id: 'sb-lain', name: 'belajar-k8s', owner: 'sari@contoh.com', host_id: 'h-b3n8t1v6', host: 'kvm-sg-02', image: 'linux-arm64', vcpu: 4, memory_mib: 8192, disk_gib: 40, status: 'sleeping', ports: [], created_at: min(6000), idle_hours: 1, wake_error: 'boot: guest tidak menjawab', backup_at: min(5000), backup_old: true, backup_error: 'S3 PUT: 403 Forbidden AccessDenied', delete_at: min(-4000) },
  { id: 'sb-tidur', name: 'proyek-lama', owner: 'octo@contoh.com', host_id: 'h-b3n8t1v6', host: 'kvm-sg-02', image: 'linux-x64', vcpu: 1, memory_mib: 2048, disk_gib: 10, status: 'sleeping', ports: [], created_at: min(9000), idle_hours: 4, host_gone: true, backup_at: min(300), backup_old: true, delete_at: min(-7000) },
  { id: 'sb-baru', name: 'uji-nginx', owner: 'orang-dengan-email-panjang@contoh.com', host_id: 'h-q7k2m9x4', host: 'kvm-sg-01', image: 'linux-x64', vcpu: 1, memory_mib: 2048, disk_gib: 10, status: 'booting', ports: [], created_at: min(0), idle_hours: 1 },
]
const boxSet = { vcpu: 16, memory_mib: 32768, disk_gib: 200, per_user: 3, sleep_days: 7, durations: [{ hours: 1, off: false }, { hours: 4, off: false }, { hours: 12, off: false }, { hours: 24, off: true }],
  sizes: [{ name: 'small', vcpu: 1, memory_mib: 2048, disk_gib: 10, off: false }, { name: 'medium', vcpu: 2, memory_mib: 4096, disk_gib: 20, off: false }, { name: 'large', vcpu: 4, memory_mib: 8192, disk_gib: 40, off: true }] }
const devices = [{ id: 1, device: 'laptop-kantor', created_at: min(9000), last_used_at: min(33), expires_at: min(-30000) }]
// Terminal palsu: menampilkan prompt dan mengulang ketikan. Bingkai pendek saja, cukup untuk melihat tampilannya.
function fakeShell(req, socket) {
  if (!req.url.endsWith('/terminal')) return
  const key = createHash('sha1').update(req.headers['sec-websocket-key'] + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64')
  socket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${key}\r\n\r\n`)
  const say = (s) => { const b = Buffer.from(s); socket.write(Buffer.concat([b.length < 126 ? Buffer.from([0x82, b.length]) : Buffer.from([0x82, 126, b.length >> 8, b.length & 255]), b])) }
  const ps = '\x1b[1;32mrunner@sandbox\x1b[0m:\x1b[1;34m~\x1b[0m$ '
  say(ps + 'docker run -d -p 3000:80 nginx\r\nUnable to find image \'nginx:latest\' locally\r\n\x1b[33mlatest: Pulling from library/nginx\x1b[0m\r\n4f1c0c7a1d6e\r\n' + ps)
  socket.on('error', () => {}).on('data', (b) => {
    if ((b[0] & 15) === 8) return socket.end()
    const n = b[1] & 127, mask = b.subarray(2, 6), d = Buffer.from(b.subarray(6, 6 + n).map((x, i) => x ^ mask[i % 4]))
    if (n < 126 && d[0] === 100) say(d.subarray(3).toString().replace(/\r/g, '\r\n' + ps).replace(/\x7f/g, '\b \b'))
  })
}

export function mockApi(opts = {}) {
  let authed = opts.initial !== 'login'
  let role = ['user', 'baru'].includes(opts.initial) ? 'user' : 'admin'
  let needsSetup = opts.initial === 'setup'
  let openSignup = false
  let configured = opts.github !== 'off'
  const send = (res, code, body) => { res.statusCode = code; res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(body)) }
  return {
    name: 'sky-mock-api',
    configureServer(server) {
      server.httpServer?.on('upgrade', fakeShell)
      server.middlewares.use(async (req, res, next) => {
        if (!req.url.startsWith('/api/v1')) return next()
        const url = new URL(req.url, 'http://x')
        const p = url.pathname.replace('/api/v1', '')
        let body = ''
        for await (const c of req) body += c
        const m = req.method
        const many = (req.headers.referer ?? '').match(/\?banyak(?:=(\d+))?/)
        // /?sepi#/ dan /dashboard?sepi#/: tidak ada runner yang hidup.
        const quiet = (req.headers.referer ?? '').includes('?sepi')
        await new Promise((r) => setTimeout(r, 120))
        if (quiet && /^\/(runners|(me\/)?running)$/.test(p)) return send(res, 200, livePage([], url.searchParams))
        if (p === '/state') return send(res, 200, { needs_setup: needsSetup, version: '0.3.1', authenticated: authed && !needsSetup, github_link: true, open_signup: openSignup, github_signin: openSignup, forge_link: ['gitlab', 'gitea'], forge_signin: openSignup ? ['gitlab', 'gitea'] : [], ...(authed && !needsSetup ? { user: role === 'user' ? { id: 3, email: 'octo@contoh.com', role, github_login: opts.initial === 'baru' ? '' : 'octocat', logins: glLinked && opts.initial !== 'baru' ? { gitlab: 'octo-gl' } : {}, avatar: '' } : { id: 1, email: 'admin@contoh.com', role }, connected: configured, ...(role === 'admin' ? { agent_version: 'v0.5.1' } : {}), update: { current: '0.3.1', latest: { version: '0.3.2', name: 'v0.3.2' }, available: true } } : {}) })
        if (p === '/invite/lookup') return JSON.parse(body || '{}').token === 'mock-token' ? send(res, 200, { email: 'baru@contoh.com' }) : send(res, 404, { error: 'Undangan tidak berlaku atau sudah kedaluwarsa. Minta admin mengirim ulang.' })
        if (p === '/invite/accept') { authed = true; return send(res, 200, { ok: true }) }
        if (p === '/setup') { needsSetup = false; authed = true; return send(res, 200, { ok: true }) }
        if (p === '/login') { authed = true; return send(res, 200, { ok: true }) }
        if (p === '/logout') { authed = opts.initial !== 'login'; // Keluar tidak mengunci tampilan; halaman masuk ada di MOCK=login
          return send(res, 200, { ok: true }) }
        const sp = url.searchParams, q = sp.get('q'), at = sp.get('page')
        const big = (k, l) => (many ? [...l, ...more[k]] : l)
        const allHosts = big('hosts', hosts), allTenants = big('tenants', tenants)
        const running = (l) => livePage(many ? manyRunners(+(many[1] ?? 1000), 48).map((r, i) => ({ ...r, private: false, job_id: 900000 + i, repo: r.repo ?? r.owner + '/rahasia', workflow: r.workflow ?? 'CI', name: r.name ?? 'test', label: 'sky-runner-small' })) : l.filter((j) => j.status === 'running').map((j) => ({ owner: j.tenant, private: false, status: j.status, created_at: j.queued_at, started_at: j.started_at, job_id: j.id, repo: j.repo, workflow: j.workflow, name: j.name, label: j.label })), sp)
        // ?server=1000 mengganti jumlah server di datacenter.
        const want = req.headers.referer?.match(/server=(\d+)/)
        const servers = publicServers(want ? Array.from({ length: +want[1] }, (_, i) => ({ ...hosts[0], active_vms: (i * 3) % 12, used_vcpu: (i * 3) % 12 ? 2 + ((i * 7) % 31) : 0, status: i % 29 === 9 ? 'unhealthy' : 'active' })) : allHosts)
        if (many && p === '/capacity') return send(res, 200, { ...manyCapacity, servers })
        if (p === '/capacity') { const live = hosts.filter((h) => h.status === 'active'); const add = (k) => live.reduce((n, h) => n + h[k], 0); return send(res, 200, { total: { vcpu: add('vcpu'), memory_mib: add('memory_mib'), disk_gib: add('disk_gib') }, used: { vcpu: add('used_vcpu'), memory_mib: add('used_memory_mib'), disk_gib: 420 }, running: add('active_vms'), queued: jobs.filter((j) => j.status === 'queued').length, servers }) }
        if (p === '/runners') return send(res, 200, livePage(many ? manyRunners(+(many[1] ?? 1000), +(req.headers.referer.match(/pemilik=(\d+)/)?.[1] ?? 48)) : activeRunners(), sp))
        if (!authed) return send(res, 401, { error: 'belum masuk' })
        if (p === '/me') return send(res, 200, { user: { id: 3, email: 'octo@contoh.com', role, github_login: opts.initial === 'baru' ? '' : 'octocat', logins: glLinked && opts.initial !== 'baru' ? { gitlab: 'octo-gl' } : {} }, installations: opts.initial === 'baru' ? [] : [...(glLinked ? [{ ...tenants[2], installation_id: 4503599627370600, login: 'octo-gl', type: 'User', provider: 'gitlab', suspended: false, repo_mode: 'selected', repo_count: glRepos.filter((r) => r.selected).length }] : [])].concat(tenants.slice(2, 3).concat(tenants.slice(0, 1)).map((t) => ({ ...t, repo_mode: t.login === 'budi-dev' ? myMode : t.repo_mode, repo_count: t.login === 'budi-dev' ? myRepos.filter((r) => r.selected).length : t.repo_count }))), app_ready: true, hosts_ready: true, install_url: 'https://github.com/apps/skyxrunner/installations/new' })
        if (p === '/me/logins/gitlab' && m === 'DELETE') { glLinked = false; return send(res, 200, { ok: true }) }
        if (p.startsWith('/me/installations/4503599627370600/repos')) {
          const r = glRepos.find((r) => String(r.id) === p.split('/')[5])
          if (r?.id === 705 && m === 'PUT') return send(res, 400, { error: 'Anda harus Maintainer atau Owner di project ini' })
          if (r) { r.selected = m === 'PUT'; return send(res, 200, { ok: true }) }
          const on = glRepos.filter((r) => r.selected).length
          return send(res, 200, { ...pageOf(glRepos.filter((r) => has(q, r.full_name) && (!sp.get('allowed') || r.selected)), at, glRepos.length), mode: 'selected', selected: on })
        }
        if (p === '/me/labels') return send(res, 200, labelRows.filter((l) => l.enabled))
        const mine = opts.initial === 'baru' ? [] : jobs.filter((j) => ['acme', 'budi-dev'].includes(j.tenant))
        if (p === '/me/running') return send(res, 200, running(mine))
        if (p === '/me/jobs') {
          const [st, repo, page] = ['status', 'repo', 'page'].map((k) => url.searchParams.get(k) || '')
          const is = { running: (j) => ['running', 'queued'].includes(j.status), success: (j) => j.conclusion === 'success', failed: (j) => j.conclusion === 'failure', rejected: (j) => j.status === 'rejected' }
          const hit = mine.filter((j) => (!st || is[st]?.(j)) && (!repo || j.repo === repo))
          const { items, ...pg } = pageOf(hit, page, mine.length)
          return send(res, 200, { jobs: items, ...pg, running: mine.filter(is.running).length, per_page: 10, repos: [...new Set(mine.map((j) => j.repo))].sort() })
        }
        if (p.startsWith('/me/jobs/')) { const j = mine.find((x) => String(x.id) === p.slice(9)); return j ? send(res, 200, { job: { ...j, url: 'https://github.com/' + j.repo + '/actions/runs/' + j.run_id }, vms: vmsFor(j) }) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (/^\/me\/installations\/\d+\/repos$/.test(p)) {
          const l = big('repos', myRepos), chosen = () => l.filter((r) => r.selected)
          if (m === 'PUT') { const b = JSON.parse(body || '{}'); myMode = b.mode; if (b.mode === 'selected') for (const r of l) r.selected = b.add.includes(r.full_name) || (r.selected && !b.remove.includes(r.full_name)); return send(res, 200, { ok: true, mode: b.mode, count: b.mode === 'all' ? 0 : chosen().length }) }
          return send(res, 200, { ...pageOf(l.filter((r) => has(q, r.full_name) && (!sp.get('allowed') || myMode === 'all' || r.selected)), at, l.length), mode: myMode, selected: chosen().length })
        }
        if (p === '/stats') return send(res, 200, stats(url.searchParams.get('range') || '24h'))
        if (p === '/limits' && m === 'GET') return send(res, 200, { limits: glob, keys: Object.keys(glob) })
        if (p === '/limits' && m === 'PUT') { Object.assign(glob, JSON.parse(body || '{}').limits); for (const t of tenants) sync(t); return send(res, 200, { limits: glob, keys: Object.keys(glob) }) }
        if (p === '/sandboxes' && m === 'GET') { const u = (k) => boxes.reduce((n, b) => n + (b.status === 'sleeping' && k !== 'disk_gib' ? 0 : b[k]), 0); return send(res, 200, { ...pageOf((many ? Array.from({ length: +(many[1] ?? 40) }, (_, i) => ({ ...boxes[i % boxes.length], id: 'sb-' + i, name: 'coba-' + i })) : boxes).filter((b) => has(q, b.name, b.owner, b.host)).map((b) => ({ ...b, ports: b.ports.length })), at, boxes.length), settings: boxSet, used: { vcpu: u('vcpu'), memory_mib: u('memory_mib'), disk_gib: u('disk_gib') }, capacity: { vcpu: 88, memory_mib: 360448, disk_gib: 5000 }, ready_hosts: 2, hosts: 4, backups: true }) }
        if (p === '/sandboxes/settings') return send(res, 200, Object.assign(boxSet, JSON.parse(body || '{}')))
        if (p === '/me/sandboxes' && m === 'GET') return send(res, 200, { items: boxes.filter((b) => b.owner === 'octo@contoh.com'), enabled: !!boxSet.vcpu, per_user: boxSet.per_user, sleep_days: boxSet.sleep_days, max_ports: 3, oses: [{ id: 'ubuntu', ready: true }, { id: 'debian', ready: !many }], hours: boxSet.durations.filter((s) => !s.off || role === 'admin').map((s) => s.hours), forever: role === 'admin', sizes: boxSet.sizes.filter((s) => !s.off || role === 'admin') })
        if (p === '/me/sandboxes') { const b = JSON.parse(body || '{}'); if (boxes.some((x) => x.name === b.name)) return send(res, 409, { error: 'Nama ini sudah dipakai sandbox Anda yang lain.' }); const x = { ...boxes[0], ...boxSet.sizes.find((s) => s.name === b.size), id: 'sb-' + Date.now().toString(36), name: b.name, image: b.os === 'debian' ? 'debian-x64' : 'linux-x64', status: 'booting', ports: [], created_at: min(0), idle_hours: b.hours < 0 ? null : b.hours, sleep_at: b.hours < 0 ? null : min(-60 * b.hours) }; boxes.unshift(x); setTimeout(() => (x.status = 'running'), 3000); return send(res, 201, x) }
        if (/sandboxes\/[^/]+\/pause$/.test(p)) { const b = boxes.find((x) => p.includes('/' + x.id + '/')); if (b) Object.assign(b, { status: 'sleeping', paused: true, waking: false, ports: [], sleep_at: null }); return send(res, b ? 200 : 404, { ok: !!b }) }
        if (/sandboxes\/[^/]+\/restore$/.test(p)) { const b = boxes.find((x) => p.includes('/' + x.id + '/')); Object.assign(b, { backup_old: false, waking: true }); setTimeout(() => Object.assign(b, { status: 'running', waking: false, host_gone: false, delete_at: null, sleep_at: min(-240) }), 4000); return send(res, 200, { ok: true }) }
        if (/^\/(me\/)?sandboxes\/./.test(p)) { const [, id, act, port] = p.match(/sandboxes\/([^/]+)\/?(\w*)\/?(\d*)/), b = boxes.find((x) => x.id === id); if (!b) return send(res, 404, { error: 'tidak ditemukan' })
          if (act === 'wake') { if (!b.waking && b.status === 'sleeping') { b.waking = true; setTimeout(() => Object.assign(b, { status: 'running', waking: false, sleep_at: min(-60 * b.idle_hours) }), 6000) } }
          else if (act === 'ports') { await new Promise((r) => setTimeout(r, 1200)); if (m === 'POST' && port === '7777') return send(res, 409, { error: 'Cloudflare tidak menjawab. Coba lagi sebentar lagi.' }); b.ports = m === 'DELETE' ? b.ports.filter((x) => x.port !== +port) : [...b.ports, { port: +port, url: `https://alamat-acak-port-${port}.trycloudflare.com` }] }
          else boxes.splice(boxes.indexOf(b), 1)
          return send(res, 200, { ok: true }) }
        if (p === '/me/cli') return send(res, 200, { items: devices })
        if (p.startsWith('/me/cli/login/')) return p.endsWith('/HABIS') ? send(res, 404, { error: 'tidak ditemukan' }) : send(res, 200, { device: 'laptop-kantor' })
        if (p.startsWith('/me/cli/')) { devices.length = 0; return send(res, 200, { ok: true }) }
        if (p === '/labels' && m === 'GET') return send(res, 200, labelRows)
        if (p === '/labels' && m === 'POST') { const b = JSON.parse(body || '{}'); if (labelRows.some((r) => r.name === b.name)) return send(res, 409, { error: `label "${b.name}" sudah ada` }); labelRows.push(b); return send(res, 201, { ok: true }) }
        if (p.startsWith('/labels/')) { const i = labelRows.findIndex((r) => r.name === decodeURIComponent(p.slice(8))); if (m === 'DELETE') { if (labelRows.length < 2) return send(res, 409, { error: 'harus tersisa minimal satu label' }); labelRows.splice(i, 1) } else labelRows[i] = JSON.parse(body || '{}'); return send(res, 200, { ok: true }) }
        if (p.startsWith('/logs/')) { const j = jobs.find((x) => String(x.id) === p.slice(6)); return j && (!j.private || ['budi-dev'].includes(j.tenant)) ? send(res, 200, { ...logOf(j), job: { ...j, url: 'https://github.com/' + j.repo + '/actions/runs/' + j.run_id } }) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (p === '/notifications') return (() => { const l = role === 'user' ? userNotes : adminNotes, all = Array.from({ length: many ? 74 : l.length }, (_, i) => ({ id: i + 1, ...l[i % l.length], created_at: min(5 + i * 35) })); return send(res, 200, { ...pageOf(all.map((n, i) => ({ ...n, unread: i < notesUnread })), at), unread: notesUnread, seen_at: min(notesUnread ? 50 : 0) }) })()
        if (p === '/notifications/read') { notesUnread = 0; return send(res, 200, { ok: true }) }
        if (role === 'user') return send(res, 403, { error: 'hanya untuk admin' })
        if (p === '/invites') return send(res, 200, pageOf(big('invites', invites).filter((i) => has(q, i.email)), at))
        if (p === '/users/invite') { const b = JSON.parse(body || '{}'); invites.unshift({ id: Date.now() % 1e6, email: b.email, role: b.role || 'user', expires_at: min(-10080), created_at: min(0) }); return send(res, 201, { email: b.email, sent: false, link: 'http://localhost:5173/#/invite/mock-token', error: 'SMTP belum diatur.' }) }
        if (p.startsWith('/invites/') && m === 'DELETE') { invites.splice(0, 1); return send(res, 200, { ok: true }) }
        if (p === '/users' && m === 'GET') { const l = big('users', users).filter((u) => u.role === sp.get('role')); return send(res, 200, pageOf(l.filter((u) => has(q, u.email, u.github_login)), at, l.length)) }
        if (p === '/users' && m === 'POST') { const b = JSON.parse(body || '{}'); users.push({ id: users.length + 1, email: b.email, role: b.role || 'user', has_password: true, disabled: false, created_at: min(0), tenants: 0 }); return send(res, 201, { ok: true }) }
        if (p.startsWith('/users/')) { const u = users.find((x) => String(x.id) === p.slice(7)); if (m === 'DELETE') users.splice(users.indexOf(u), 1); else { const b = JSON.parse(body || '{}'); if (b.role) u.role = b.role; else u.disabled = b.disabled } return send(res, 200, { ok: true }) }
        if (p === '/signup') { openSignup = JSON.parse(body || '{}').open; return send(res, 200, { open: openSignup }) }
        if (p === '/github/oauth') return send(res, 200, { ok: true })
        if (p === '/overview') return send(res, 200, { ...overview(), fleet: fleetOf(allHosts) })
        if (/^\/hosts\/[^/]+$/.test(p) && m === 'DELETE') { const i = hosts.findIndex((h) => h.id === p.slice(7)); if (i >= 0) hosts.splice(i, 1); return send(res, 200, { ok: true }) }
        if (p.startsWith('/host-usage/')) return send(res, 200, usage(p.split('/')[2], sp.get('range')))
        if (p === '/hosts' && m === 'GET') { const s = sp.get('sort'); return send(res, 200, pageOf(allHosts.filter((h) => has(q, h.name)).toSorted((a, b) => s === 'load' ? b.used_vcpu / b.vcpu - a.used_vcpu / a.vcpu : s === 'beat' ? b.last_heartbeat.localeCompare(a.last_heartbeat) : a.name.localeCompare(b.name)), at, allHosts.length)) }
        if (/^\/hosts\/[^/]+$/.test(p) && m === 'GET') { const h = allHosts.find((x) => x.id === p.slice(7)), l = jobs.filter((j) => j.host === h?.name); return h ? send(res, 200, { host: h, active: l.filter((j) => ['running', 'queued'].includes(j.status)), recent: l.slice(0, 6) }) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (p === '/hosts' && m === 'POST') return send(res, 200, { id: 'jt-demo', command: 'curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --controller https://runner.contoh.com --join srj_demo0123456789', register_command: 'sudo sky-agent register --controller https://runner.contoh.com --join srj_demo0123456789 && sudo systemctl restart sky-agent', expires_in: 3600 })
        if (p.startsWith('/hosts/join/')) return send(res, 200, { state: 'waiting', host_name: '' })
        if (/^\/hosts\/[^/]+\/upgrade$/.test(p)) {
          const h = hosts.find((x) => x.id === p.split('/')[2]); h.upgrading = m === 'POST'
          // Pura-pura: VM selesai setelah 6 detik, agent terpasang 4 detik kemudian.
          if (h.upgrading) setTimeout(() => { if (h.upgrading) { Object.assign(h, { active_vms: 0, used_vcpu: 0, used_memory_mib: 0, used_disk_gib: 0 }); setTimeout(() => Object.assign(h, { upgrading: false, agent_version: 'v0.5.1' }), 4000) } }, 6000)
          return send(res, 200, { ok: true })
        }
        if (/^\/hosts\/[^/]+\/disks$/.test(p)) {
          const h = hosts.find((x) => x.id === p.split('/')[2]), want = JSON.parse(body || '{}').disks
          for (const x of h.disks) if (x.selected !== want.includes(x.path)) { x.selected = !x.selected; if (x.selected && !x.ready) setTimeout(() => (x.ready = true), 6000) }
          h.disks = h.disks.filter((x) => !x.missing || x.selected)
          h.disk_gib = h.disks.filter((x) => x.selected).reduce((n, x) => n + x.vm_gib, 0)
          return send(res, 200, { ok: true })
        }
        if (/^\/hosts\/[^/]+\/images$/.test(p)) {
          const want = JSON.parse(body).images
          for (const x of hosts.find((h) => h.id === p.split('/')[2]).images) {
            x.selected = want.includes(x.id)
            if (x.selected) delete x.remove_at
            else if (x.version) x.remove_at = min(-60)
            // Pura-pura mengunduh 5 detik.
            if (x.selected && !x.version) { x.downloading = true; setTimeout(() => Object.assign(x, { downloading: false, version: x.selected ? 'image-v0.5.0' : '' }), 5000) }
          }
          return send(res, 200, { ok: true })
        }
        if (/^\/hosts\/[^/]+\/(revoke|drain|undrain)$/.test(p)) {
          const [, , id, act] = p.split('/'); const h = hosts.find((x) => x.id === id)
          if (h) h.status = act === 'revoke' ? 'revoked' : act === 'drain' ? 'draining' : 'active'
          return send(res, 200, { ok: true })
        }
        if (p === '/running') return send(res, 200, running(jobs))
        if (p === '/jobs') {
          const l = many ? Array.from({ length: 4200 }, (_, i) => ({ ...jobs[i % 42], id: 48210 - i })) : jobs, s = sp.get('status')
          const counts = Object.fromEntries(['running', 'queued', 'completed', 'failed', 'rejected'].map((k) => [k, l.filter((j) => j.status === k).length]))
          return send(res, 200, { ...pageOf(l.filter((j) => (!s || j.status === s) && has(q, j.id, j.repo, j.label, j.host, j.workflow, j.name)), at, l.length), counts })
        }
        if (p.startsWith('/jobs/')) { const j = jobs.find((x) => String(x.id) === p.slice(6)); return j ? send(res, 200, { job: { ...j, url: (j.provider ? 'https://git.contoh.com/' : 'https://github.com/') + j.repo + '/actions/runs/' + j.run_id }, vms: vmsFor(j) }) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (p === '/tenants') return send(res, 200, pageOf(allTenants.filter((t) => has(q, t.login)).toSorted((a, b) => a.login.localeCompare(b.login)), at, allTenants.length))
        if (p === '/tenants/alerts') return send(res, 200, pageOf(allTenants.filter((t) => t.suspended || (t.max_jobs && t.jobs_today / t.max_jobs >= 0.9) || (t.max_minutes && t.minutes_today / t.max_minutes >= 0.9)), 1))
        if (p.startsWith('/tenants/') && m === 'GET') { const t = allTenants.find((x) => String(x.installation_id) === p.slice(9)); return t ? send(res, 200, t) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (p.startsWith('/tenants/') && m === 'PATCH') {
          const t = tenants.find((x) => String(x.installation_id) === p.slice(9)); const b = JSON.parse(body || '{}')
          if (t) { if ('suspended' in b) t.suspended = b.suspended; if ('allow_fork_jobs' in b) t.allow_fork_jobs = b.allow_fork_jobs; for (const [k, o] of Object.entries(b.limits ?? {})) { if (o.mode === 'inherit') delete t.overrides[k]; else t.overrides[k] = L(o.mode === 'custom', o.value) } sync(t) }
          return send(res, 200, { ok: true })
        }
        if (p === '/forges' && m === 'GET') return send(res, 200, { forges, apps: appRows() })
        if (p.startsWith('/forges/apps/')) {
          const kind = p.slice(13), b = JSON.parse(body || '{}')
          if (b.client_secret === 'salah') return send(res, 400, { error: 'GitLab menolak Client ID atau Client secret' })
          apps = { ...apps, [kind]: m === 'DELETE' ? null : { base_url: b.base_url, client_id: b.client_id } }
          return send(res, 200, { ok: true })
        }
        if (p === '/forges' && m === 'POST') {
          const b = JSON.parse(body)
          if (b.token === 'salah') return send(res, 400, { error: 'GitLab menolak token. Scope yang dibutuhkan: api' })
          const id = 4503599627370497 + forges.length
          forges = [...forges, { id, kind: b.kind, base_url: b.base_url, owner: b.owner, webhook_secret: 'contoh-rahasia', webhook_url: 'https://runner.contoh.com/webhook/' + id, broken: false }]
          return send(res, 200, { id })
        }
        if (p.startsWith('/forges/') && m === 'DELETE') { forges = forges.filter((f) => String(f.id) !== p.slice(8)); return send(res, 200, { ok: true }) }
        if (p === '/github' && m === 'GET') return send(res, 200, { status: configured ? { configured: true, app_id: 1048213, slug: 'skyxrunner', oauth_configured: false } : { configured: false }, homepage_url: 'https://runner.contoh.com', webhook_url: 'https://runner.contoh.com/webhook', callback_url: 'https://runner.contoh.com/auth/github/callback', webhook_secret: 'Qk3v9mXr2LzP0aTnY7uWc1HbEj5sD8fG', public_reachable: true, ...(configured ? { install_url: 'https://github.com/apps/skyxrunner/installations/new' } : {}) })
        if (p === '/github' && m === 'PUT') { configured = true; return send(res, 200, { ok: true, slug: 'skyxrunner' }) }
        if (p === '/updates') return send(res, 200, { enabled: true, current: '0.3.1', status: { current: '0.3.1', latest: { version: 'v0.3.2', name: 'v0.3.2', notes: 'Perbaikan: agent gagal start karena /run/netns belum ada.', url: 'https://github.com/UnknowUser0/sky-runner/releases', published_at: min(300) }, available: true, checked_at: min(12) } })
        send(res, 404, { error: 'tidak ditemukan' })
      })
    },
  }
}
