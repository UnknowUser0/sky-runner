// Datacenter 3D di /capacity: menggambar denah dari datacenter.js dan menjalankan si Kubus di dalamnya.
// Dimuat hanya oleh World.svelte (dan three.js hanya oleh berkas ini). Semua tulisan yang perlu dibaca ada di HTML.
import {
  BoxGeometry, BufferAttribute, BufferGeometry, CanvasTexture, Color, DirectionalLight, DoubleSide, Fog, Group, HemisphereLight,
  InstancedMesh, Matrix4, Mesh, MeshBasicMaterial, MeshLambertMaterial, PerspectiveCamera, Plane, PlaneGeometry, Raycaster,
  RepeatWrapping, Scene, SRGBColorSpace, Vector2, Vector3, WebGLRenderer,
} from 'three'
import { blocked, facing, PER_RACK, plan, RACK, route, slot, UNIT } from './datacenter.js'
import { drawScreen, SCREEN_PX } from './screen.js'

export const LED = { running: '#8be04e', idle: '#ffc61a', down: '#ff5a3c' }
const LOOK = {
  light: { sky: '#fff3cf', floor: '#efe8d3', seam: '#d9cfb2', room: '#ffd75c', wall: '#fffaf0', rack: '#17150f', server: '#5f583f', dead: '#2b2717' },
  dark: { sky: '#17150f', floor: '#4a4535', seam: '#38331f', room: '#7a6416', wall: '#38331f', rack: '#17150f', server: '#6d6654', dead: '#38331f' },
}
const FONT = '"Albert Sans Variable", sans-serif'
const SPEED = 5.2

