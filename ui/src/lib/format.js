import { logins } from './platform.js'
import { date, num, tr } from './i18n.js'
export function ago(t) {
  if (!t) return '-'
  const s = Math.max(0, (Date.now() - new Date(t).getTime()) / 1000)
  if (s < 10) return tr('baru saja')
  if (s < 60) return tr('{s} dtk lalu', { s: Math.floor(s) })
  if (s < 3600) return tr('{n} mnt lalu', { n: Math.floor(s / 60) })
  if (s < 172800) return tr('{n} jam lalu', { n: Math.floor(s / 3600) })
  return tr('{n} hari lalu', { n: Math.floor(s / 86400) })
}

export function duration(a, b) {
  if (!a) return '-'
  const s = Math.max(0, ((b ? new Date(b) : new Date()) - new Date(a)) / 1000)
  if (s < 60) return tr('{s} dtk', { s: Math.floor(s) })
  if (s < 600 && b && s % 60 >= 1) return tr('{n} mnt {n2} dtk', { n: Math.floor(s / 60), n2: Math.floor(s % 60) })
  if (s < 3600) return tr('{n} mnt', { n: Math.floor(s / 60) })
  return tr('{n} jam {n2} mnt', { n: Math.floor(s / 3600), n2: Math.floor((s % 3600) / 60) })
}

export const clock = (t) => (t ? date(t, { dateStyle: 'medium', timeStyle: 'medium' }) : '-')
export const gib = (mib) => Math.round(mib / 1024)

// 1500000 -> '1,5 MB'. Satuan desimal, sama seperti yang dipakai penyedia internet dan disk.
export function bytes(n) {
  const i = n < 1000 ? 0 : Math.min(5, Math.floor(Math.log10(n) / 3))
  const v = n / 1000 ** i
  return num(v < 10 && i ? Math.round(v * 10) / 10 : Math.round(v)) + '\u00a0' + ['B', 'KB', 'MB', 'GB', 'TB', 'PB'][i]
}

export const time = (t) => (t ? date(t, { timeStyle: 'medium' }) : '-')
export const cap = (s) => (s ? s[0].toUpperCase() + s.slice(1) : '')
export const size = (x) => `${x.vcpu} vCPU, ${gibs(x.memory_mib)} RAM, ${x.disk_gib} GiB disk`
// Nama image VM; id-nya sama dengan internal/images.
export const IMAGES = { 'linux-x64': 'Ubuntu x64', 'linux-arm64': 'Ubuntu ARM64', 'debian-x64': 'Debian x64', 'debian-arm64': 'Debian ARM64' }
export const imageName = (id) => IMAGES[id] ?? id
// Pilihan OS sandbox beserta versinya di image/Dockerfile.
export const OSES = { ubuntu: 'Ubuntu 26.04', debian: 'Debian 13' }
// Agent punya versi sendiri; `want` adalah versi yang dibawa control plane.
export const agentStale = (h, want) => !!want && !!h.agent_version && h.agent_version !== want && h.status !== 'revoked'
export const gibs = (m) => (m % 1024 ? m + ' MiB' : m / 1024 + ' GiB')

// Keadaan job untuk manusia: [kind, teks] bagi komponen Status.
export function jobState(j) {
  if (j.status === 'rejected') return ['rej', tr('Ditolak')]
  if (j.status === 'running') return ['run', tr('Berjalan')]
  if (j.status === 'queued') return ['prep', j.host ? tr('Menyiapkan VM') : tr('Antre')]
  if (j.status === 'orphaned') return ['off', tr('Tanpa kabar')]
  if (['failure', 'timed_out', 'startup_failure'].includes(j.conclusion)) return ['bad', j.conclusion === 'timed_out' ? tr('Lewat waktu') : tr('Gagal')]
  if (j.conclusion === 'cancelled') return ['off', tr('Dibatalkan')]
  if (j.conclusion === 'skipped') return ['off', tr('Dilewati')]
  return ['ok', tr('Berhasil')]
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

// Akun yang mendaftar lewat GitHub, GitLab, atau Gitea memakai alamat noreply; tampilkan namanya di sana.
export const userName = (u) => {
  const [login] = Object.values(logins(u))
  return login && /@users\.noreply\./.test(u.email) ? '@' + login : u.email
}
