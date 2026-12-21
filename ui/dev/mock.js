// API palsu untuk `bun run dev:mock`: mengisi UI dengan data armada contoh tanpa
// controller/Postgres. Hanya dipakai saat pengembangan, tidak ikut build produksi.
const min = (n) => new Date(Date.now() - n * 60_000).toISOString()
const sec = (n) => new Date(Date.now() - n * 1000).toISOString()

const hosts = [
  { id: 'h-q7k2m9x4', name: 'kvm-sg-01', status: 'active', vcpu: 32, memory_mib: 128000, disk_gib: 1800, agent_version: '0.3.1', last_heartbeat: sec(4), active_vms: 7, used_vcpu: 22,
    info: { hostname: 'kvm-sg-01', os: 'Ubuntu 24.04.1 LTS', kernel: '6.8.0-45-generic', arch: 'amd64', cpu_model: 'AMD EPYC 7543 32-Core Processor', cpu_threads: 36, kvm: true, memory_total_mib: 131072, disk_total_gib: 1900, disk_free_gib: 1640, uptime_sec: '1234567' } },
  { id: 'h-b3n8t1v6', name: 'kvm-sg-02', status: 'active', vcpu: 32, memory_mib: 128000, disk_gib: 1800, agent_version: '0.3.1', last_heartbeat: sec(7), active_vms: 3, used_vcpu: 10 },
  { id: 'h-d5w0j2c8', name: 'kvm-jkt-01', status: 'draining', vcpu: 16, memory_mib: 64000, disk_gib: 900, agent_version: '0.3.0', last_heartbeat: sec(9), active_vms: 1, used_vcpu: 4 },
  { id: 'h-z9p4r7s1', name: 'lab-bandung', status: 'unhealthy', vcpu: 8, memory_mib: 32000, disk_gib: 500, agent_version: '0.3.0', last_heartbeat: min(42), active_vms: 0, used_vcpu: 0 },
]
const labels = ['sky-runner-small', 'sky-runner-medium', 'sky-runner-large']
const repos = ['acme/api', 'acme/web', 'acme/mobile', 'budi-dev/portfolio', 'nusa-labs/ingest', 'nusa-labs/dashboard']
const statuses = ['running', 'running', 'running', 'queued', 'completed', 'completed', 'completed', 'completed', 'failed', 'rejected', 'completed']
const jobs = Array.from({ length: 42 }, (_, i) => {
  const status = statuses[i % statuses.length]
  const q = 2 + i * 7
  const done = status === 'completed' || status === 'failed'
  return {
    id: 48210 - i,
    repo: repos[(i * 5) % repos.length],
    label: labels[(i * 7) % 3],
    status,
    conclusion: status === 'completed' ? 'success' : status === 'failed' ? 'failure' : '',
    reject_reason: status === 'rejected' ? 'job dari fork tidak diizinkan untuk tenant ini' : '',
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
const sum = (o) => Object.values(o).reduce((a, b) => a + b, 0)
const overview = () => ({
  hosts_by_status: { active: 2, draining: 1, unhealthy: 1 },
  vms_by_status: { running: 11, booting: 1, provisioning: 1 },
  jobs_by_status24h: { completed: 318, failed: 21, rejected: 6, running: 11, queued: 3 },
  pending_requests: 3, oldest_pending_sec: 18, avg_boot_sec1h: 2.7, failed_vms1h: 1, capacity_vcpu: 80, used_vcpu: 36,
})
const vmsFor = (j) => j.vm_id ? [{ id: j.vm_id, host: j.host, status: j.status === 'running' ? 'running' : 'destroyed', failure_reason: j.status === 'failed' ? 'job timeout' : '', created_at: j.queued_at, booted_at: j.started_at, started_at: j.started_at, stopped_at: j.completed_at }] : []

export function mockApi(opts = {}) {
  let authed = opts.initial !== 'login'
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
        if (p === '/state') return send(res, 200, { needs_setup: needsSetup, version: '0.3.1', authenticated: authed && !needsSetup, ...(authed && !needsSetup ? { user: { id: 1, username: 'admin' }, github_configured: configured, update: { current: '0.3.1', latest: { version: '0.3.2', name: 'v0.3.2' }, available: true } } : {}) })
        if (p === '/setup') { needsSetup = false; authed = true; return send(res, 200, { ok: true }) }
        if (p === '/login') { authed = true; return send(res, 200, { ok: true }) }
        if (p === '/logout') { authed = false; return send(res, 200, { ok: true }) }
        if (!authed) return send(res, 401, { error: 'belum masuk' })
        if (p === '/overview') return send(res, 200, overview())
        if (p === '/hosts' && m === 'GET') return send(res, 200, hosts)
        if (p === '/hosts' && m === 'POST') return send(res, 200, { id: 'jt-demo', command: 'curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- --controller https://runner.contoh.com --join srj_demo0123456789', expires_in: 3600 })
        if (p.startsWith('/hosts/join/')) return send(res, 200, { state: 'waiting', host_name: '' })
        if (/^\/hosts\/[^/]+\/(revoke|drain|undrain)$/.test(p)) {
          const [, , id, act] = p.split('/'); const h = hosts.find((x) => x.id === id)
          if (h) h.status = act === 'revoke' ? 'revoked' : act === 'drain' ? 'draining' : 'active'
          return send(res, 200, { ok: true })
        }
        if (p === '/jobs') return send(res, 200, jobs)
        if (p.startsWith('/jobs/')) { const j = jobs.find((x) => String(x.id) === p.slice(6)); return j ? send(res, 200, { job: j, vms: vmsFor(j) }) : send(res, 404, { error: 'tidak ditemukan' }) }
        if (p === '/tenants') return send(res, 200, tenants)
        if (p.startsWith('/tenants/') && m === 'PATCH') {
          const t = tenants.find((x) => String(x.installation_id) === p.slice(9)); const b = JSON.parse(body || '{}')
          if (t) { if ('suspended' in b) t.suspended = b.suspended; if ('allow_fork_jobs' in b) t.allow_fork_jobs = b.allow_fork_jobs; for (const [k, f] of [['max_parallel', 'max_parallel'], ['max_jobs_per_day', 'max_jobs'], ['max_minutes_per_day', 'max_minutes'], ['max_job_timeout', 'max_timeout'], ['runner_group_id', 'runner_group_id']]) if (k in b) t[f] = b[k] }
          return send(res, 200, { ok: true })
        }
        if (p === '/github' && m === 'GET') return send(res, 200, { status: configured ? { configured: true, app_id: 1048213, slug: 'skyxrunner' } : { configured: false }, homepage_url: 'https://runner.contoh.com', webhook_url: 'https://runner.contoh.com/webhook', callback_url: 'https://runner.contoh.com/auth/github/callback', webhook_secret: 'Qk3v9mXr2LzP0aTnY7uWc1HbEj5sD8fG', public_reachable: true, ...(configured ? { install_url: 'https://github.com/apps/skyxrunner/installations/new' } : {}) })
        if (p === '/github' && m === 'PUT') { configured = true; return send(res, 200, { ok: true, slug: 'skyxrunner' }) }
        if (p === '/updates') return send(res, 200, { enabled: true, current: '0.3.1', status: { current: '0.3.1', latest: { version: 'v0.3.2', name: 'v0.3.2', notes: 'Perbaikan: agent gagal start karena /run/netns belum ada.', url: 'https://github.com/UnknowUser0/sky-runner/releases', published_at: min(300) }, available: true, checked_at: min(12) } })
        send(res, 404, { error: 'tidak ditemukan' })
      })
    },
  }
}
