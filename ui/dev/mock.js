// API palsu untuk `bun run dev`: mengisi UI dengan data armada contoh tanpa
// controller/Postgres. Hanya dipakai saat pengembangan, tidak ikut build produksi.
const min = (n) => new Date(Date.now() - n * 60_000).toISOString()
const sec = (n) => new Date(Date.now() - n * 1000).toISOString()

const hosts = [
  { id: 'h-q7k2m9x4', name: 'kvm-sg-01', status: 'active', vcpu: 32, memory_mib: 128000, disk_gib: 1800, agent_version: 'v0.5.1', last_heartbeat: sec(4), active_vms: 7, used_vcpu: 22, used_memory_mib: 90112,
    info: { hostname: 'kvm-sg-01', os: 'Ubuntu 24.04.1 LTS', kernel: '6.8.0-45-generic', arch: 'amd64', cpu_model: 'AMD EPYC 7543 32-Core Processor', cpu_threads: 36, kvm: true, memory_total_mib: 131072, disk_total_gib: 1900, disk_free_gib: 1640, uptime_sec: '1234567' } },
  { id: 'h-b3n8t1v6', name: 'kvm-sg-02', status: 'active', vcpu: 32, memory_mib: 128000, disk_gib: 1800, agent_version: 'v0.5.0', can_upgrade: true, last_heartbeat: sec(7), active_vms: 3, used_vcpu: 10, used_memory_mib: 40960 },
  { id: 'h-d5w0j2c8', name: 'kvm-jkt-01', status: 'draining', vcpu: 16, memory_mib: 64000, disk_gib: 900, agent_version: 'v0.4.6', last_heartbeat: sec(9), active_vms: 1, used_vcpu: 4, used_memory_mib: 16384 },
  { id: 'h-z9p4r7s1', name: 'lab-bandung', status: 'unhealthy', vcpu: 8, memory_mib: 32000, disk_gib: 500, agent_version: 'v0.4.6', last_heartbeat: min(42), active_vms: 0, used_vcpu: 0, used_memory_mib: 0 },
]
// kvm-sg-01 menjalankan keduanya, kvm-sg-02 host ARM, sisanya agent lama yang hanya mengenal x64.
const image = (id, o = {}) => ({ id, version: '', selected: false, emulated: false, blocked: '', ...o })
const old = 'Agent di host ini belum mendukung pilihan image. Upgrade agent dulu.'
hosts[0].images = [image('linux-x64', { selected: true, version: 'image-v0.5.0' }), image('linux-arm64', { selected: true, version: 'image-v0.5.0', emulated: true })]
hosts[1].images = [image('linux-x64', { blocked: 'Host ini tidak bisa menjalankan image x64.' }), image('linux-arm64', { selected: true, version: 'image-v0.5.0' })]
for (const h of hosts.slice(2)) h.images = [image('linux-x64', { selected: true, version: 'image-v0.5.0' }), image('linux-arm64', { emulated: true, blocked: old })]
const labels = ['sky-runner-small', 'sky-runner-medium', 'sky-runner-large']
const repos = ['acme/api', 'acme/web', 'acme/mobile', 'budi-dev/portfolio', 'nusa-labs/ingest', 'nusa-labs/dashboard']
const statuses = ['running', 'running', 'running', 'queued', 'completed', 'completed', 'completed', 'completed', 'failed', 'rejected', 'completed']
const spec = { 'sky-runner-small': [2, 4096, 20], 'sky-runner-medium': [4, 8192, 40], 'sky-runner-large': [8, 16384, 80] }
const jobs = Array.from({ length: 42 }, (_, i) => {
  const status = statuses[i % statuses.length]
  const q = 2 + i * 7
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
    reject_reason: status === 'rejected' ? 'ukuran VM melebihi batas 4 vCPU' : '',
    vm_id: status === 'queued' || status === 'rejected' ? '' : `vm-${(48210 - i).toString(36)}`,
    host: status === 'queued' || status === 'rejected' ? '' : hosts[i % 3].name,
    queued_at: min(q),
    started_at: status === 'queued' || status === 'rejected' ? null : min(q - 0.4),
    completed_at: done ? min(Math.max(q - 3 - (i % 9), 0.2)) : null,
  }
})
const tenants = [
  { installation_id: 11820001, login: 'acme', type: 'Organization', suspended: false, allow_fork_jobs: false, active_vms: 9, max_parallel: 16, jobs_today: 143, max_jobs: 500, minutes_today: 812.4, max_minutes: 2400, max_timeout: 120, runner_group_id: 1 },
  { installation_id: 11820002, login: 'nusa-labs', type: 'Organization', suspended: false, allow_fork_jobs: false, active_vms: 2, max_parallel: 8, jobs_today: 61, max_jobs: 200, minutes_today: 188, max_minutes: 600, max_timeout: 60, runner_group_id: 1 },
  { installation_id: 11820003, login: 'budi-dev', type: 'User', suspended: false, allow_fork_jobs: false, active_vms: 0, max_parallel: 4, jobs_today: 12, max_jobs: 200, minutes_today: 34.5, max_minutes: 600, max_timeout: 60, runner_group_id: 0 },
  { installation_id: 11820004, login: 'spam-farm', type: 'User', suspended: true, allow_fork_jobs: false, active_vms: 0, max_parallel: 4, jobs_today: 200, max_jobs: 200, minutes_today: 600, max_minutes: 600, max_timeout: 60, runner_group_id: 0 },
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
  { id: 1, email: 'admin@contoh.com', role: 'admin', disabled: false, created_at: min(9000), last_login: min(3), tenants: 0 },
  { id: 2, email: 'budi@contoh.com', role: 'admin', disabled: false, created_at: min(5000), last_login: min(600), tenants: 0 },
  { id: 3, email: 'octo@contoh.com', role: 'user', github_login: 'octocat', avatar: '', disabled: false, created_at: min(3000), last_login: min(90), tenants: 2 },
  { id: 4, email: 'nusa@contoh.com', role: 'user', github_login: 'nusa-dev', avatar: '', disabled: true, created_at: min(2000), last_login: min(4000), tenants: 1 },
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
  { kind: 'quota_low', severity: 'warn', title: 'Kuota job hari ini hampir habis', body: '170 dari 200 job terpakai (hari UTC).', link: '#/', created_at: min(40) },
  { kind: 'job_rejected', severity: 'error', title: 'Job ditolak: lint', body: 'acme/app: ukuran VM melebihi batas spesifikasi tenant', link: '#/jobs/2', created_at: min(300) },
]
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
const vmsFor = (j) => j.vm_id ? [{ id: j.vm_id, host: j.host, status: j.status === 'running' ? 'running' : 'destroyed', failure_reason: j.status === 'failed' ? 'job timeout' : '', created_at: j.queued_at, booted_at: j.started_at, started_at: j.started_at, stopped_at: j.completed_at }] : []

