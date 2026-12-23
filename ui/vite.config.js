import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { marked } from 'marked'

// Server dev memakai data armada contoh dan langsung masuk sebagai admin, tanpa controller.
// MOCK=login / setup / user / baru membuka keadaan lain; MOCK=0 (bun run dev:api) memakai controller asli.
// Build tidak terpengaruh: API palsu hanya dipasang di server dev.
const env = process.env.MOCK || '1'
const mock = env !== '0' && env
// Halaman dokumentasi (src/docs/<bahasa>/*.md) diubah menjadi HTML saat build: baris pertama judul, sisanya isi.
const docs = {
  name: 'docs',
  enforce: 'pre',
  transform(src, id) {
    if (!id.endsWith('.md')) return
    const [, title, body] = src.match(/^# (.+)\r?\n([\s\S]*)$/)
    return { code: `export default ${JSON.stringify({ title, html: marked.parse(body) })}`, map: null }
  },
}
const plugins = [docs, svelte()]
if (mock) plugins.push((await import('./dev/mock.js')).mockApi({ initial: mock === '1' ? 'app' : mock }))

// Hasil build masuk ke internal/web/dist, yang di-embed controller (go:embed).
export default defineConfig({
  plugins,
  build: { outDir: '../internal/web/dist', emptyOutDir: true, target: 'es2022' },
  server: { proxy: mock ? {} : { '/api': 'http://127.0.0.1:8080' } },
})
