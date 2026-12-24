// Datacenter 3D di /capacity: menggambar denah dari datacenter.js dan menjalankan si Kubus di dalamnya.
// Dimuat hanya oleh World.svelte (dan three.js hanya oleh berkas ini). Semua tulisan yang perlu dibaca ada di HTML.
import {
  BoxGeometry, BufferAttribute, BufferGeometry, CanvasTexture, Color, DirectionalLight, DoubleSide, Fog, Group, HemisphereLight,
  InstancedMesh, Matrix4, Mesh, MeshBasicMaterial, MeshLambertMaterial, PerspectiveCamera, Plane, PlaneGeometry, Raycaster,
  RepeatWrapping, Scene, SRGBColorSpace, Vector2, Vector3, WebGLRenderer,
} from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import { blocked, facing, PER_RACK, plan, RACK, route, slot, UNIT } from './datacenter.js'
import { createCrew } from './crew.js'
import { drawScreen, screenLayout } from './screen.js'

export const LED = { running: '#8be04e', idle: '#ffc61a', down: '#ff5a3c' }
// Aula beton dan baja: terang di siang hari, lampunya diredupkan di tema gelap.
const LOOK = {
  light: { sky: '#e4e7e9', floor: '#c3c6c8', seam: '#a3a7aa', room: '#4a5058', wall: '#f3f4f4', skirt: '#b9bdc0', roof: '#a9adb1', steel: '#8d9297', beam: '#dcdedf', crac: '#cfd2d3', rack: '#1b1d20', post: '#33363b', server: '#8b9097', dead: '#4c4f54', sun: 1.5, sky2: 2.5 },
  dark: { sky: '#101214', floor: '#565a5e', seam: '#3c3f43', room: '#24282d', wall: '#4b4f54', skirt: '#303338', roof: '#2b2e32', steel: '#4d5156', beam: '#3e4146', crac: '#676b70', rack: '#141517', post: '#2a2d31', server: '#7b8087', dead: '#3b3e43', sun: 0.9, sky2: 1.9 },
}
const CABLES = ['#2f7fd6', '#2f7fd6', '#e8b923', '#1d1f22', '#3fa66a', '#1d1f22', '#e0e3e5']
const CEIL = 6.8, LAMP = 5.7, TRAY = 3.95, CAM_TOP = 5
const EYE = 1.55 // tinggi mata di tampilan POV
const FONT = '"Albert Sans Variable", sans-serif'
const SPEED = 5.2

