// Peta blok: membagi bidang w x h px menurut jumlah runner tiap pemilik, tanpa celah dan tanpa tumpang tindih.
// Pemilik yang bloknya terlalu kecil untuk memuat nama digabung ke satu blok terakhir (rest), jadi peta tetap
// terbaca berapa pun runner dan pemiliknya, di layar selebar apa pun.
const MAX = 40
const W = 74, H = 50 // ukuran blok terkecil yang masih memuat jumlah dan nama

// Squarified treemap: isi sisi terpendek baris demi baris selama bentuk bloknya masih makin mendekati persegi.
function fill(items, x, y, w, h) {
  const px = (w * h) / sum(items)
  const out = []
  for (let i = 0; i < items.length; ) {
    const side = Math.min(w, h)
    let area = 0, best = Infinity, j = i
    for (; j < items.length; j++) {
      const t = area + items[j].n * px
      const worst = Math.max(...items.slice(i, j + 1).map(({ n }) => Math.max((side * side * n * px) / (t * t), (t * t) / (side * side * n * px))))
      if (worst > best) break
      best = worst
      area = t
    }
    const deep = area / side
    let at = 0
    for (; i < j; i++) {
      const len = (items[i].n * px) / deep
      out.push(w >= h ? { ...items[i], x, y: y + at, w: deep, h: len } : { ...items[i], x: x + at, y, w: len, h: deep })
      at += len
    }
    if (w >= h) (x += deep, (w -= deep))
    else (y += deep, (h -= deep))
  }
  return out
}

const sum = (l) => l.reduce((s, o) => s + o.n, 0)

function lay(owners, k, w, h, total, count) {
  const items = owners.slice(0, k)
  if (k === count) return fill(items, 0, 0, w, h)
  const rest = { name: '', n: total - sum(items), rest: count - k }
  if (!k || rest.n < items[0].n) return fill([...items, rest], 0, 0, w, h)
  // Gabungan yang terbesar mendapat sisi kanan (layar lebar) atau bawah (HP), supaya pemilik terbanyak tetap di awal.
  const part = 1 - rest.n / total
  return w >= h
    ? [...fill(items, 0, 0, w * part, h), { ...rest, x: w * part, y: 0, w: w * (1 - part), h }]
    : [...fill(items, 0, 0, w, h * part), { ...rest, x: 0, y: h * part, w, h: h * (1 - part) }]
}

// owners: [{ name, n }], terbanyak dulu. total dan count: jumlah runner dan pemilik seluruhnya, bila owners hanya
// memuat yang terbanyak. Hasil: [{ name, n, rest?, x, y, w, h }], posisi dalam persen.
export function blocks(owners, w, h, total = sum(owners), count = owners.length) {
  if (!owners.length || !w || !h) return []
  let k = count > MAX ? MAX - 1 : owners.length
  let l = lay(owners, k, w, h, total, count)
  while (k && l.some((b) => b.w < W || b.h < H)) l = lay(owners, --k, w, h, total, count)
  return l.map((b) => ({ ...b, x: (b.x / w) * 100, y: (b.y / h) * 100, w: (b.w / w) * 100, h: (b.h / h) * 100 }))
}

// Tempat berdiri selebar size px di lantai tiap blok, tanpa menutupi tulisannya. l: [{ x, y, w, h, right, bottom }];
// right dan bottom: tepi tulisan di dalam blok.
export function perches(l, size) {
  const out = []
  for (const b of l) {
    const y = b.h - size - 2
    const from = b.bottom + 4 <= y ? 8 : b.right + 8
    if (y < 2) continue
    for (let x = b.w - size - 10; x >= from; x -= size * 2.4) out.push({ x: Math.round(b.x + x), y: Math.round(b.y + y) })
  }
  return out
}
