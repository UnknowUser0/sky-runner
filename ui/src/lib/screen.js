// Layar di ruang monitoring: satu petak per server dengan beban CPU-nya. Ukuran petak tetap dan layarnya yang
// memanjang mengikuti jumlah server. Baru setelah dinding penuh, petaknya mengecil dan barisnya bertambah.
const TILE = { w: 1.7, h: 0.95 }
const HEAD = 0.75, PAD = 0.2, ROOM_H = 3.85 // satuan dunia

export function screenLayout(n, maxW) {
  for (let k = 1; ; k *= 0.97) {
    const tw = TILE.w * k, th = TILE.h * k
    const rows = Math.min(Math.floor(ROOM_H / th), Math.max(1, Math.ceil(n / 4))), cols = Math.ceil(n / rows)
    const w = Math.max(6, cols * tw + 2 * PAD)
    if (w <= maxW) return { cols, rows, tw, th, w, h: HEAD + rows * th + PAD }
  }
}

// Menggambar bagian layar mulai dari x0 (satuan dunia) ke canvas g; px = piksel per satuan. Urutan server ke bawah
// lalu ke kanan, jadi server yang berdekatan nomornya tetap berdekatan di layar yang panjang.
// info: { title, queue, none, name(i), vm(n), state(status) }, sudah diterjemahkan.
export function drawScreen(g, L, x0, px, servers, info, tone, font) {
  const W = g.canvas.width, H = g.canvas.height
  g.setTransform(1, 0, 0, 1, 0, 0)
  g.fillStyle = '#0e0f11'
  g.fillRect(0, 0, W, H)
  g.setTransform(px, 0, 0, px, -x0 * px, 0)
  g.textBaseline = 'alphabetic'
  // Teks memakai satuan piksel, supaya ukuran hurufnya tidak di bawah batas browser.
  const text = (s, x, y, size, weight, color, max) => {
    g.save()
    g.scale(1 / px, 1 / px)
    g.font = `${weight} ${size * px}px ${font}`
    g.fillStyle = color
    g.fillText(s, x * px, y * px, max && max * px)
    g.restore()
  }
  g.textAlign = 'center'
  text(info.title, L.w / 2, 0.36, 0.27, 800, '#f4f5f6', L.w - 0.4)
  text(servers.length ? info.queue : info.none, L.w / 2, 0.62, 0.19, 600, '#ffc61a', L.w - 0.4)
  g.textAlign = 'left'
  const left = (L.w - L.cols * L.tw) / 2, gap = L.tw * 0.05, bw = L.tw - gap, bh = L.th - gap, f = bh * 0.25
  servers.forEach((s, i) => {
    const x = left + Math.floor(i / L.rows) * L.tw + gap / 2, y = HEAD + (i % L.rows) * L.th + gap / 2
    if (x + bw < x0 || x > x0 + W / px) return
    const load = s.status === 'down' || !s.vcpu ? 0 : Math.min(1, s.used_vcpu / s.vcpu)
    g.fillStyle = s.status === 'down' ? '#3a1d18' : '#24272b'
    g.fillRect(x, y, bw, bh)
    g.fillStyle = tone[s.status]
    g.fillRect(x + f * 0.5, y + f * 0.55, f * 0.6, f * 0.6)
    text(info.name(i), x + f * 1.4, y + f * 1.15, f, 800, '#f4f5f6', bw - f * 1.8)
    text(s.status === 'running' ? `${info.vm(s.vms)}, CPU ${Math.round(load * 100)}%` : info.state(s.status), x + f * 0.5, y + f * 2.35, f * 0.8, 500, '#c9ced4', bw - f)
    g.fillStyle = '#0e0f11'
    g.fillRect(x + f * 0.5, y + bh - f, bw - f, f * 0.5)
    g.fillStyle = tone.running
    g.fillRect(x + f * 0.5, y + bh - f, (bw - f) * load, f * 0.5)
  })
}
