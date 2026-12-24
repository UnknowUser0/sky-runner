// Denah datacenter di /capacity: hitungan murni, tanpa three.js. Satuan: kira-kira setengah meter lebih sedikit.
// 1 host = 1 server 2U, 8 server per rak, 8 rak per baris, dan lantai selalu persegi. Beberapa baris bisa
// bersebelahan, supaya ruangan persegi tidak kosong di kiri dan kanan. Utara (z kecil) adalah ruang monitoring.
export const PER_RACK = 8
export const PER_ROW = 8
export const RACK = { w: 1.3, d: 1.2, h: 2.5 }
export const UNIT = 0.27 // tinggi satu server 2U
export const DOOR = 3.6
const LINE = 4.2 // jarak antarbaris: lorong 3
const GAP = 2.6 // lorong samping
const MONITOR = 8
const NORTH = 2.2, SOUTH = 8 // ruang kosong di belakang baris pertama dan di depan baris terakhir

export function plan(count) {
  const racks = Math.max(1, Math.ceil(count / PER_RACK)), rows = Math.ceil(racks / PER_ROW)
  const cols = rows > 1 ? PER_ROW : racks
  let best
  for (let blocks = 1; blocks <= rows; blocks++) {
    const lines = Math.ceil(rows / blocks)
    const w = blocks * cols * RACK.w + (blocks + 1) * GAP
    const d = MONITOR + NORTH + (lines - 1) * LINE + RACK.d + SOUTH
    const side = Math.max(w, d)
    if (!best || side < best.side) best = { side, blocks, lines, w }
  }
  const { side, blocks, lines } = best
  const wall = -side / 2 + MONITOR
  const span = cols * RACK.w
  const list = [], solids = []
  for (let r = 0; r < rows; r++) {
    // Baris pertama paling selatan, dekat titik mulai.
    const z = wall + NORTH + RACK.d / 2 + (lines - 1 - Math.floor(r / blocks)) * LINE
    const x0 = ((r % blocks) - (blocks - 1) / 2) * (span + GAP) - span / 2
    const n = Math.min(PER_ROW, racks - r * PER_ROW)
    for (let c = 0; c < n; c++) list.push({ x: x0 + (c + 0.5) * RACK.w, z })
    solids.push({ x0, x1: x0 + n * RACK.w, z0: z - RACK.d / 2, z1: z + RACK.d / 2, h: RACK.h })
  }
  // Meja operator berjajar sepanjang ruang monitoring, satu selalu di depan pintu.
  const desks = []
  for (let i = -Math.floor((side / 2 - 2.8) / 6); i * 6 + 2.8 <= side / 2; i++) desks.push({ x0: i * 6 - 1.8, x1: i * 6 + 1.8, z0: wall - 2.7, z1: wall - 1.9, h: 0.75 })
  const glass = [[-side / 2, -DOOR / 2], [DOOR / 2, side / 2]].map(([x0, x1]) => ({ x0, x1, z0: wall - 0.06, z1: wall + 0.06, h: 3.2, clear: true }))
  return { side, wall, racks: list, solids: [...solids, ...desks, ...glass], desks, glass, start: { x: 0, z: solids[0].z1 + 2.4 }, screen: { x: 3, z: wall - 6.7 }, watch: { x: 0, z: wall - 4.2 } }
}

// Letak server ke-i: rak, lalu slot dari atas ke bawah.
export function slot(p, i) {
  const rack = Math.floor(i / PER_RACK), r = p.racks[rack]
  return { rack, x: r.x, z: r.z, y: RACK.h - 0.2 - ((i % PER_RACK) + 0.5) * UNIT }
}

export const blocked = (p, x, z, pad = 0.45) => Math.max(Math.abs(x), Math.abs(z)) > p.side / 2 - pad ||
  p.solids.some((s) => x > s.x0 - pad && x < s.x1 + pad && z > s.z0 - pad && z < s.z1 + pad)

// Rak yang sedang dihadapi dari lorong di depannya, -1 bila tidak ada.
export const facing = (p, x, z) => p.racks.findIndex((r) => Math.abs(x - r.x) <= RACK.w / 2 && z > r.z && z - r.z < RACK.d / 2 + 2.2)

