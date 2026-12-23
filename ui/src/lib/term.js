// Sesi terminal sandbox lewat WebSocket. Bentuk bingkainya sama dengan cmd/sky-guest/sandbox.go:
// jenis (1 byte), panjang (2 byte), isi. Keluaran shell datang tanpa bingkai.
const MAX = 32 << 10

function frame(kind, body) {
  const b = new Uint8Array(3 + body.length)
  b[0] = kind.charCodeAt(0)
  new DataView(b.buffer).setUint16(1, body.length)
  b.set(body, 3)
  return b
}

// Ketikan; tempelan panjang dipecah supaya muat di satu bingkai.
export function typed(text) {
  const all = new TextEncoder().encode(text), out = []
  for (let i = 0; i < all.length; i += MAX) out.push(frame('d', all.subarray(i, i + MAX)))
  return out
}
export const resized = (cols, rows) => frame('r', new Uint8Array([cols >> 8, cols & 255, rows >> 8, rows & 255]))
