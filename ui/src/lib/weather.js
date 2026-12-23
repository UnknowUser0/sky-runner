// Aturan cuaca. Satu tempat, supaya sidebar, ringkasan, dan daftar host selalu sepakat.
const sum = (l, f) => l.reduce((n, x) => n + f(x), 0)
// Host baru menerima job setelah admin memilih image dan image itu selesai diunduh.
export const hasImage = (h) => !h.images || h.images.some((i) => i.selected && i.version)
const open = (h) => h.status === 'active' && !h.upgrading && hasImage(h)
export const freeVcpu = (hosts) => sum(hosts.filter(open), (h) => Math.max(0, h.vcpu - h.used_vcpu))

export function hostWeather(h) {
  if (h.status === 'revoked') return { kind: 'storm', text: 'Dicabut' }
  if (h.status === 'unhealthy') return { kind: 'storm', text: 'Terputus' }
  if (h.upgrading) return { kind: 'dusk', text: 'Upgrade agent' }
  if (h.status === 'draining') return { kind: 'dusk', text: 'Dikosongkan' }
  if (!hasImage(h)) return { kind: 'dusk', text: h.images.some((i) => i.selected) ? 'Menunggu image' : 'Belum ada image' }
  const load = h.vcpu ? h.used_vcpu / h.vcpu : 0
  if (load >= 1) return { kind: 'cloudy', text: 'Penuh' }
  return load >= 0.6 ? { kind: 'partly', text: 'Cukup ramai' } : { kind: 'sunny', text: 'Lengang' }
}

// Keadaan armada untuk admin. o = /overview, hosts = /hosts.
export function fleetWeather({ configured, hosts, o }) {
  hosts = hosts.filter((h) => h.status !== 'revoked')
  const active = hosts.filter(open)
  const down = hosts.filter((h) => h.status === 'unhealthy').length
  const free = freeVcpu(hosts)
  const cap = sum(active, (h) => h.vcpu)
  const running = o.vms_by_status?.running ?? 0
  const wait = o.pending_requests
  const out = (kind, title, text, short) => ({ kind, title, text, short })
  if (!configured) return out('storm', 'Badai', 'GitHub App belum terhubung, jadi belum ada job yang bisa masuk.', 'GitHub belum terhubung')
  if (!hosts.length) return out('dusk', 'Belum ada host', 'Tambahkan satu mesin Linux ber-KVM supaya job bisa berjalan.', 'Tambahkan mesin pertama')
  if (!active.length && hosts.some((h) => h.status === 'active' && !hasImage(h))) return out('dusk', 'Host belum punya image', `Pilih image di halaman host supaya job bisa berjalan. ${wait} job menunggu.`, 'Pilih image untuk host')
  if (!active.length) return out('storm', 'Badai', `Tidak ada host yang menerima job. ${wait} job menunggu.`, 'Tidak ada host aktif')
  // Label terkecil memakai 2 vCPU; di bawah itu tidak ada yang muat.
  if (wait > 0 && free < 2) return out('cloudy', 'Mendung', `Kapasitas penuh. ${wait} job menunggu sampai ada VM yang selesai.`, `${wait} job menunggu`)
  const calm = `${running ? `${running} job berjalan` : 'Tidak ada job berjalan'} dan masih ada ${free} vCPU kosong.`
  if (down) return out('partly', 'Cerah berawan', `${calm} ${down} host terputus, tetapi job baru tetap mendapat VM.`, `${free} vCPU kosong`)
  if (cap - free >= cap * 0.6) return out('partly', 'Cerah berawan', `${calm} Armada mulai ramai.`, `${free} vCPU kosong`)
  return out('sunny', 'Cerah', `${calm} Semua host sehat.`, `${free} vCPU kosong`)
}

const list = (l) => (l.length < 2 ? l.join('') : l.slice(0, -1).join(', ') + ' dan ' + l.at(-1))

// Keadaan dari sudut pandang satu pengguna. me = /me, running = jumlah job miliknya yang berjalan.
export function userWeather({ me, running }) {
  const out = (kind, title, text) => ({ kind, title, text })
  if (!me.user.github_login) return out('dusk', 'Mari mulai', 'Tiga langkah, lalu job GitHub Actions Anda berjalan di sini.')
  if (!me.installations.length) return out('partly', 'Tinggal sedikit lagi', `GitHub sudah terkait sebagai @${me.user.github_login}.`)
  if (!me.app_ready) return out('storm', 'Belum bisa dipakai', 'Admin belum menghubungkan GitHub App, jadi job belum bisa masuk.')
  const open = me.installations.filter((t) => !t.suspended)
  if (!open.length) return out('storm', 'Akun ditangguhkan', 'Job baru tidak diterima. Hubungi admin untuk membukanya lagi.')
  if (!me.hosts_ready) return out('storm', 'Runner sedang terputus', 'Tidak ada mesin yang aktif saat ini. Job tetap masuk antrean dan berjalan begitu mesin kembali.')
  const now = running ? `${running} job sedang berjalan.` : 'Tidak ada job yang sedang berjalan.'
  const spent = open.filter((t) => (t.max_jobs && t.jobs_today >= t.max_jobs) || (t.max_minutes && t.minutes_today >= t.max_minutes))
  if (spent.length === open.length) return out('cloudy', 'Kuota hari ini habis', `${now} Job baru ditolak sampai kuota dihitung ulang.`)
  if (spent.length) return out('partly', 'Siap menerima job', `${now} Kuota hari ini di ${list(spent.map((t) => t.login))} sudah habis.`)
  const room = open.filter((t) => t.max_parallel).map((t) => `${Math.max(0, t.max_parallel - t.active_vms)} VM lagi di ${t.login}`)
  return out('sunny', 'Siap menerima job', room.length ? `${now} Anda masih bisa menjalankan ${list(room)}.` : now)
}

// Limit pertama yang membuat sebuah label ditolak di tenant ini ('' = bisa dipakai).
export function labelBlock(label, tenant) {
  for (const [k, need, unit, div] of [['max_vcpu', label.vcpu, 'vCPU', 1], ['max_memory_mib', label.memory_mib, 'GiB RAM', 1024], ['max_disk_gib', label.disk_gib, 'GiB disk', 1]]) {
    const l = tenant.limits?.[k]
    if (l?.enabled && need > l.value) return `${Math.round((l.value / div) * 10) / 10} ${unit}`.replace('.', ',')
  }
  return ''
}