export function createWorld(el, { calm, onnear, onlost }) {
  const renderer = new WebGLRenderer({ antialias: true, powerPreference: 'low-power' })
  const canvas = renderer.domElement
  el.append(canvas)
  const camera = new PerspectiveCamera(45, 1, 0.1, 300)
  const scene = new Scene()
  let p, room, servers = [], leds, bars, bodies, screenTex, screenInfo, dark = false
  const me = { x: 0, z: 0, face: 0, way: [], done: null, moving: false, still: 0, hop: 0 }
  const view = { yaw: 0, pitch: 0.3, dist: 7.6, above: false, snap: true }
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
  scene.add(kubus, mark, new HemisphereLight('#ffffff', '#b8ab84', 2.4))
  const sun = new DirectionalLight('#ffffff', 1.5)
  sun.position.set(3, 9, 7)
  scene.add(sun)

  const paint = (w, h, draw) => {
    const c = document.createElement('canvas')
    ;(c.width = w), (c.height = h)
    draw(c.getContext('2d'), c)
    const t = new CanvasTexture(c)
    t.colorSpace = SRGBColorSpace
    t.anisotropy = 4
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

  function build() {
    if (room) (scene.remove(room), free(room))
    room = new Group()
    const c = LOOK[dark ? 'dark' : 'light'], s = p.side, half = s / 2
    scene.background = new Color(c.sky)
    scene.fog = new Fog(c.sky, 34, 34 + s * 1.6)

    // Lantai berpetak, seperti lantai panggung datacenter; ruang monitoring berwarna lain.
    const tiles = paint(128, 128, (g) => { g.fillStyle = c.floor; g.fillRect(0, 0, 128, 128); g.strokeStyle = c.seam; g.lineWidth = 3; g.strokeRect(0, 0, 128, 128) })
    tiles.wrapS = tiles.wrapT = RepeatWrapping
    tiles.repeat.set(s / 1.3, s / 1.3)
    flat(s, s, new MeshLambertMaterial({ map: tiles }), 0, 0, 0).rotation.x = -Math.PI / 2
    flat(s * 5, s * 5, new MeshLambertMaterial({ color: c.wall }), 0, -0.03, 0).rotation.x = -Math.PI / 2 // di luar ruangan
    flat(s, p.wall + half, new MeshLambertMaterial({ color: c.room }), 0, 0.006, (p.wall - half) / 2).rotation.x = -Math.PI / 2

    // Garis kuning di lantai menandai lorong di depan tiap baris rak.
    for (const r of p.solids.filter((o) => o.h === RACK.h)) flat(r.x1 - r.x0, 0.09, new MeshBasicMaterial({ color: '#ffc61a' }), (r.x0 + r.x1) / 2, 0.008, r.z1 + 0.5).rotation.x = -Math.PI / 2

    // Dinding satu sisi: dari luar tembus pandang, jadi tidak pernah menutupi kamera.
    const wall = () => new MeshLambertMaterial({ color: c.wall })
    flat(s, 7, wall(), 0, 3.5, -half)
    flat(s, 7, wall(), -half, 3.5, 0).rotation.y = Math.PI / 2
    flat(s, 7, wall(), half, 3.5, 0).rotation.y = -Math.PI / 2
    for (const g of p.glass) {
      const pane = flat(g.x1 - g.x0, g.h, new MeshBasicMaterial({ color: '#9fd8ff', transparent: true, opacity: 0.16, side: DoubleSide, depthWrite: false }), (g.x0 + g.x1) / 2, g.h / 2, p.wall)
      const rail = new Mesh(new BoxGeometry(g.x1 - g.x0, 0.08, 0.12), new MeshLambertMaterial({ color: c.rack }))
      rail.position.set(pane.position.x, g.h, p.wall)
      room.add(rail)
    }
    const d = p.desk, table = new Mesh(new BoxGeometry(d.x1 - d.x0, d.h, d.z1 - d.z0), new MeshLambertMaterial({ color: c.rack }))
    table.position.set(0, d.h / 2, (d.z0 + d.z1) / 2)
    room.add(table)

    // Satu layar besar.
    const sw = Math.min(s - 3, 11.5), sh = (sw * SCREEN_PX.h) / SCREEN_PX.w
    screenTex = paint(SCREEN_PX.w, SCREEN_PX.h, () => {})
    flat(sw + 0.3, sh + 0.3, new MeshBasicMaterial({ color: '#17150f' }), 0, 0.75 + sh / 2, -half + 0.05)
    flat(sw, sh, new MeshBasicMaterial({ map: screenTex, fog: false }), 0, 0.75 + sh / 2, -half + 0.08)
    p.tv = { w: sw, y: 0.75 + sh / 2 }

    // Rak: empat papan per rak, lalu nomor di atasnya.
    const parts = [[0.06, RACK.h, RACK.d, -RACK.w / 2 + 0.03, RACK.h / 2, 0], [0.06, RACK.h, RACK.d, RACK.w / 2 - 0.03, RACK.h / 2, 0], [RACK.w, 0.18, RACK.d, 0, RACK.h - 0.09, 0], [RACK.w, RACK.h, 0.06, 0, RACK.h / 2, -RACK.d / 2 + 0.03], [RACK.w, 0.12, RACK.d, 0, 0.06, 0]]
    const M = new Matrix4()
    for (const [w, h, dd, x, y, z] of parts) {
      const m = new InstancedMesh(new BoxGeometry(w, h, dd), new MeshLambertMaterial({ color: c.rack }), p.racks.length)
      p.racks.forEach((r, i) => m.setMatrixAt(i, M.makeTranslation(r.x + x, y, r.z + z)))
      room.add(m)
    }
    room.add(numbers())

    // Server: badan dengan muka bergaris, lampu status, dan batang beban CPU.
    const n = servers.length
    if (n) {
      const front = paint(256, 64, (g) => {
        g.fillStyle = '#fff'; g.fillRect(0, 0, 256, 64)
        g.fillStyle = '#8d8775'
        for (let i = 0; i < 9; i++) g.fillRect(12 + i * 15, 12, 10, 40)
        g.fillStyle = '#5b5545'; g.fillRect(0, 60, 256, 4)
      })
      const plain = new MeshLambertMaterial({ color: '#fff' })
      bodies = new InstancedMesh(new BoxGeometry(RACK.w - 0.16, UNIT - 0.03, RACK.d - 0.2), [plain, plain, plain, plain, new MeshLambertMaterial({ map: front }), plain], n)
      leds = new InstancedMesh(new BoxGeometry(0.1, 0.1, 0.03), new MeshBasicMaterial({ fog: false }), n)
      bars = new InstancedMesh(new BoxGeometry(1, 0.05, 0.02).translate(0.5, 0, 0), new MeshBasicMaterial({ fog: false }), n)
      room.add(bodies, leds, bars)
    }
    scene.add(room)
    status()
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
    drawScreen(screenTex.image.getContext('2d'), servers, screenInfo, LED, FONT)
    screenTex.needsUpdate = true
    if (!servers.length) return
    const c = LOOK[dark ? 'dark' : 'light'], on = new Color(c.server), off = new Color(c.dead), hot = new Color('#ff7a45'), M = new Matrix4()
    servers.forEach((s, i) => {
      const at = slot(p, i), out = s.status === 'down' ? 0.22 : 0 // server mati ditarik keluar, jadi terlihat tanpa warna
      const z = at.z + 0.06 + out, front = z + (RACK.d - 0.2) / 2
      bodies.setMatrixAt(i, M.makeTranslation(at.x, at.y, z))
      bodies.setColorAt(i, i === picked ? hot : out ? off : on)
      leds.setMatrixAt(i, M.makeTranslation(at.x + 0.46, at.y + 0.04, front + 0.01))
      leds.setColorAt(i, tint[s.status])
      const load = s.status === 'down' || !s.vcpu ? 0 : Math.min(1, s.used_vcpu / s.vcpu)
      bars.setMatrixAt(i, M.makeScale(Math.max(0.001, load * 0.4), load ? 1 : 0.001, 1).setPosition(at.x + 0.11, at.y - 0.07, front + 0.01))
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
  function follow(dt) {
    const wide = Math.min(1, camera.aspect / 1.2) // layar tegak: mundur supaya rak tetap muat
    const watch = !view.above && me.z < p.wall
    let pitch = view.pitch, dist = view.dist / Math.max(0.62, wide)
    while (!watch && pitch < 1.35 && hidden(pitch, dist)) pitch += 0.06
    const tx = me.x, tz = me.z, ty = 1.15
    scene.fog.near = view.above ? 1e4 : 34 // dari atas semuanya jauh, jadi tanpa kabut
    scene.fog.far = view.above ? 2e4 : 34 + p.side * 1.6
    if (view.above) {
      const far = (p.side / 2 / Math.tan((camera.fov * Math.PI) / 360)) * 1.24 / Math.min(1, camera.aspect)
      eye.set(0, far * 0.92 + 4, far * 0.42 + 1)
      aim.set(0, 0, -p.side * 0.05)
    } else if (watch) {
      // Di ruang monitoring: seluruh layar masuk bingkai. Rak di antara kamera dan ruangan dipotong lewat near.
      const half = Math.tan((camera.fov * Math.PI) / 360), d = Math.max(11, (p.tv.w / 2 / half / camera.aspect) * 1.06)
      eye.set(0, p.tv.y + d * 0.1, -p.side / 2 + d)
      aim.set(0, p.tv.y - 0.2, -p.side / 2)
    } else {
      eye.set(tx + Math.sin(view.yaw) * Math.cos(pitch) * dist, ty + Math.sin(pitch) * dist, tz + Math.cos(view.yaw) * Math.cos(pitch) * dist)
      aim.set(tx, ty, tz)
    }
    const k = view.snap || calm() ? 1 : 1 - Math.exp(-dt * 6)
    view.snap = false
    const moved = camera.position.distanceTo(eye) > 0.004 || lookAt.distanceTo(aim) > 0.004
    camera.position.lerp(eye, k)
    lookAt.lerp(aim, k)
    camera.lookAt(lookAt)
    const clip = watch ? Math.max(0.1, (camera.position.z - p.wall) * 0.97) : 0.1
    if (clip !== camera.near) {
      camera.near = clip
      camera.updateProjectionMatrix()
    }
    return moved
  }
  const lookAt = new Vector3()

  const DIR = { KeyW: [0, -1], ArrowUp: [0, -1], KeyS: [0, 1], ArrowDown: [0, 1], KeyA: [-1, 0], ArrowLeft: [-1, 0], KeyD: [1, 0], ArrowRight: [1, 0] }
  function walk(dt) {
    let dx = 0, dz = 0, speed = SPEED
    for (const k of keys) (dx += DIR[k][0], dz += DIR[k][1])
    if (dx || dz) {
      stopWay()
      const l = Math.hypot(dx, dz), c = Math.cos(view.yaw), s = Math.sin(view.yaw)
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
    const want = me.still > 0.9 && !view.above ? Math.atan2(camera.position.x - me.x, camera.position.z - me.z) : me.face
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
    kubus.scale.setScalar(view.above ? Math.max(1, p.side / 16) : 1) // dari atas ia tetap terlihat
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
    const a = walk(dt), b = follow(dt), c = pose(dt, t), d = blink(t)
    if (a) tell()
    // Tidak ada yang berubah: tidak menggambar, supaya baterai awet.
    if (a || b || c || d || dirty) renderer.render(scene, camera)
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
    view.above = false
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
  const down = (e) => { if (e.isPrimary && e.button === 0) drag = { x: e.clientX, y: e.clientY, yaw: view.yaw, pitch: view.pitch, far: false } }
  const move = (e) => {
    if (!drag || !e.isPrimary) return
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y
    if (!drag.far && Math.hypot(dx, dy) < 7) return
    if (!drag.far) (drag.far = true, canvas.setPointerCapture(e.pointerId))
    view.yaw = drag.yaw - dx * 0.006
    view.pitch = Math.max(0.12, Math.min(1.3, drag.pitch + dy * 0.004))
  }
  const up = (e) => {
    const was = drag
    drag = null
    if (!was || was.far || e.type === 'pointercancel') return
    const r = canvas.getBoundingClientRect()
    ray.setFromCamera(new Vector2(((e.clientX - r.left) / r.width) * 2 - 1, 1 - ((e.clientY - r.top) / r.height) * 2), camera)
    const s = servers.length && ray.intersectObject(bodies)[0]
    if (s) return api.show(s.instanceId)
    if (!ray.ray.intersectPlane(ground, hit)) return
    // Rak yang diketuk (belum terisi atau dari atas) berarti "ke depan rak ini".
    const rack = p.racks.findIndex((o) => Math.abs(hit.x - o.x) < RACK.w / 2 && Math.abs(hit.z - o.z) < RACK.d / 2)
    goto(rack >= 0 ? inFront(rack) : { x: hit.x, z: hit.z })
  }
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
        tell()
      } else status()
      dirty = true
    },
    key(code, on) {
      if (!DIR[code]) return false
      if (on) (keys.add(code), (view.above = false))
      else keys.delete(code)
      return true
    },
    release: () => keys.clear(),
    show(i) {
      picked = i
      status()
      dirty = true
      goto(inFront(Math.floor(i / PER_RACK)))
      onnear(near, near.startsWith('rack:') ? +near.slice(5) : -1, i)
    },
    toScreen: () => goto(p.screen, () => (me.face = Math.PI)),
    above(on) { view.above = on },
    isAbove: () => view.above,
    destroy() {
      run(false)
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
