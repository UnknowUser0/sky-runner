// Teknisi di datacenter: hiasan supaya ruangannya hidup. Bentuknya sama dengan Kubus, ditambah helm, rompi, dan alat.
import { BoxGeometry, Color, Group, Mesh, MeshBasicMaterial, MeshLambertMaterial, PlaneGeometry } from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import { crewSize, post, route } from './datacenter.js'

const SPEED = 1.7
// Balok berwarna yang digabung menjadi satu bentuk: [lebar, tinggi, tebal, warna, x, y, z]. Muka menghadap z positif.
const shape = (list) => mergeGeometries(list.map(([w, h, d, color, x, y, z]) => {
  const g = new BoxGeometry(w, h, d).translate(x, y, z), c = new Color(color), a = g.attributes.position.clone()
  for (let i = 0; i < a.count; i++) a.setXYZ(i, c.r, c.g, c.b)
  return g.setAttribute('color', a)
}))
const person = (helmet) => shape([
  [0.8, 0.44, 0.8, '#ffc61a', 0, 0.72, 0], // kepala
  [0.82, 0.36, 0.82, '#f26a1b', 0, 0.34, 0], // rompi
  [0.83, 0.05, 0.83, '#eef2f4', 0, 0.42, 0], [0.83, 0.05, 0.83, '#eef2f4', 0, 0.28, 0], // garis pantul
  [0.03, 0.36, 0.84, '#8f3a0a', 0, 0.34, 0],
  [0.84, 0.07, 0.84, '#2b3440', 0, 0.16, 0], [0.16, 0.14, 0.07, '#5b4632', 0.3, 0.15, 0.43], // sabuk alat
  [0.15, 0.13, 0.24, '#1f2329', -0.2, 0.065, 0], [0.15, 0.13, 0.24, '#1f2329', 0.2, 0.065, 0], // sepatu
  [0.74, 0.14, 0.74, helmet, 0, 1.01, 0], [0.5, 0.08, 0.6, helmet, 0, 1.11, 0], [0.9, 0.04, 0.9, helmet, 0, 0.94, 0], [0.5, 0.04, 0.2, helmet, 0, 0.94, 0.52], // helm
  [0.11, 0.17, 0.02, '#17150f', -0.14, 0.75, 0.41], [0.11, 0.17, 0.02, '#17150f', 0.14, 0.75, 0.41], [0.14, 0.04, 0.02, '#17150f', 0, 0.59, 0.41],
])
// Alat berputar di bahu, jadi titik nolnya di pangkal lengan.
const wrench = () => shape([[0.13, 0.13, 0.34, '#f26a1b', 0, 0, 0.15], [0.12, 0.12, 0.1, '#ffc61a', 0, 0, 0.36], [0.05, 0.3, 0.05, '#aeb6bd', 0, 0.12, 0.4], [0.15, 0.09, 0.05, '#aeb6bd', 0, 0.3, 0.4]])
const tablet = () => shape([[0.13, 0.13, 0.26, '#f26a1b', 0, 0, 0.11], [0.12, 0.12, 0.1, '#ffc61a', 0, 0, 0.28], [0.44, 0.04, 0.32, '#1b1d20', -0.2, 0.09, 0.32], [0.38, 0.01, 0.26, '#8fd0ff', -0.2, 0.115, 0.32]])
const toolbox = () => shape([[0.5, 0.24, 0.26, '#c8321f', 0, 0.12, 0], [0.52, 0.05, 0.28, '#7d1c10', 0, 0.24, 0], [0.26, 0.04, 0.05, '#1b1d20', 0, 0.34, 0], [0.04, 0.1, 0.05, '#1b1d20', -0.11, 0.3, 0], [0.04, 0.1, 0.05, '#1b1d20', 0.11, 0.3, 0]])

