// Isi layar besar di ruang monitoring: satu petak per server dengan beban CPU-nya, digambar ke canvas.
export const SCREEN_PX = { w: 1536, h: 640 }

// info: { title, queue, none, name(i), vm(n), state(status) }, sudah diterjemahkan.
export function drawScreen(g, servers, info, tone, font) {
  const { w, h } = SCREEN_PX
  g.fillStyle = '#17150f'
  g.fillRect(0, 0, w, h)
  g.textBaseline = 'alphabetic'
  g.fillStyle = '#f6efdc'
  g.font = `800 54px ${font}`
  g.fillText(info.title, 40, 76)
  g.font = `600 34px ${font}`
  g.textAlign = 'right'
  g.fillStyle = '#ffc61a'
  g.fillText(info.queue, w - 40, 74)
  g.textAlign = 'left'
  const n = servers.length
  if (!n) {
    g.fillStyle = '#bdb49b'
    g.fillText(info.none, 40, 150)
    return
  }
  const top = 112, H = h - top - 34, W = w - 80
  // Jumlah kolom yang membuat petak paling mendekati 2,2 : 1.
  let cols = 1, best = Infinity
  for (let c = 1; c <= n; c++) {
    const bad = Math.abs(Math.log(W / c / (H / Math.ceil(n / c)) / 2.2))
    if (bad < best) (best = bad, cols = c)
  }
  const rows = Math.ceil(n / cols), cw = W / cols, ch = Math.min(H / rows, 240), gap = Math.min(12, cw * 0.08)
  servers.forEach((s, i) => {
    const x = 40 + (i % cols) * cw, y = top + Math.floor(i / cols) * ch, bw = cw - gap, bh = ch - gap
    const load = s.status === 'down' || !s.vcpu ? 0 : Math.min(1, s.used_vcpu / s.vcpu)
    g.fillStyle = '#38331f'
    g.fillRect(x, y, bw, bh)
    g.fillStyle = tone[s.status]
    if (bw < 120 || bh < 62) { // kecil: isi petak dari bawah = beban CPU
      if (s.status === 'down') g.fillRect(x, y, bw, bh)
      else g.fillRect(x, y + bh - Math.max(bh * load, 3), bw, Math.max(bh * load, 3))
      return
    }
    const f = Math.min(bh * 0.24, bw * 0.12, 40)
    g.fillRect(x + f * 0.5, y + f * 0.62, f * 0.6, f * 0.6)
    g.fillStyle = '#f6efdc'
    g.font = `800 ${f}px ${font}`
    g.fillText(info.name(i), x + f * 1.4, y + f * 1.2, bw - f * 1.8)
    g.fillStyle = '#d8cfb4'
    g.font = `500 ${f * 0.8}px ${font}`
    g.fillText(s.status === 'running' ? `${info.vm(s.vms)}, CPU ${Math.round(load * 100)}%` : info.state(s.status), x + f * 0.5, y + f * 2.4, bw - f)
    g.fillStyle = '#17150f'
    g.fillRect(x + f * 0.5, y + bh - f, bw - f, f * 0.5)
    g.fillStyle = tone.running
    g.fillRect(x + f * 0.5, y + bh - f, (bw - f) * load, f * 0.5)
  })
}