// Teknisi: dua untuk ruangan kecil, bertambah satu tiap delapan rak.
export const crewSize = (p) => Math.min(14, 2 + Math.floor(p.racks.length / 8))

// Tempat kerja teknisi berikutnya: rak dengan server mati lebih dulu, lalu rak acak. Rak milik teknisi lain (taken)
// dan rak di dekat pengunjung (me) dilewati. Bila tidak ada rak tersisa, ia memeriksa sisi samping barisan rak.
export function post(p, servers, taken, me, random = Math.random) {
  const open = (o) => !taken.has(o.rack) && !(me && Math.hypot(me.x - o.x, me.z - o.z) < 2.6)
  let free = p.racks.map((r, rack) => ({ rack, x: r.x + 0.3, z: r.z + RACK.d / 2 + 0.75, face: Math.PI })).filter(open)
  if (!free.length) free = p.solids.filter((s) => s.h === RACK.h).flatMap((s, i) => [
    { rack: `kiri ${i}`, x: s.x0 - 0.9, z: s.z0 + 0.4, face: Math.PI / 2 }, { rack: `kanan ${i}`, x: s.x1 + 0.9, z: s.z0 + 0.4, face: -Math.PI / 2 },
  ]).filter(open)
  const broken = free.filter((o) => servers.slice(o.rack * PER_RACK, (o.rack + 1) * PER_RACK).some((s) => s.status === 'down'))
  const from = broken.length && random() < 0.7 ? broken : free
  return from[Math.floor(random() * from.length)]
}

const clear = (p, a, b) => {
  const n = Math.ceil(Math.hypot(b.x - a.x, b.z - a.z) / 0.15)
  for (let i = 1; i <= n; i++) if (blocked(p, a.x + ((b.x - a.x) * i) / n, a.z + ((b.z - a.z) * i) / n)) return false
  return true
}

// Jalan dari a ke b mengitari rak: pencarian melebar di kisi, lalu belokan yang tidak perlu dibuang. [] bila tidak ada.
export function route(p, a, b) {
  if (blocked(p, b.x, b.z)) return []
  if (clear(p, a, b)) return [b]
  const STEP = 0.5, n = Math.floor(p.side / STEP) + 1
  const at = (i) => ({ x: (i % n) * STEP - p.side / 2, z: Math.floor(i / n) * STEP - p.side / 2 })
  const near = (o) => { // kisi bebas terdekat yang terlihat dari o
    const cx = Math.round((o.x + p.side / 2) / STEP), cz = Math.round((o.z + p.side / 2) / STEP)
    let best = -1, far = Infinity
    for (let z = cz - 2; z <= cz + 2; z++) for (let x = cx - 2; x <= cx + 2; x++) {
      if (x < 0 || z < 0 || x >= n || z >= n) continue
      const c = at(z * n + x), d = Math.hypot(c.x - o.x, c.z - o.z)
      if (d < far && !blocked(p, c.x, c.z) && clear(p, c, o)) (far = d, best = z * n + x)
    }
    return best
  }
  const from = near(a), to = near(b)
  if (from < 0 || to < 0) return []
  const prev = new Int32Array(n * n).fill(-1)
  prev[to] = to
  const q = [to]
  for (let i = 0; i < q.length && prev[from] < 0; i++) {
    const c = q[i], x = c % n
    for (const [m, ok] of [[c - 1, x > 0], [c + 1, x < n - 1], [c - n, c >= n], [c + n, c < n * (n - 1)]]) {
      if (!ok || prev[m] >= 0) continue
      const s = at(m)
      if (blocked(p, s.x, s.z)) continue
      prev[m] = c
      q.push(m)
    }
  }
  if (prev[from] < 0) return []
  const way = []
  for (let c = from; c !== to; c = prev[c]) way.push(at(c))
  way.push(at(to), b)
  const out = []
  for (let here = a, i = 0; i < way.length; ) {
    let j = way.length - 1
    while (j > i && !clear(p, here, way[j])) j--
    out.push((here = way[j]))
    i = j + 1
  }
  return out
}