export function createWorld(el, { calm, onnear, onview, onlock, onlost }) {
  const renderer = new WebGLRenderer({ antialias: true, powerPreference: 'low-power' })
  const canvas = renderer.domElement
  el.append(canvas)
  const camera = new PerspectiveCamera(50, 1, 0.1, 300)
  const scene = new Scene()
  let p, room, roof, floor, servers = [], leds, bars, bodies, panels = [], screenInfo, dark = false
  const me = { x: 0, z: 0, face: 0, way: [], done: null, moving: false, still: 0, hop: 0, y: 0, vy: 0, sway: 0, stride: 0 }
  // mode: '' di belakang Kubus, 'pov' dari matanya, 'above' seluruh ruangan. want: arah yang dituju saat menoleh sendiri.
  const view = { yaw: 0, pitch: 0.24, tilt: 0.04, dist: 6.4, mode: '', want: null, snap: true, held: false }
  const keys = new Set()
  let picked = -1, near = ''

  // Si Kubus: bentuk dan warnanya sama dengan Kubus.svelte.
  const kubus = new Group(), body = new Group(), eyes = new Group()
  const box = (w, h, d, color, x, y, z, to = body) => {
    const m = new Mesh(new BoxGeometry(w, h, d), new MeshLambertMaterial({ color }))
    m.position.set(x, y, z)
    to.add(m)
    return m
  }
  box(0.8, 0.64, 0.8, '#ffc61a', 0, 0.6, 0)
  box(0.8, 0.14, 0.8, '#d29e00', 0, 0.21, 0)
  const feet = [box(0.13, 0.16, 0.2, '#ffc61a', -0.2, 0.08, 0, kubus), box(0.13, 0.16, 0.2, '#ffc61a', 0.2, 0.08, 0, kubus)]
  const lids = [box(0.12, 0.21, 0.02, '#17150f', -0.12, 0.63, 0.41, eyes), box(0.12, 0.21, 0.02, '#17150f', 0.16, 0.63, 0.41, eyes)]
  box(0.16, 0.05, 0.02, '#17150f', 0.02, 0.41, 0.41, eyes)
  body.add(eyes)
  kubus.add(body)
  const shade = new Mesh(new PlaneGeometry(1.1, 1.1).rotateX(-Math.PI / 2), new MeshBasicMaterial({ color: '#000', transparent: true, opacity: 0.22, depthWrite: false }))
  shade.position.y = 0.012
  kubus.add(shade)
  const mark = new Mesh(new PlaneGeometry(0.7, 0.7).rotateX(-Math.PI / 2), new MeshBasicMaterial({ color: '#ff7a45', transparent: true, opacity: 0.8, depthWrite: false }))
  mark.visible = false
  const sky = new HemisphereLight('#ffffff', '#8f959b', 2.5)
  scene.add(kubus, mark, sky)
  const sun = new DirectionalLight('#ffffff', 1.5)
  sun.position.set(3, 9, 7)
  scene.add(sun)

  const crew = createCrew(scene, calm)

  const paint = (w, h, draw) => {
    const c = document.createElement('canvas')
    ;(c.width = w), (c.height = h)
    draw(c.getContext('2d'), c)
    const t = new CanvasTexture(c)
    t.colorSpace = SRGBColorSpace
    t.anisotropy = 8
    return t
  }
  const free = (o) => o.traverse((m) => {
    m.geometry?.dispose()
    for (const a of [m.material ?? []].flat()) (a.map?.dispose(), a.dispose())
    m.dispose?.()
  })
  const flat = (w, h, material, x, y, z) => {
    const m = new Mesh(new PlaneGeometry(w, h), material)
    m.position.set(x, y, z)
    room.add(m)
    return m
  }

  // Banyak balok sewarna dalam satu gambar: [lebar, tinggi, tebal, x, y, z].
  const boxes = (list, material, to = room) => {
    const m = new InstancedMesh(new BoxGeometry(1, 1, 1), material, list.length), M = new Matrix4()
    list.forEach(([w, h, d, x, y, z], i) => m.setMatrixAt(i, M.makeScale(w, h, d).setPosition(x, y, z)))
    to.add(m)
    return m
  }
  const matte = (color) => new MeshLambertMaterial({ color })
  const glow = (color) => new MeshBasicMaterial({ color, fog: false })
  const tiled = (t, x, y) => ((t.wrapS = t.wrapT = RepeatWrapping), t.repeat.set(x, y), t)
  const steps = (from, to, by) => Array.from({ length: Math.max(0, Math.floor((to - from) / by) + 1) }, (_, i) => from + i * by)

  function build() {
    if (room) (scene.remove(room), free(room))
    room = new Group()
    roof = new Group()
    room.add(roof)
    const c = LOOK[dark ? 'dark' : 'light'], s = p.side, half = s / 2, wall = p.wall
    const rows = p.solids.filter((o) => o.h === RACK.h)
    scene.background = new Color(c.sky)
    scene.fog = new Fog(c.sky, 40, 40 + s * 2)
    ;(sun.intensity = c.sun), (sky.intensity = c.sky2)

    // Lantai beton poles: pelat 5 satuan dengan noda halus. Sedikit tembus, sehingga pantulan di bawahnya terlihat.
    const concrete = paint(512, 512, (g) => {
      g.fillStyle = c.floor; g.fillRect(0, 0, 512, 512)
      for (let i = 0; i < 260; i++) {
        const x = Math.random() * 512, y = Math.random() * 512, r = 20 + Math.random() * 90, f = g.createRadialGradient(x, y, 0, x, y, r), v = Math.random() < 0.5 ? '255,255,255' : '40,44,48'
        f.addColorStop(0, `rgba(${v},0.035)`); f.addColorStop(1, `rgba(${v},0)`)
        g.fillStyle = f; g.fillRect(x - r, y - r, 2 * r, 2 * r)
      }
      for (let i = 0; i < 2600; i++) { g.fillStyle = `rgba(${i % 2 ? '255,255,255' : '30,34,38'},0.09)`; g.fillRect(Math.random() * 512, Math.random() * 512, 1.5, 1.5) }
      g.strokeStyle = c.seam; g.lineWidth = 2; g.strokeRect(0, 0, 512, 512)
    })
    floor = flat(s, s, new MeshLambertMaterial({ map: tiled(concrete, s / 5, s / 5), transparent: true }), 0, 0, 0)
    floor.rotation.x = -Math.PI / 2
    flat(s, wall + half, matte(c.room), 0, 0.006, (wall - half) / 2).rotation.x = -Math.PI / 2 // karpet ruang monitoring

    // Bayangan lembut di kaki rak dan meja.
    const soft = paint(128, 128, (g) => { g.filter = 'blur(9px)'; g.fillStyle = '#000'; g.fillRect(24, 24, 80, 80) })
    for (const o of [...rows, ...p.desks]) flat((o.x1 - o.x0) * 1.12 + 0.9, (o.z1 - o.z0) * 1.6 + 0.6, new MeshBasicMaterial({ map: soft, transparent: true, opacity: 0.5, depthWrite: false }), (o.x0 + o.x1) / 2, 0.01, (o.z0 + o.z1) / 2).rotation.x = -Math.PI / 2

    // Dinding panel putih, satu sisi: dari luar tembus pandang, jadi tidak pernah menutupi kamera dari atas.
    const panel = paint(128, 256, (g) => {
      g.fillStyle = c.wall; g.fillRect(0, 0, 128, 256)
      g.fillStyle = c.skirt; g.fillRect(0, 0, 1.5, 256); g.fillRect(0, 84, 128, 1); g.fillRect(0, 246, 128, 10)
    })
    const side = () => new MeshLambertMaterial({ map: tiled(panel, Math.round(s / 2.4), 1) })
    flat(s, CEIL, side(), 0, CEIL / 2, -half)
    flat(s, CEIL, side(), 0, CEIL / 2, half).rotation.y = Math.PI
    flat(s, CEIL, side(), -half, CEIL / 2, 0).rotation.y = Math.PI / 2
    flat(s, CEIL, side(), half, CEIL / 2, 0).rotation.y = -Math.PI / 2
    const bays = steps(-half + 0.15, half, (s - 0.3) / Math.max(2, Math.round(s / 6))) // jarak tiang dan balok atap

    // Atap: seng bergelombang, balok baja, lampu, jalur kabel, pendingin, dan pipa. Hilang saat dilihat dari atas.
    const sheet = paint(64, 8, (g) => { const f = g.createLinearGradient(0, 0, 64, 0); f.addColorStop(0, c.roof); f.addColorStop(0.45, c.beam); f.addColorStop(0.55, c.steel); f.addColorStop(1, c.roof); g.fillStyle = f; g.fillRect(0, 0, 64, 8) })
    const top = flat(s, s, new MeshBasicMaterial({ map: tiled(sheet, s / 0.6, 1) }), 0, CEIL, 0)
    top.rotation.x = Math.PI / 2
    roof.add(top)
    boxes([...bays.map((z) => [s, 0.42, 0.2, 0, CEIL - 0.21, z]), ...bays.flatMap((z) => [-1, 1].map((k) => [0.24, CEIL, 0.3, k * (half - 0.12), CEIL / 2, z]))], matte(c.beam), roof)
    boxes(steps(-half + 1.5, half, 3).map((x) => [0.1, 0.16, s, x, CEIL - 0.5, 0]), matte(c.steel), roof)
    boxes(steps(-half + 3, half, 9).map((x) => [0.07, 0.07, s, x, CEIL - 0.72, 0]), matte('#a33a2c'), roof)
    boxes([[0.34, 0.34, s, -half + 0.9, LAMP + 0.1, 0], [0.22, 0.22, s, -half + 1.4, LAMP + 0.2, 0]], matte(c.rack), roof)

    const aisles = [...new Set(rows.map((r) => r.z1 + 1.5)), half - 2.2, wall + 0.9], xs = steps(-half + 2, half - 1.4, 3.1)
    const lamps = boxes([...aisles.flatMap((z) => xs.map((x) => [2.5, 0.07, 0.16, x, LAMP, z])), ...xs.map((x) => [2.5, 0.05, 0.1, x, LAMP, wall - 3])], glow('#ffffff'), roof)
    boxes([...aisles, wall - 3].map((z) => [s - 1.4, 0.07, 0.24, 0, LAMP + 0.07, z]), matte(c.steel), roof)
    boxes(aisles.flatMap((z) => xs.map((x) => [0.02, CEIL - LAMP, 0.02, x, (CEIL + LAMP) / 2, z])), matte(c.steel), roof)

    // Jalur kabel: satu di atas tiap baris rak, satu induk di ujung kiri tiap blok.
    const rail = [], cable = CABLES.map(() => []), mains = [...new Set(rows.map((r) => r.x0 - 0.7))], south = Math.max(...rows.map((r) => r.z1))
    for (const r of rows) {
      const x0 = r.x0 - 1, x1 = r.x1 + 0.2, w = x1 - x0, x = (x0 + x1) / 2, z = (r.z0 + r.z1) / 2
      rail.push([w, 0.1, 0.03, x, TRAY, z - 0.32], [w, 0.1, 0.03, x, TRAY, z + 0.32])
      for (const q of steps(x0 + 0.2, x1, 0.45)) rail.push([0.03, 0.03, 0.64, q, TRAY - 0.04, z])
      for (const q of steps(x0 + 0.6, x1, 2.6)) rail.push([0.025, CEIL - TRAY, 0.025, q, (CEIL + TRAY) / 2, z - 0.32], [0.025, CEIL - TRAY, 0.025, q, (CEIL + TRAY) / 2, z + 0.32])
      cable.forEach((l, k) => l.push([w - 0.05, 0.05 + (k % 3) * 0.02, 0.07, x, TRAY + 0.02, z - 0.25 + k * 0.083]))
      // Turunan kabel ke tiap rak.
      for (const o of p.racks) if (o.z === z && o.x > r.x0 && o.x < r.x1) [0, 3, 6].forEach((k) => cable[k].push([0.022, TRAY - RACK.h, 0.022, o.x + 0.3 + k * 0.012, (TRAY + RACK.h) / 2, z - 0.36]))
    }
    for (const x of mains) {
      const z0 = wall + 0.2, z1 = south, d = z1 - z0, z = (z0 + z1) / 2, y = TRAY + 0.25
      rail.push([0.03, 0.1, d, x - 0.36, y, z], [0.03, 0.1, d, x + 0.36, y, z])
      for (const q of steps(z0 + 0.2, z1, 0.45)) rail.push([0.72, 0.03, 0.03, x, y - 0.04, q])
      for (const q of steps(z0 + 1, z1, 3)) rail.push([0.025, CEIL - y, 0.025, x - 0.36, (CEIL + y) / 2, q], [0.025, CEIL - y, 0.025, x + 0.36, (CEIL + y) / 2, q])
      cable.forEach((l, k) => l.push([0.08, 0.06 + (k % 3) * 0.02, d - 0.05, x - 0.28 + k * 0.093, y + 0.02, z]))
    }
    boxes(rail, matte(c.steel), roof)
    cable.forEach((l, k) => boxes(l, matte(CABLES[k]), roof))

    // Pendingin ruangan menggantung di sisi kanan, kisinya menghadap ke dalam.
    const grille = paint(128, 64, (g) => {
      g.fillStyle = c.crac; g.fillRect(0, 0, 128, 64); g.fillStyle = '#1f2225'; g.fillRect(8, 8, 52, 48); g.fillRect(68, 8, 52, 48)
      g.fillStyle = '#4b5056'; for (let y = 10; y < 56; y += 4) (g.fillRect(8, y, 52, 1), g.fillRect(68, y, 52, 1))
    })
    const skin = matte(c.crac), vent = new MeshLambertMaterial({ map: grille })
    const units = steps(wall + 2.5, half - 1.5, 6.5)
    boxes(units.map((z) => [1.7, 1.25, 2.9, half - 1.35, 5.1, z]), [skin, vent, skin, skin, skin, skin], roof)
    boxes(units.flatMap((z) => [[0.05, 1.2, 0.05, half - 0.7, 6.2, z - 1.2], [0.05, 1.2, 0.05, half - 0.7, 6.2, z + 1.2], [0.05, 1.2, 0.05, half - 2, 6.2, z - 1.2], [0.05, 1.2, 0.05, half - 2, 6.2, z + 1.2]]), matte(c.steel), roof)
    boxes(units.map((z) => [0.07, 3.9, 0.07, half - 0.3, 2.6, z + 1]), matte('#2f7fd6'), roof) // pipa air dingin

    // Sekat kaca ruang monitoring dengan rangka hitam.
    const frame = []
    for (const g of p.glass) {
      const w = g.x1 - g.x0, x = (g.x0 + g.x1) / 2, n = Math.max(1, Math.round(w / 2.4))
      flat(w, g.h, new MeshBasicMaterial({ color: '#bfe3f5', transparent: true, opacity: 0.12, side: DoubleSide, depthWrite: false }), x, g.h / 2, wall)
      for (let i = 0; i <= n; i++) frame.push([0.06, g.h, 0.08, g.x0 + (w * i) / n, g.h / 2, wall])
      frame.push([w, 0.08, 0.1, x, 0.04, wall])
    }
    boxes([...frame, [s, 0.14, 0.14, 0, p.glass[0].h, wall]], matte(c.rack))

    // Meja operator dengan tiga monitor kecil.
    boxes(p.desks.flatMap((d) => { const x = (d.x0 + d.x1) / 2, z = (d.z0 + d.z1) / 2; return [[3.6, 0.07, 0.8, x, d.h, z], [0.08, d.h, 0.7, d.x0 + 0.1, d.h / 2, z], [0.08, d.h, 0.7, d.x1 - 0.1, d.h / 2, z], ...[-1.1, 0, 1.1].flatMap((k) => [[0.95, 0.56, 0.05, x + k, d.h + 0.42, z - 0.15], [0.08, 0.2, 0.08, x + k, d.h + 0.1, z - 0.15]])] }), matte(c.rack))
    const desktop = paint(128, 72, (g) => {
      g.fillStyle = '#14202b'; g.fillRect(0, 0, 128, 72); g.fillStyle = '#5fb2ea'
      for (let i = 0; i < 14; i++) g.fillRect(8 + i * 8, 64 - (10 + ((i * 37) % 40)), 5, 10 + ((i * 37) % 40))
    })
    for (const d of p.desks) for (const k of [-1.1, 0, 1.1]) flat(0.87, 0.48, new MeshBasicMaterial({ map: desktop }), (d.x0 + d.x1) / 2 + k, d.h + 0.42, (d.z0 + d.z1) / 2 - 0.12)

    // Layar besar: selebar yang dibutuhkan jumlah server, dibagi beberapa tekstur supaya tulisannya tajam.
    const L = screenLayout(servers.length, s - 2), px = Math.min(220, Math.max(160, 110 / L.tw)), parts = Math.ceil(L.w / 7), pw = L.w / parts
    const mid = Math.max(0.95 + L.h / 2, 2.5)
    boxes([[L.w + 0.24, L.h + 0.24, 0.1, 0, mid, -half + 0.06]], matte('#0e0f11'))
    p.tv = { ...L, px }
    panels = Array.from({ length: parts }, (_, i) => {
      const tex = paint(Math.round(pw * px), Math.round(L.h * px), () => {})
      return { tex, x0: i * pw, w: pw, key: '', mesh: flat(pw, L.h, new MeshBasicMaterial({ map: tex, fog: false }), -L.w / 2 + (i + 0.5) * pw, mid, -half + 0.12) }
    })

    // Rak: panel samping, atap, punggung, alas, tiang depan, lalu nomor di atasnya.
    const R = RACK, shell = [], post = []
    for (const r of p.racks) {
      for (const k of [-1, 1]) {
        shell.push([0.04, R.h, R.d, r.x + k * (R.w / 2 - 0.02), R.h / 2, r.z])
        post.push([0.09, R.h - 0.3, 0.05, r.x + k * (R.w / 2 - 0.06), R.h / 2 - 0.02, r.z + R.d / 2 - 0.02])
      }
      shell.push([R.w, 0.18, R.d, r.x, R.h - 0.09, r.z], [R.w, R.h, 0.05, r.x, R.h / 2, r.z - R.d / 2 + 0.03], [R.w, 0.12, R.d, r.x, 0.06, r.z], [R.w - 0.02, 0.2, 0.55, r.x, R.h + 0.1, r.z - 0.25])
    }
    for (const r of rows) for (const x of [r.x0 - 0.005, r.x1 + 0.005]) post.push([0.012, 0.02, R.d - 0.1, x, 1.3, (r.z0 + r.z1) / 2], [0.012, R.h - 0.2, 0.02, x, R.h / 2, r.z0 + 0.1], [0.012, R.h - 0.2, 0.02, x, R.h / 2, r.z1 - 0.1])
    const solid = [boxes(shell, matte(c.rack)), boxes(post, matte(c.post))]
    room.add(numbers())

    // Server: muka berisi bilah disk dan ventilasi, lampu status dengan deretan lampu aktivitas, dan batang beban CPU.
    const n = servers.length
    if (n) {
      const front = paint(512, 112, (g) => {
        g.fillStyle = '#6f747a'; g.fillRect(0, 0, 512, 112)
        g.fillStyle = '#c9cdd1'; g.fillRect(0, 0, 512, 4); g.fillRect(4, 14, 12, 84); g.fillRect(496, 14, 12, 84)
        for (let i = 0; i < 8; i++) for (let j = 0; j < 2; j++) {
          const x = 28 + i * 36, y = 14 + j * 43
          g.fillStyle = '#24272b'; g.fillRect(x, y, 32, 39); g.fillStyle = '#7d838a'; g.fillRect(x + 3, y + 3, 26, 5)
          g.fillStyle = '#3d4146'; for (let k = 0; k < 4; k++) g.fillRect(x + 4, y + 13 + k * 5, 18, 2)
        }
        g.fillStyle = '#1b1d20'; g.fillRect(324, 14, 164, 84)
        g.fillStyle = '#0c0d0e'; g.fillRect(0, 107, 512, 5)
      })
      const plain = matte('#9a9fa5'), W = R.w - 0.2
      bodies = new InstancedMesh(new BoxGeometry(W, UNIT - 0.025, R.d - 0.2), [plain, plain, plain, plain, new MeshLambertMaterial({ map: front }), plain], n)
      const dot = (size, x, y) => new BoxGeometry(size, size, 0.02).translate(x, y, 0)
      leds = new InstancedMesh(mergeGeometries([dot(0.08, 0.42, 0.045), ...Array.from({ length: 16 }, (_, i) => dot(0.018, -0.435 + (i % 8) * 0.0773, i < 8 ? 0.028 : -0.065))]), glow('#fff'), n)
      bars = new InstancedMesh(new BoxGeometry(1, 0.045, 0.02).translate(0.5, 0, 0), glow('#fff'), n)
      room.add(bodies, leds, bars)
      solid.push(bodies, leds, bars)
    }
    scene.add(room)
    status()

    // Pantulan di beton poles: benda yang sama, dicerminkan ke bawah lantai yang sedikit tembus.
    const below = new Group()
    below.scale.y = -1
    for (const m of [...solid, lamps, ...panels.map((q) => q.mesh)]) {
      const twin = m.isInstancedMesh ? new InstancedMesh(m.geometry, m.material, m.count) : new Mesh(m.geometry, m.material)
      if (m.isInstancedMesh) ((twin.instanceMatrix = m.instanceMatrix), (twin.instanceColor = m.instanceColor))
      twin.position.copy(m.position)
      below.add(twin)
    }
    room.add(below)
  }

  // Nomor rak: satu tekstur berisi semua nomor, satu bidang per rak.
  function numbers() {
    const n = p.racks.length, cols = 8, rows = Math.ceil(n / cols)
    const map = paint(cols * 96, rows * 32, (g) => {
      g.fillStyle = '#ffc61a'; g.font = `800 25px ${FONT}`; g.textAlign = 'center'; g.textBaseline = 'middle'
      for (let i = 0; i < n; i++) g.fillText(String(i + 1), (i % cols) * 96 + 48, Math.floor(i / cols) * 32 + 17)
    })
    const pos = [], uv = [], idx = []
    p.racks.forEach((r, i) => {
      const x = r.x, z = r.z + RACK.d / 2 + 0.005, y = RACK.h - 0.09, a = i % cols, b = Math.floor(i / cols)
      pos.push(x - 0.27, y - 0.09, z, x + 0.27, y - 0.09, z, x + 0.27, y + 0.09, z, x - 0.27, y + 0.09, z)
      const [u0, u1, v0, v1] = [a / cols, (a + 1) / cols, 1 - (b + 1) / rows, 1 - b / rows]
      uv.push(u0, v0, u1, v0, u1, v1, u0, v1)
      idx.push(...[0, 1, 2, 0, 2, 3].map((k) => k + i * 4))
    })
    const g = new BufferGeometry()
    g.setAttribute('position', new BufferAttribute(new Float32Array(pos), 3))
    g.setAttribute('uv', new BufferAttribute(new Float32Array(uv), 2))
    g.setIndex(idx)
    return new Mesh(g, new MeshBasicMaterial({ map, transparent: true }))
  }

  const tint = Object.fromEntries(Object.entries(LED).map(([k, v]) => [k, new Color(v)]))
  function status() {
    // Hanya bagian layar yang isinya berubah yang digambar dan dikirim ulang ke GPU.
    const left = (p.tv.w - p.tv.cols * p.tv.tw) / 2, column = (x) => Math.floor((x - left) / p.tv.tw)
    for (const q of panels) {
      const from = Math.max(0, column(q.x0) * p.tv.rows), to = Math.max(0, (column(q.x0 + q.w) + 1) * p.tv.rows)
      const key = JSON.stringify([screenInfo.title, screenInfo.queue, screenInfo.name(0), servers.slice(from, to)])
      if (key === q.key) continue
      q.key = key
      drawScreen(q.tex.image.getContext('2d'), p.tv, q.x0, p.tv.px, servers, screenInfo, LED, FONT)
      q.tex.needsUpdate = true
    }
    if (!servers.length) return
    const c = LOOK[dark ? 'dark' : 'light'], on = new Color(c.server), off = new Color(c.dead), hot = new Color('#ff7a45'), M = new Matrix4()
    servers.forEach((s, i) => {
      const at = slot(p, i), out = s.status === 'down' ? 0.22 : 0 // server mati ditarik keluar, jadi terlihat tanpa warna
      const z = at.z + 0.06 + out, front = z + (RACK.d - 0.2) / 2
      bodies.setMatrixAt(i, M.makeTranslation(at.x, at.y, z))
      bodies.setColorAt(i, i === picked ? hot : out ? off : on)
      leds.setMatrixAt(i, M.makeTranslation(at.x, at.y, front + 0.005))
      leds.setColorAt(i, tint[s.status])
      const load = s.status === 'down' || !s.vcpu ? 0 : Math.min(1, s.used_vcpu / s.vcpu)
      bars.setMatrixAt(i, M.makeScale(Math.max(0.001, load * 0.32), load ? 1 : 0.001, 1).setPosition(at.x + 0.165, at.y - 0.06, front + 0.005))
      bars.setColorAt(i, tint.running)
    })
    for (const m of [bodies, leds, bars]) {
      m.instanceMatrix.needsUpdate = true
      m.instanceColor.needsUpdate = true
      m.computeBoundingSphere() // dipakai pemangkasan dan klik
    }
  }

  // Lampu server yang berjalan berkedip tidak serempak, seperti lampu aktivitas disk.
  const dim = new Color()
  let blinkAt = 0
  function blink(t) {
    if (calm() || !servers.length || t - blinkAt < 130) return false
    blinkAt = t
    let any = false
    servers.forEach((s, i) => {
      if (s.status !== 'running') return
      any = true
      leds.setColorAt(i, dim.copy(tint.running).multiplyScalar(Math.random() < 0.35 ? 0.3 : 1))
    })
    if (any) leds.instanceColor.needsUpdate = true
    return any
  }

  // Kamera di belakang Kubus. Bila rak menutupi pandangan, kamera naik sampai Kubus terlihat.
  const eye = new Vector3(), aim = new Vector3()
  function hidden(pitch, dist) {
    for (let k = 1; k < 26; k++) {
      const d = (dist * k) / 26, y = 0.7 + Math.sin(pitch) * d
      if (y > RACK.h) return false
      const x = me.x + Math.sin(view.yaw) * Math.cos(pitch) * d, z = me.z + Math.cos(view.yaw) * Math.cos(pitch) * d
      if (p.solids.some((s) => !s.clear && y < s.h && x > s.x0 && x < s.x1 && z > s.z0 && z < s.z1)) return true
    }
    return false
  }
  // Sejauh apa kamera bisa mundur sebelum menabrak dinding atau lampu.
  function reach(pitch, dist) {
    const lim = p.side / 2 - 0.35, dx = Math.sin(view.yaw) * Math.cos(pitch), dz = Math.cos(view.yaw) * Math.cos(pitch), dy = Math.sin(pitch)
    for (const [d, at] of [[dx, me.x], [dz, me.z]]) if (Math.abs(d) > 0.01) dist = Math.min(dist, (lim - Math.sign(d) * at) / Math.abs(d))
    return Math.max(1.3, Math.min(dist, (CAM_TOP - 1.15) / dy))
  }
  const watching = () => view.mode === '' && me.z < p.wall - 3.6
  function follow(dt) {
    const above = view.mode === 'above', pov = view.mode === 'pov', tall = camera.aspect < 0.8, half = p.side / 2
    if (view.want !== null) {
      view.yaw = calm() ? view.want : turn(view.yaw, view.want, 1 - Math.exp(-dt * 5))
      if (Math.abs(Math.sin((view.yaw - view.want) / 2)) < 0.002) view.want = null
    }
    const fov = pov ? 68 : tall ? 64 : watching() ? 58 : 50, tan = Math.tan((fov * Math.PI) / 360)
    scene.fog.near = above ? 1e4 : 40 // dari atas semuanya jauh, jadi tanpa kabut
    scene.fog.far = above ? 2e4 : 40 + p.side * 2
    floor.material.opacity = above ? 1 : 0.86
    if (above) {
      const far = ((half / tan) * 1.24) / Math.min(1, camera.aspect)
      eye.set(0, far * 0.92 + 4, far * 0.42 + 1)
      aim.set(0, 0, -p.side * 0.05)
    } else if (pov) {
      // Kepala naik turun sedikit mengikuti langkah.
      me.sway += ((me.moving && !me.y && !calm() ? 1 : 0) - me.sway) * Math.min(1, dt * 8)
      const y = EYE + me.y + Math.sin(me.stride * 2.4) * 0.035 * me.sway
      eye.set(me.x, y, me.z)
      aim.set(me.x - Math.sin(view.yaw) * Math.cos(view.tilt) * 4, y - Math.sin(view.tilt) * 4, me.z - Math.cos(view.yaw) * Math.cos(view.tilt) * 4)
    } else if (watching()) {
      // Di depan layar: kamera setinggi layar dan ikut bergeser sepanjang layar bersama Kubus.
      const z = Math.min(p.wall - 0.3, Math.max(7.5 - half, me.z + 4.4)), sees = tan * camera.aspect
      const edge = Math.max(0, p.tv.w / 2 + 0.3 - sees * (z + half)), keep = sees * (z - me.z) * 0.8
      const x = Math.max(me.x - keep, Math.min(me.x + keep, Math.max(-edge, Math.min(edge, me.x))))
      eye.set(x, 3.2, z)
      aim.set(x, 3, -half)
    } else {
      let pitch = view.pitch, dist = reach(pitch, view.dist)
      while (pitch < 1.35 && hidden(pitch, dist)) dist = reach((pitch += 0.06), view.dist)
      eye.set(me.x + Math.sin(view.yaw) * Math.cos(pitch) * dist, 1.15 + Math.sin(pitch) * dist, me.z + Math.cos(view.yaw) * Math.cos(pitch) * dist)
      aim.set(me.x, tall ? 1.15 : 1.5, me.z)
    }
    // Saat berpindah tampilan kamera meluncur; setelah sampai di POV ia menempel, supaya mouse terasa langsung.
    const gap = camera.position.distanceTo(eye)
    if (pov && gap < 0.03) view.held = true
    const k = view.snap || view.held || calm() ? 1 : 1 - Math.exp(-dt * (pov ? 10 : 6))
    view.snap = false
    const moved = gap > 0.004 || lookAt.distanceTo(aim) > 0.004 || Math.abs(camera.fov - fov) > 0.05
    camera.position.lerp(eye, k)
    lookAt.lerp(aim, k)
    camera.lookAt(lookAt)
    if (camera.fov !== fov) {
      camera.fov = Math.abs(camera.fov - fov) < 0.05 ? fov : camera.fov + (fov - camera.fov) * k
      camera.updateProjectionMatrix()
    }
    roof.visible = camera.position.y < CEIL
    kubus.visible = !pov || camera.position.distanceTo(eye) > 1.5
    return moved
  }
  function setMode(mode) {
    if (view.mode === mode) return
    if (mode === 'pov') view.tilt = 0.04
    if (view.mode === 'pov') me.face = view.yaw + Math.PI
    view.held = false
    ;(me.y = 0), (me.vy = 0)
    view.mode = mode
    if (mode !== 'pov' && document.pointerLockElement === canvas) document.exitPointerLock()
    onview(mode)
  }
  const lookAt = new Vector3()

  const DIR = { KeyW: [0, -1], ArrowUp: [0, -1], KeyS: [0, 1], ArrowDown: [0, 1], KeyA: [-1, 0], ArrowLeft: [-1, 0], KeyD: [1, 0], ArrowRight: [1, 0] }
  function walk(dt) {
    let dx = 0, dz = 0, speed = SPEED
    const pov = view.mode === 'pov', turning = pov ? keys.has('ArrowLeft') - keys.has('ArrowRight') : 0
    if (turning) ((view.want = null), (view.yaw += turning * dt * 2)) // tanpa mouse: panah kiri dan kanan menoleh
    for (const k of keys) if (DIR[k] && !(pov && (k === 'ArrowLeft' || k === 'ArrowRight'))) (dx += DIR[k][0], dz += DIR[k][1])
    if (keys.has('ShiftLeft') || keys.has('ShiftRight')) speed *= 1.8
    if (pov && !me.y && keys.has('Space')) me.vy = 4.4
    if (me.vy || me.y) {
      me.y = Math.max(0, me.y + me.vy * dt)
      me.vy = me.y ? me.vy - 13 * dt : 0
    }
    if (dx || dz) {
      stopWay()
      view.want = null
      const l = Math.hypot(dx, dz), yaw = watching() ? 0 : view.yaw, c = Math.cos(yaw), s = Math.sin(yaw)
      ;[dx, dz] = [(dx * c + dz * s) / l, (dz * c - dx * s) / l]
    } else if (me.way.length) {
      speed = me.pace
      const to = me.way[0], d = Math.hypot(to.x - me.x, to.z - me.z)
      if (d <= speed * dt * 1.01) {
        ;(me.x = to.x), (me.z = to.z)
        me.way.shift()
        if (!me.way.length) stopWay(true)
        return true
      }
      ;(dx = (to.x - me.x) / d), (dz = (to.z - me.z) / d)
    }
    me.moving = !!(dx || dz)
    if (!me.moving) return false
    const x = me.x + dx * speed * dt, z = me.z + dz * speed * dt, auto = me.way.length > 0
    if (auto || !blocked(p, x, me.z)) me.x = x // sepanjang rak ia bergeser, tidak tersangkut
    if (auto || !blocked(p, me.x, z)) me.z = z
    me.face = Math.atan2(dx, dz)
    me.stride += speed * dt
    if (auto && view.mode === 'pov') view.want = me.face + Math.PI // berjalan sendiri: mata mengikuti arah jalan
    return true
  }
  function stopWay(arrived) {
    me.way = []
    mark.visible = false
    const f = me.done
    me.done = null
    if (arrived) f?.()
  }
  const turn = (a, b, k) => a + Math.atan2(Math.sin(b - a), Math.cos(b - a)) * k

  function pose(dt, t) {
    me.still = me.moving ? 0 : me.still + dt
    // Diam sebentar: menoleh ke pengunjung, kecuali sedang menunjukkan layar.
    const want = me.still > 0.9 && view.mode === '' ? Math.atan2(camera.position.x - me.x, camera.position.z - me.z) : me.face
    const before = kubus.rotation.y
    kubus.rotation.y = calm() ? want : turn(before, want, 1 - Math.exp(-dt * 10))
    kubus.position.set(me.x, 0, me.z)
    let live = Math.abs(kubus.rotation.y - before) > 0.002
    if (!calm() && (me.moving || me.hop > 0)) {
      me.hop = (me.hop + dt * 3.4) % 1
      if (!me.moving && me.hop < dt * 3.4) me.hop = 0
      const up = Math.sin(me.hop * Math.PI)
      body.position.y = up * 0.28
      body.scale.set(1.08 - up * 0.12, 0.88 + up * 0.18, 1.08 - up * 0.12)
      feet.forEach((f, i) => { f.position.y = 0.08 + up * 0.2; f.position.z = (i ? 1 : -1) * Math.cos(me.hop * Math.PI) * 0.12 })
      live = true
    } else {
      body.position.y = 0
      body.scale.setScalar(1)
      feet.forEach((f) => f.position.set(f.position.x, 0.08, 0))
    }
    const shut = !calm() && t % 4200 < 140
    if ((lids[0].scale.y < 1) !== shut) live = true
    lids.forEach((l) => (l.scale.y = shut ? 0.12 : 1))
    kubus.scale.setScalar(view.mode === 'above' ? Math.max(1, p.side / 16) : 1) // dari atas ia tetap terlihat
    return live
  }

  function tell() {
    const rack = facing(p, me.x, me.z), next = me.z < p.wall ? 'screen' : rack >= 0 ? 'rack:' + rack : ''
    if (next !== near) onnear((near = next), rack)
  }

  let raf = 0, last = 0, dirty = true
  function frame(t) {
    raf = requestAnimationFrame(frame)
    const dt = Math.min(0.15, (t - last) / 1000 || 0)
    last = t
    const a = walk(dt), b = follow(dt), c = pose(dt, t), d = blink(t), f = crew.tick(t, servers, me, camera.position, view.mode === 'above' ? Math.max(1, p.side / 24) : 1)
    if (a) tell()
    // Tidak ada yang berubah: tidak menggambar, supaya baterai awet.
    if (a || b || c || d || f || dirty) renderer.render(scene, camera)
    dirty = false
  }
  const run = (on) => {
    if (on === !!raf) return
    if (on) (last = performance.now(), raf = requestAnimationFrame(frame))
    else (cancelAnimationFrame(raf), (raf = 0), keys.clear())
  }
  let seen = false
  const wakeUp = () => run(seen && !document.hidden)
  const io = new IntersectionObserver(([e]) => ((seen = e.isIntersecting), wakeUp()))
  io.observe(el)
  document.addEventListener('visibilitychange', wakeUp)
  const ro = new ResizeObserver(() => {
    const w = el.clientWidth, h = el.clientHeight
    if (!w || !h) return
    renderer.setPixelRatio(Math.min(devicePixelRatio, w < 700 ? 1.5 : 2))
    renderer.setSize(w, h)
    camera.aspect = w / h
    camera.updateProjectionMatrix()
    dirty = true
  })
  ro.observe(el)
  canvas.addEventListener('webglcontextlost', onlost)

  function goto(to, done) {
    const way = route(p, me, to)
    if (!way.length) return
    stopWay()
    if (view.mode === 'above') setMode('')
    ;(me.way = way), (me.done = done)
    // Ruangan besar: ia berlari supaya perjalanan sejauh apa pun selesai dalam sekitar 4 detik.
    let far = 0, from = me
    for (const w of way) (far += Math.hypot(w.x - from.x, w.z - from.z), (from = w))
    me.pace = Math.max(SPEED, far / 4)
    mark.position.set(to.x, 0.02, to.z)
    mark.visible = true
    if (calm()) { // tanpa berjalan: langsung sampai
      ;(me.x = to.x), (me.z = to.z)
      stopWay(true)
      tell()
      dirty = true
    }
  }
  const inFront = (rack) => ({ x: p.racks[rack].x, z: p.racks[rack].z + RACK.d / 2 + 1.5 })

  // Geser untuk memutar pandangan, ketuk untuk berjalan.
  let drag = null
  const ray = new Raycaster(), ground = new Plane(new Vector3(0, 1, 0), 0), hit = new Vector3()
  const down = (e) => { if (e.isPrimary && e.button === 0) drag = { x: e.clientX, y: e.clientY, yaw: view.yaw, pitch: view.pitch, tilt: view.tilt, far: false } }
  const locked = () => document.pointerLockElement === canvas
  // Seperti game FPS: kursor terkunci di tengah dan mouse langsung menoleh. Browser boleh menolak; saat itu
  // geser dan klik tetap bekerja seperti di layar sentuh.
  const lock = (refused) => {
    el.focus({ preventScroll: true })
    try {
      canvas.requestPointerLock()?.catch?.(() => refused?.())
    } catch {
      refused?.()
    }
  }
  const lockChange = () => {
    drag = null
    keys.clear()
    onlock(locked())
  }
  document.addEventListener('pointerlockchange', lockChange)
  const move = (e) => {
    if (locked()) {
      if (view.mode !== 'pov') return
      view.want = null
      view.yaw -= Math.max(-200, Math.min(200, e.movementX)) * 0.0022
      view.tilt = Math.max(-1.45, Math.min(1.45, view.tilt + Math.max(-200, Math.min(200, e.movementY)) * 0.0022))
      return
    }
    if (!drag || !e.isPrimary) return
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y
    if (!drag.far && Math.hypot(dx, dy) < 7) return
    if (!drag.far) (drag.far = true, canvas.setPointerCapture(e.pointerId))
    view.want = null
    if (view.mode === 'pov') { // menoleh: pemandangan ikut tergeser bersama kursor
      view.yaw = drag.yaw + dx * 0.004
      view.tilt = Math.max(-1.1, Math.min(1.1, drag.tilt - dy * 0.004))
      return
    }
    view.yaw = drag.yaw - dx * 0.006
    view.pitch = Math.max(0.06, Math.min(1.3, drag.pitch + dy * 0.004))
  }
  const up = (e) => {
    const was = drag
    drag = null
    if (!was || e.type === 'pointercancel') return
    if (locked()) { // klik memeriksa server di bidikan, tanpa memindahkan pemain
      ray.setFromCamera(new Vector2(), camera)
      const aimed = servers.length && ray.intersectObject(bodies)[0]
      if (aimed) inspect(aimed.instanceId, Math.floor(aimed.instanceId / PER_RACK))
      return
    }
    if (was.far) return
    if (view.mode === 'pov' && e.pointerType === 'mouse') lock(() => tap(e))
    else tap(e)
  }
  function inspect(i, rack) {
    picked = i
    status()
    dirty = true
    onnear(near, rack, i)
  }
  const tap = (e) => {
    const r = canvas.getBoundingClientRect()
    ray.setFromCamera(new Vector2(((e.clientX - r.left) / r.width) * 2 - 1, 1 - ((e.clientY - r.top) / r.height) * 2), camera)
    const s = servers.length && ray.intersectObject(bodies)[0]
    if (s) return api.show(s.instanceId)
    if (!ray.ray.intersectPlane(ground, hit)) return
    // Rak yang diketuk (belum terisi atau dari atas) berarti "ke depan rak ini".
    const rack = p.racks.findIndex((o) => Math.abs(hit.x - o.x) < RACK.w / 2 && Math.abs(hit.z - o.z) < RACK.d / 2)
    if (rack >= 0) toRack(rack)
    else goto({ x: hit.x, z: hit.z })
  }
  const toRack = (rack) => goto(inFront(rack), () => { if (view.mode === 'pov') ((view.want = 0), (view.tilt = 0.04)) })
  // Scroll maju mendekat sampai masuk ke mata Kubus (POV), scroll mundur keluar lagi. Di jarak terjauh, scroll mundur
  // dibiarkan menggulir halaman.
  const NEAR = 2.4, FAR = 11
  const wheel = (e) => {
    if (e.ctrlKey || !e.deltaY) return
    const dy = e.deltaY * (e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 400 : 1), close = dy < 0
    if (!close && (view.mode === 'above' || (view.mode === '' && view.dist >= FAR))) return
    e.preventDefault()
    if (view.mode === 'above') return setMode('')
    if (view.mode === 'pov') {
      if (!close) ((view.dist = NEAR + 0.4), api.look(''))
      return
    }
    view.dist = Math.min(FAR, view.dist * Math.exp(Math.max(-120, Math.min(120, dy)) * 0.0022))
    if (view.dist < NEAR) setMode('pov')
  }
  canvas.addEventListener('wheel', wheel, { passive: false })
  canvas.addEventListener('pointerdown', down)
  canvas.addEventListener('pointermove', move)
  canvas.addEventListener('pointerup', up)
  canvas.addEventListener('pointercancel', up)

  const api = {
    // data: jawaban /capacity.
    update(data, info, isDark) {
      const n = data.length, fresh = !p || n !== servers.length || isDark !== dark
      servers = data
      screenInfo = info
      dark = isDark
      if (picked >= n) picked = -1
      if (fresh) {
        const first = !p, side = p?.side
        p = plan(n)
        if (first || p.side !== side || blocked(p, me.x, me.z)) {
          Object.assign(me, p.start, { way: [], done: null })
          view.snap = true
        }
        near = ' '
        build()
        crew.update(p, servers, me)
        tell()
      } else status()
      dirty = true
    },
    key(code, on) {
      if (!DIR[code] && !/^Shift/.test(code) && !(code === 'Space' && view.mode === 'pov')) return false
      if (on) {
        keys.add(code)
        if (view.mode === 'above' && DIR[code]) setMode('')
      }
      else keys.delete(code)
      return true
    },
    release: () => keys.clear(),
    show(i) {
      toRack(Math.floor(i / PER_RACK))
      inspect(i, near.startsWith('rack:') ? +near.slice(5) : -1)
    },
    toScreen: () => goto(view.mode === 'pov' ? p.watch : p.screen, () => ((me.face = Math.PI), (view.want = 0), (view.tilt = -0.28))),
    // '' | 'pov' | 'above'
    look(mode) {
      if (mode === '' && view.dist < NEAR) view.dist = 6.4
      setMode(mode)
      if (mode === 'pov' && matchMedia('(pointer: fine)').matches) lock()
      if (watching()) goto({ x: me.x, z: p.screen.z }) // minggir ke dekat layar supaya ia terlihat
    },
    destroy() {
      run(false)
      if (locked()) document.exitPointerLock()
      document.removeEventListener('pointerlockchange', lockChange)
      io.disconnect()
      ro.disconnect()
      document.removeEventListener('visibilitychange', wakeUp)
      canvas.removeEventListener('webglcontextlost', onlost)
      free(scene)
      renderer.dispose()
      canvas.remove()
    },
  }
  return api
}
