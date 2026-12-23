export function ago(t) {
  if (!t) return '-'
  const s = Math.max(0, (Date.now() - new Date(t).getTime()) / 1000)
  if (s < 10) return 'baru saja'
  if (s < 60) return `${Math.floor(s)} dtk lalu`
  if (s < 3600) return `${Math.floor(s / 60)} mnt lalu`
  if (s < 172800) return `${Math.floor(s / 3600)} jam lalu`
  return `${Math.floor(s / 86400)} hari lalu`
}

export function duration(a, b) {
  if (!a) return '-'
  const s = Math.max(0, ((b ? new Date(b) : new Date()) - new Date(a)) / 1000)
  if (s < 60) return `${Math.floor(s)} dtk`
  if (s < 600 && b && s % 60 >= 1) return `${Math.floor(s / 60)} mnt ${Math.floor(s % 60)} dtk`
  if (s < 3600) return `${Math.floor(s / 60)} mnt`
  return `${Math.floor(s / 3600)} jam ${Math.floor((s % 3600) / 60)} mnt`
}

export const clock = (t) => (t ? new Date(t).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'medium' }) : '-')
export const gib = (mib) => Math.round(mib / 1024)

export const time = (t) => (t ? new Date(t).toLocaleTimeString('id-ID') : '-')
export const cap = (s) => (s ? s[0].toUpperCase() + s.slice(1) : '')
export const size = (x) => `${x.vcpu} vCPU, ${gibs(x.memory_mib)} RAM, ${x.disk_gib} GiB disk`
// Nama image VM; id-nya sama dengan internal/images.
export const IMAGES = { 'linux-x64': 'Linux x64', 'linux-arm64': 'Linux ARM64' }
export const imageName = (id) => IMAGES[id] ?? id
// Agent punya versi sendiri; `want` adalah versi yang dibawa control plane.
export const agentStale = (h, want) => !!want && !!h.agent_version && h.agent_version !== want && h.status !== 'revoked'
export const gibs = (m) => (m % 1024 ? m + ' MiB' : m / 1024 + ' GiB')

// Keadaan job untuk manusia: [kind, teks] bagi komponen Status.
export function jobState(j) {
  if (j.status === 'rejected') return ['rej', 'Ditolak']
  if (j.status === 'running') return ['run', 'Berjalan']
  if (j.status === 'queued') return ['prep', j.host ? 'Menyiapkan VM' : 'Antre']
  if (j.status === 'orphaned') return ['off', 'Tanpa kabar']
  if (['failure', 'timed_out', 'startup_failure'].includes(j.conclusion)) return ['bad', j.conclusion === 'timed_out' ? 'Lewat waktu' : 'Gagal']
  if (j.conclusion === 'cancelled') return ['off', 'Dibatalkan']
  if (j.conclusion === 'skipped') return ['off', 'Dilewati']
  return ['ok', 'Berhasil']
}
export const jobName = (j) => [j.workflow, j.name].filter(Boolean).join(', ') || '#' + j.id

export async function copy(text) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const t = document.createElement('textarea')
    t.value = text
    document.body.appendChild(t)
    t.select()
    document.execCommand('copy')
    t.remove()
  }
}
