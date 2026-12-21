import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// MOCK=1 (bun run dev:mock): data armada contoh, tanpa controller. MOCK=login / MOCK=setup
// membuka halaman masuk / pembuatan akun pertama.
const mock = process.env.MOCK
const plugins = [svelte()]
if (mock) plugins.push((await import('./dev/mock.js')).mockApi({ initial: mock === '1' ? 'app' : mock }))

// Hasil build masuk ke internal/web/dist, yang di-embed controller (go:embed).
export default defineConfig({
  plugins,
  esbuild: { jsx: 'automatic' }, // recharts (React) hanya dipakai untuk grafik
  build: { chunkSizeWarningLimit: 800, outDir: '../internal/web/dist', emptyOutDir: true, target: 'es2022' },
  server: { proxy: mock ? {} : { '/api': 'http://127.0.0.1:8080' } },
})