export function createCrew(scene, calm) {
  const paint = new MeshLambertMaterial({ vertexColors: true }), shadow = new MeshBasicMaterial({ color: '#000', transparent: true, opacity: 0.22, depthWrite: false })
  const bodies = ['#f4f5f6', '#ffd23a', '#2f7fd6'].map(person), tools = [wrench(), tablet()], chest = toolbox(), pad = new PlaneGeometry(1.1, 1.1).rotateX(-Math.PI / 2)
  let p, crew = [], size = '', last = 0

  function hire(servers, me) {
    for (const c of crew) scene.remove(c.group)
    crew = []
    for (let i = 0; i < crewSize(p); i++) {
      const group = new Group(), body = new Group(), desk = i % 4 === 1, arm = new Mesh(tools[desk || i % 4 === 3 ? 1 : 0], paint), box = new Mesh(chest, paint), shade = new Mesh(pad, shadow)
      arm.position.set(0.47, 0.5, 0)
      box.position.set(-0.85, 0, 0.1)
      box.visible = !desk && i % 4 !== 3
      shade.position.y = 0.012
      body.add(new Mesh(bodies[i % 3], paint), arm)
      group.add(body, box, shade)
      scene.add(group)
      const c = { group, body, arm, box, chest: box.visible, desk, x: 0, z: 0, face: Math.PI, front: Math.PI, way: [], rack: -1, rest: 0, hop: 0, seed: i * 1.7 }
      crew.push(c)
      if (desk) { // operator di meja monitoring, bukan meja di depan pintu
        const side = p.desks.filter((d) => d.x0 > 0 || d.x1 < 0), d = side[((i - 1) / 4) % side.length]
        ;(c.x = (d.x0 + d.x1) / 2 + 0.55), (c.z = d.z1 + 0.6)
      } else {
        const at = next(c, servers, me)
        if (at) ((c.x = at.x), (c.z = at.z))
      }
    }
  }
  function next(c, servers, me) {
    const taken = new Set(crew.filter((o) => o !== c).map((o) => o.rack)), at = post(p, servers, taken, me)
    c.rest = 9 + Math.random() * 14
    if (at) ((c.rack = at.rack), (c.front = at.face))
    return at
  }

  return {
    // Dipanggil saat denah atau jumlah server berubah.
    update(plan, servers, me) {
      p = plan
      const now = `${p.side}/${p.racks.length}`
      if (now !== size) ((size = now), hire(servers, me))
      last = 0
    },
    // me: letak Kubus, eye: kamera. true bila ada yang perlu digambar ulang.
    tick(t, servers, me, eye, scale) {
      if (last && t - last < 33) return false // 30 gambar per detik cukup untuk hiasan
      const dt = last ? Math.min(0.15, (t - last) / 1000) : 0, first = !last, still = calm()
      last = t
      let live = first
      for (const c of crew) {
        const { group: g, body, arm } = c, close = Math.hypot(me.x - c.x, me.z - c.z) < 1.5
        c.rest -= dt
        if (!c.desk && !c.way.length && (close || (c.rest < 0 && !still))) {
          // Memberi jalan kepada pengunjung, atau pekerjaannya selesai.
          const at = next(c, servers, me)
          if (at && still) ((c.x = at.x), (c.z = at.z), (live = true))
          else if (at) c.way = route(p, c, at)
        }
        const walking = c.way.length > 0
        if (walking) {
          const to = c.way[0], d = Math.hypot(to.x - c.x, to.z - c.z), step = SPEED * dt
          if (d <= step) ((c.x = to.x), (c.z = to.z), c.way.shift())
          else ((c.x += ((to.x - c.x) / d) * step), (c.z += ((to.z - c.z) / d) * step), (c.face = Math.atan2(to.x - c.x, to.z - c.z)))
          c.hop = (c.hop + dt * 3) % 1
        } else ((c.face = c.front), (c.hop = 0))
        const turn = Math.atan2(Math.sin(c.face - g.rotation.y), Math.cos(c.face - g.rotation.y))
        g.rotation.y += still || first ? turn : turn * (1 - Math.exp(-dt * 8))
        g.position.set(c.x, 0, c.z)
        g.scale.setScalar(scale)
        g.visible = Math.hypot(eye.x - c.x, eye.y - 0.7, eye.z - c.z) > 1.1 // tidak pernah menutupi kamera
        c.box.visible = c.chest && !walking
        const s = t / 1000 + c.seed
        body.position.y = Math.sin(c.hop * Math.PI) * 0.14
        body.rotation.z = walking || still ? 0 : Math.sin(s * 1.3) * 0.025
        arm.rotation.x = walking ? 0.5 : c.chest ? -0.55 + (still ? 0 : Math.sin(s * 5) * 0.3 * (Math.sin(s * 0.7) > -0.3)) : -0.1 + (still ? 0 : Math.sin(s * 2) * 0.05)
        if (!still) live = true
      }
      return live
    },
  }
}
