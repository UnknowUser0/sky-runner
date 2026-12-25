import { cap } from './format.js'
import { list, num, tr, words } from './i18n.js'
import { isForge, logins, platformName } from './platform.js'

// Aturan keadaan armada, host, dan akun. Satu tempat, supaya semua halaman selalu sepakat.
// kind: ok, busy (ramai), full (penuh), todo (perlu disiapkan), bad (bermasalah).
// Host baru menerima job setelah admin memilih image dan image itu selesai diunduh.
export const hasImage = (h) => !h.images || h.images.some((i) => i.selected && i.version)

export function hostState(h) {
  if (h.status === 'revoked') return { kind: 'bad', text: tr('Dicabut') }
  if (h.status === 'unhealthy') return { kind: 'bad', text: tr('Terputus') }
  if (h.upgrading) return { kind: 'todo', text: tr('Upgrade agent') }
  if (h.status === 'draining') return { kind: 'todo', text: tr('Dikosongkan') }
  if (!hasImage(h)) return { kind: 'todo', text: h.images.some((i) => i.selected) ? tr('Menunggu image') : tr('Belum ada image') }
  const load = h.vcpu ? h.used_vcpu / h.vcpu : 0
  if (load >= 1) return { kind: 'full', text: tr('Penuh') }
  return load >= 0.6 ? { kind: 'busy', text: tr('Cukup ramai') } : { kind: 'ok', text: tr('Lengang') }
}

// Keadaan armada untuk admin. o = /overview; o.fleet diringkas server dari semua host (Fleet di page.go).
export function fleetState({ configured, o }) {
  const { total, open, no_image, down, open_vcpu: cap, free_vcpu: free } = o.fleet
  const running = o.vms_by_status?.running ?? 0
  const wait = o.pending_requests
  const out = (kind, title, text) => ({ kind, title, text })
  if (!configured) return out('bad', tr('Belum ada platform'), tr('Hubungkan GitHub, GitLab, atau Gitea supaya job bisa masuk.'))
  if (!total) return out('todo', tr('Belum ada host'), tr('Tambahkan satu mesin Linux ber-KVM supaya job bisa berjalan.'))
  if (!open && no_image) return out('todo', tr('Host belum punya image'), tr('Pilih image di halaman host supaya job bisa berjalan. {wait} job menunggu.', { wait }))
  if (!open) return out('bad', tr('Semua host berhenti'), tr('Tidak ada host yang menerima job. {wait} job menunggu.', { wait }))
  // Label terkecil memakai 2 vCPU; di bawah itu tidak ada yang muat.
  if (wait > 0 && free < 2) return out('full', tr('Kapasitas penuh'), tr('{wait} job menunggu sampai ada VM yang selesai.', { wait }))
  const title = running ? tr('Satu jam, {count} job jalan', { n: running, count: words(running) }) : tr('Tidak ada job jalan')
  const calm = tr('Masih ada {free} vCPU kosong.', { free })
  if (down) return out('busy', title, tr('{calm} {down} host terputus, tetapi job baru tetap mendapat VM.', { calm, down }))
  if (cap - free >= cap * 0.6) return out('busy', title, tr('{calm} Armada mulai ramai.', { calm }))
  return out('ok', title, tr('{calm} Semua host sehat.', { calm }))
}

// Akun yang sudah bisa menerima job: di GitLab dan Gitea minimal satu repo harus diaktifkan dulu.
export const usable = (me) => me.installations.filter((t) => !isForge(t.provider) || t.repo_count)

// Keadaan dari sudut pandang satu pengguna. me = /me, running = jumlah job miliknya yang berjalan.
export function userState({ me, running }) {
  const out = (kind, title, text) => ({ kind, title, text })
  const linked = Object.entries(logins(me.user))
  if (!linked.length) return out('todo', tr('Mari mulai'), tr('Tiga langkah, lalu job Anda berjalan di sini.'))
  const use = usable(me)
  if (!use.length) return out('busy', tr('Tinggal sedikit lagi'), tr('Sudah terkait: {accounts}.', { accounts: list(linked.map(([p, name]) => `${platformName(p)} @${name}`)) }))
  if (!me.app_ready && !use.some((t) => isForge(t.provider))) return out('bad', tr('Belum bisa dipakai'), tr('Admin belum menghubungkan GitHub App, jadi job belum bisa masuk.'))
  const open = use.filter((t) => !t.suspended)
  if (!open.length) return out('bad', tr('Akun ditangguhkan'), tr('Job baru tidak diterima. Hubungi admin untuk membukanya lagi.'))
  if (!me.hosts_ready) return out('bad', tr('Runner sedang terputus'), tr('Tidak ada mesin yang aktif saat ini. Job tetap masuk antrean dan berjalan begitu mesin kembali.'))
  const title = running ? tr('{count} job Anda jalan', { n: running, count: cap(words(running)) }) : tr('Siap menerima job')
  const now = running ? tr('{running} job sedang berjalan.', { running }) : tr('Tidak ada job yang sedang berjalan.')
  const spent = open.filter((t) => (t.max_jobs && t.jobs_today >= t.max_jobs) || (t.max_minutes && t.minutes_today >= t.max_minutes))
  if (spent.length === open.length) return out('full', tr('Kuota hari ini habis'), tr('{now} Job baru ditolak sampai kuota dihitung ulang.', { now }))
  if (spent.length) return out('busy', tr('Siap menerima job'), tr('{now} Kuota hari ini di {accounts} sudah habis.', { now, accounts: list(spent.map((t) => t.login)) }))
  const room = open.filter((t) => t.max_parallel).map((t) => tr('{n} VM lagi di {login}', { n: Math.max(0, t.max_parallel - t.active_vms), login: t.login }))
  return out('ok', title, room.length ? (running ? '' : now + ' ') + tr('Anda masih bisa menjalankan {room}.', { room: list(room) }) : running ? '' : now)
}

// Limit pertama yang membuat sebuah label ditolak di tenant ini ('' = bisa dipakai).
export function labelBlock(label, tenant) {
  for (const [k, need, unit, div] of [['max_vcpu', label.vcpu, 'vCPU', 1], ['max_memory_mib', label.memory_mib, 'GiB RAM', 1024], ['max_disk_gib', label.disk_gib, 'GiB disk', 1]]) {
    const l = tenant.limits?.[k]
    if (l?.enabled && need > l.value) return `${num(l.value / div)} ${unit}`
  }
  return ''
}