export function mockApi(opts = {}) {
  let authed = opts.initial !== 'login'
  let role = ['user', 'baru'].includes(opts.initial) ? 'user' : 'admin'
  let needsSetup = opts.initial === 'setup'
  let configured = opts.github !== 'off'
  const send = (res, code, body) => { res.statusCode = code; res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(body)) }
  return {
    name: 'sky-mock-api',
    configureServer(server) {
      server.middlewares.use(async (req, res, next) => {
        if (!req.url.startsWith('/api/v1')) return next()
        const url = new URL(req.url, 'http://x')
        const p = url.pathname.replace('/api/v1', '')
        let body = ''
        for await (const c of req) body += c
        const m = req.method
        await new Promise((r) => setTimeout(r, 120))
        if (p === '/state') return send(res, 200, { needs_setup: needsSetup, version: '0.3.1', authenticated: authed && !needsSetup, github_link: true, ...(authed && !needsSetup ? { user: role === 'user' ? { id: 3, email: 'octo@contoh.com', role, github_login: opts.initial === 'baru' ? '' : 'octocat', avatar: '' } : { id: 1, email: 'admin@contoh.com', role }, github_configured: configured, ...(role === 'admin' ? { agent_version: 'v0.5.1' } : {}), update: { current: '0.3.1', latest: { version: '0.3.2', name: 'v0.3.2' }, available: true } } : {}) })
        if (p === '/invite/lookup') return JSON.parse(body || '{}').token === 'mock-token' ? send(res, 200, { email: 'baru@contoh.com' }) : send(res, 404, { error: 'Undangan tidak berlaku atau sudah kedaluwarsa. Minta admin mengirim ulang.' })
        if (p === '/invite/accept') { authed = true; return send(res, 200, { ok: true }) }
        if (p === '/setup') { needsSetup = false; authed = true; return send(res, 200, { ok: true }) }
        if (p === '/login') { authed = true; return send(res, 200, { ok: true }) }
        if (p === '/logout') { authed = opts.initial !== 'login'; // Keluar tidak mengunci tampilan; halaman masuk ada di MOCK=login
          return send(res, 200, { ok: true }) }
        if (!authed) return send(res, 401, { error: 'belum masuk' })
        if (p === '/me') return send(res, 200, { user: { id: 3, email: 'octo@contoh.com', role, github_login: opts.initial === 'baru' ? '' : 'octocat' }, installations: opts.initial === 'baru' ? [] : tenants.slice(2, 3).concat(tenants.slice(0, 1)).map((t) => ({ ...t, repo_mode: t.login === 'budi-dev' ? myMode : t.repo_mode, repo_count: t.login === 'budi-dev' ? myRepos.filter((r) => r.selected).length : t.repo_count })), app_ready: true, hosts_ready: true, install_url: 'https://github.com/apps/skyxrunner/installations/new' })
        if (p === '/me/labels') return send(res, 200, labelRows.filter((l) => l.enabled))
        const mine = opts.initial === 'baru' ? [] : jobs.filter((j) => ['acme', 'budi-dev'].includes(j.tenant))
        if (p === '/me/jobs') {
          const [st, repo, page] = ['status', 'repo', 'page'].map((k) => url.searchParams.get(k) || '')
          const is = { running: (j) => ['running', 'queued'].includes(j.status), success: (j) => j.conclusion === 'success', failed: (j) => j.conclusion === 'failure', rejected: (j) => j.status === 'rejected' }
          const hit = mine.filter((j) => (!st || is[st]?.(j)) && (!repo || j.repo === repo))
          const from = (Math.max(1, +page) - 1) * 10
          return send(res, 200, { jobs: hit.slice(from, from + 10), total: hit.length, all: mine.length, running: mine.filter(is.running).length, per_page: 10, repos: [...new Set(mine.map((j) => j.repo))].sort() })
        }
        if (p.startsWith('/me/jobs/')) { const j = mine.find((x) => String(x.id) === p.slice(9)); return j ? send(res, 200, { job: { ...j, url: 'https://github.com/' + j.repo + '/actions/runs/' + j.run_id }, vms: vmsFor(j) }) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (/^\/me\/installations\/\d+\/repos$/.test(p)) {
          if (m === 'PUT') { const b = JSON.parse(body || '{}'); myMode = b.mode; if (b.mode === 'selected') myRepos.forEach((r) => (r.selected = b.repos.includes(r.full_name))); return send(res, 200, { ok: true, mode: b.mode, count: b.repos.length }) }
          return send(res, 200, { mode: myMode, repos: myRepos })
        }
        if (p === '/stats') return send(res, 200, stats(url.searchParams.get('range') || '24h'))
        if (p === '/limits' && m === 'GET') return send(res, 200, { limits: glob, keys: Object.keys(glob) })
        if (p === '/limits' && m === 'PUT') { Object.assign(glob, JSON.parse(body || '{}').limits); for (const t of tenants) sync(t); return send(res, 200, { limits: glob, keys: Object.keys(glob) }) }
        if (p === '/labels' && m === 'GET') return send(res, 200, labelRows)
        if (p === '/labels' && m === 'POST') { const b = JSON.parse(body || '{}'); if (labelRows.some((r) => r.name === b.name)) return send(res, 409, { error: `label "${b.name}" sudah ada` }); labelRows.push(b); return send(res, 201, { ok: true }) }
        if (p.startsWith('/labels/')) { const i = labelRows.findIndex((r) => r.name === decodeURIComponent(p.slice(8))); if (m === 'DELETE') { if (labelRows.length < 2) return send(res, 409, { error: 'harus tersisa minimal satu label' }); labelRows.splice(i, 1) } else labelRows[i] = JSON.parse(body || '{}'); return send(res, 200, { ok: true }) }
        if (p === '/notifications') return send(res, 200, { unread: notesUnread, items: (role === 'user' ? userNotes : adminNotes).map((n, i) => ({ id: i + 1, ...n, unread: i < notesUnread })) })
        if (p === '/notifications/read') { notesUnread = 0; return send(res, 200, { ok: true }) }
        if (role === 'user') return send(res, 403, { error: 'hanya untuk admin' })
        if (p === '/invites') return send(res, 200, invites)
        if (p === '/users/invite') { const b = JSON.parse(body || '{}'); invites.unshift({ id: Date.now() % 1e6, email: b.email, role: b.role || 'user', expires_at: min(-10080), created_at: min(0) }); return send(res, 201, { email: b.email, sent: false, link: 'http://localhost:5173/#/invite/mock-token', error: 'SMTP belum diatur.' }) }
        if (p.startsWith('/invites/') && m === 'DELETE') { invites.splice(0, 1); return send(res, 200, { ok: true }) }
        if (p === '/users' && m === 'GET') return send(res, 200, users)
        if (p === '/users' && m === 'POST') { const b = JSON.parse(body || '{}'); users.push({ id: users.length + 1, username: b.email, role: b.role || 'user', disabled: false, created_at: min(0), tenants: 0 }); return send(res, 201, { ok: true }) }
        if (p.startsWith('/users/')) { const u = users.find((x) => String(x.id) === p.slice(7)); if (m === 'DELETE') users.splice(users.indexOf(u), 1); else u.disabled = JSON.parse(body || '{}').disabled; return send(res, 200, { ok: true }) }
        if (p === '/github/oauth') return send(res, 200, { ok: true })
        if (p === '/overview') return send(res, 200, overview())
        if (/^\/hosts\/[^/]+$/.test(p) && m === 'DELETE') { const i = hosts.findIndex((h) => h.id === p.slice(7)); if (i >= 0) hosts.splice(i, 1); return send(res, 200, { ok: true }) }
        if (p === '/hosts' && m === 'GET') return send(res, 200, hosts)
        if (p === '/hosts' && m === 'POST') return send(res, 200, { id: 'jt-demo', command: 'curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --controller https://runner.contoh.com --join srj_demo0123456789', register_command: 'sudo sky-agent register --controller https://runner.contoh.com --join srj_demo0123456789 && sudo systemctl restart sky-agent', expires_in: 3600 })
        if (p.startsWith('/hosts/join/')) return send(res, 200, { state: 'waiting', host_name: '' })
        if (/^\/hosts\/[^/]+\/upgrade$/.test(p)) {
          const h = hosts.find((x) => x.id === p.split('/')[2]); h.upgrading = m === 'POST'
          // Pura-pura: VM selesai setelah 6 detik, agent terpasang 4 detik kemudian.
          if (h.upgrading) setTimeout(() => { if (h.upgrading) { Object.assign(h, { active_vms: 0, used_vcpu: 0, used_memory_mib: 0 }); setTimeout(() => Object.assign(h, { upgrading: false, agent_version: 'v0.5.1' }), 4000) } }, 6000)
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
        if (p === '/jobs') return send(res, 200, jobs)
        if (p.startsWith('/jobs/')) { const j = jobs.find((x) => String(x.id) === p.slice(6)); return j ? send(res, 200, { job: { ...j, url: 'https://github.com/' + j.repo + '/actions/runs/' + j.run_id }, vms: vmsFor(j) }) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (p === '/tenants') return send(res, 200, tenants)
        if (p.startsWith('/tenants/') && m === 'PATCH') {
          const t = tenants.find((x) => String(x.installation_id) === p.slice(9)); const b = JSON.parse(body || '{}')
          if (t) { if ('suspended' in b) t.suspended = b.suspended; if ('allow_fork_jobs' in b) t.allow_fork_jobs = b.allow_fork_jobs; for (const [k, o] of Object.entries(b.limits ?? {})) { if (o.mode === 'inherit') delete t.overrides[k]; else t.overrides[k] = L(o.mode === 'custom', o.value) } sync(t) }
          return send(res, 200, { ok: true })
        }
        if (p === '/github' && m === 'GET') return send(res, 200, { status: configured ? { configured: true, app_id: 1048213, slug: 'skyxrunner', oauth_configured: false } : { configured: false }, homepage_url: 'https://runner.contoh.com', webhook_url: 'https://runner.contoh.com/webhook', callback_url: 'https://runner.contoh.com/auth/github/callback', webhook_secret: 'Qk3v9mXr2LzP0aTnY7uWc1HbEj5sD8fG', public_reachable: true, ...(configured ? { install_url: 'https://github.com/apps/skyxrunner/installations/new' } : {}) })
        if (p === '/github' && m === 'PUT') { configured = true; return send(res, 200, { ok: true, slug: 'skyxrunner' }) }
        if (p === '/updates') return send(res, 200, { enabled: true, current: '0.3.1', status: { current: '0.3.1', latest: { version: 'v0.3.2', name: 'v0.3.2', notes: 'Perbaikan: agent gagal start karena /run/netns belum ada.', url: 'https://github.com/UnknowUser0/sky-runner/releases', published_at: min(300) }, available: true, checked_at: min(12) } })
        send(res, 404, { error: 'tidak ditemukan' })
      })
    },
  }
}
