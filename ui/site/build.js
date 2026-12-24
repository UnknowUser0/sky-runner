// Pembuat halaman situs proyek (site/). Jalankan dari ui/: bun site/build.js
// - Halaman dokumen: panduan konsol (src/docs) ditambah halaman khusus situs (site/<bahasa>), menjadi site/[id/]docs/.
// - Kepala dan kaki semua halaman, termasuk yang ditulis tangan, supaya hanya ada di sini.
// Hasilnya di-commit; CI menolak bila berbeda dengan sumbernya.
import { mkdir, readdir, rm } from 'node:fs/promises'
import { posix } from 'node:path'
import { marked } from 'marked'

const ROOT = new URL('../../site/', import.meta.url), SRC = new URL('../src/docs/', import.meta.url), OWN = new URL('./', import.meta.url)
const BASE = 'https://unknowuser0.github.io/sky-runner/', REPO = 'https://github.com/UnknowUser0/sky-runner'
// Halaman pertama menjadi docs/ itu sendiri.
const GROUPS = [['start', 'labels', 'jobs', 'limits', 'sandbox'], ['install', 'hosts', 'admin'], ['limitations', 'security']]
const SLUGS = GROUPS.flat()
const T = {
  en: {
    name: 'English', main: 'Main', skip: 'Skip to content', how: 'How it works', docs: 'Docs', support: 'Support', lang: 'Language', dark: 'Dark theme',
    groups: ['Use it', 'Run it', 'Good to know'], pages: 'All pages', next: 'Next:', links: 'Project links', rel: 'Releases', sec: 'Security', give: 'Donate',
    copy: '© 2026 sky-runner contributors. Free software under the Apache-2.0 license.',
  },
  id: {
    name: 'Bahasa Indonesia', main: 'Utama', skip: 'Langsung ke isi', how: 'Cara kerja', docs: 'Dokumen', support: 'Dukungan', lang: 'Bahasa', dark: 'Tema gelap',
    groups: ['Memakai', 'Menjalankan', 'Perlu diketahui'], pages: 'Semua halaman', next: 'Berikutnya:', links: 'Tautan proyek', rel: 'Rilis', sec: 'Keamanan', give: 'Donasi',
    copy: '© 2026 kontributor sky-runner. Perangkat lunak bebas berlisensi Apache-2.0.',
  },
}
const home = (l) => (l === 'en' ? '' : l + '/')
const docPath = (slug) => (slug === SLUGS[0] ? 'docs/' : `docs/${slug}/`)
// Tautan relatif antarhalaman, supaya situs juga jalan di luar /sky-runner/.
const rel = (from, to) => {
  const r = posix.relative('/' + from, '/' + to) || '.'
  return (r.startsWith('.') ? r : './' + r) + (to === '' || to.endsWith('/') ? '/' : '')
}
const icon = (d) => `<svg viewBox="0 0 24 24" aria-hidden="true">${d}</svg>`
const GLOBE = icon('<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c5 5 5 12 0 17M12 3.5c-5 5-5 12 0 17"/>'), CHEVRON = icon('<path d="m6 9 6 6 6-6"/>')
const SUN = icon('<circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4"/>'), MOON = icon('<path d="M19 14.5A8 8 0 0 1 9.5 5a8 8 0 1 0 9.5 9.5z"/>')

// page: alamat tanpa bahasa, misalnya "docs/labels/".
function header(l, page) {
  const t = T[l], at = home(l) + page, to = (p) => rel(at, home(l) + p)
  const item = (p, label) => `<a href="${to(p)}"${page.startsWith(p) ? ' aria-current="page"' : ''}>${label}</a>`
  return `<header>
<a class="brand" href="${to('')}"><span class="mark"></span>sky-runner</a>
<nav aria-label="${t.main}">
${item('how-it-works/', t.how)}
${item('docs/', t.docs)}
${item('support/', t.support)}
<a href="${REPO}">GitHub</a>
</nav>
<div class="prefs">
<details class="lang">
<summary aria-label="${t.lang}: ${t.name}">${GLOBE}<span>${l.toUpperCase()}</span>${CHEVRON}</summary>
<div>${Object.keys(T).map((k) => `<a href="${rel(at, home(k) + page)}" hreflang="${k}" lang="${k}"${k === l ? ' aria-current="true"' : ''}>${T[k].name}</a>`).join('')}</div>
</details>
<button class="theme" type="button" aria-label="${t.dark}" aria-pressed="false" hidden>${SUN}${MOON}</button>
</div>
</header>`
}
const footer = (l, page) => `<footer>
<p>${T[l].copy}</p>
<nav aria-label="${T[l].links}">
<a href="${REPO}/releases">${T[l].rel}</a>
<a href="${rel(home(l) + page, home(l) + docPath('security'))}">${T[l].sec}</a>
<a href="https://github.com/sponsors/UnknowUser0">${T[l].give}</a>
</nav>
</footer>`
const script = (at) => `<script src="${rel(at, 'site.js')}"></script>`

const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g, '&quot;')
const plain = (html) => html.replace(/<[^>]+>/g, '').replace(/&#39;/g, "'").replace(/&quot;/g, '"').replace(/&lt;/g, '<').replace(/&amp;/g, '&').replace(/\s+/g, ' ').trim()

// Tautan ke konsol tidak punya tujuan di situs ini: antardokumen menjadi tautan halaman, sisanya nama halaman yang ditebalkan.
export function convert(src, at, l) {
  const [, title, body] = src.replace(/\r\n/g, '\n').match(/^# (.+)\n([\s\S]*)$/)
  const md = body.replace(/\[([^\]]+)\]\(\/#\/docs\/([\w-]+)\)/g, (_, label, slug) => {
    if (!SLUGS.includes(slug)) throw new Error(`${at}: halaman ${slug} tidak ada`)
    return `[${label}](${rel(at, home(l) + docPath(slug))})`
  }).replace(/\[([^\]]+)\]\(\/[^)]*\)/g, '**$1**')
  const html = marked.parse(md).trim().replace(/<table>/g, '<div class="wrap"><table>').replace(/<\/table>/g, '</table></div>').replace(/<th>/g, '<th scope="col">')
  return { title, html }
}

function docPage(l, slug, titles, doc) {
  const t = T[l], page = docPath(slug), at = home(l) + page, url = BASE + at, next = SLUGS[SLUGS.indexOf(slug) + 1]
  const title = esc(`${doc.title}: sky-runner`), desc = esc(plain(doc.html.match(/<p>([\s\S]*?)<\/p>/)[1]))
  const list = GROUPS.map((g, i) => `<h2>${t.groups[i]}</h2>
<ul>
${g.map((s) => `<li><a href="${rel(at, home(l) + docPath(s))}"${s === slug ? ' aria-current="page"' : ''}>${titles[s]}</a></li>`).join('\n')}
</ul>`).join('\n')
  return `<!doctype html>
<html lang="${l}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>${title}</title>
<meta name="description" content="${desc}">
<link rel="canonical" href="${url}">
${Object.keys(T).map((k) => `<link rel="alternate" hreflang="${k}" href="${BASE + home(k) + page}">`).join('\n')}
<meta property="og:type" content="article">
<meta property="og:title" content="${title}">
<meta property="og:description" content="${desc}">
<meta property="og:url" content="${url}">
<meta property="og:image" content="">
<link rel="icon" type="image/png" href="${rel(at, 'img/favicon.png')}">
<link rel="stylesheet" href="${rel(at, 'style.css')}">
</head>
<body>
<a class="skip" href="#main">${t.skip}</a>
<div class="ground">
<header></header>
</div>
<div class="docs">
<details class="pages" open>
<summary>${t.pages}${CHEVRON}</summary>
<nav aria-label="${t.docs}">
${list}
</nav>
</details>
<main id="main">
<h1>${doc.title}</h1>
${doc.html}
${next ? `<a class="btn" href="${rel(at, home(l) + docPath(next))}">${t.next} ${titles[next]}</a>` : ''}
</main>
</div>
<footer></footer>
</body>
</html>
`
}

// Bagian yang sama di semua halaman.
function frame(html, l, page) {
  const at = home(l) + page
  const alt = { en: 'Kubus, the yellow block mascot, and two technicians in front of a server rack', id: 'Kubus, maskot balok kuning, dan dua teknisi di depan rak server' }[l]
  return html.replace(/\r\n/g, '\n')
    .replace(/<header>[\s\S]*?<\/header>/, () => header(l, page))
    .replace(/<footer>[\s\S]*?<\/footer>/, () => footer(l, page))
    .replace(/<meta property="og:image" [\s\S]*?(?=<link rel="icon")/, () => `<meta property="og:image" content="${BASE}img/og-${l}.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${alt}">
<meta property="og:site_name" content="sky-runner">
<meta name="twitter:card" content="summary_large_image">
`)
    .replace(/(<link rel="stylesheet"[^>]*>\n)(<script[^>]*><\/script>\n)?/, (_, css) => css + script(at) + '\n')
}

if (import.meta.main) {
  const names = await readdir(new URL('id/', SRC))
  for (const l of Object.keys(T)) {
    for (const page of ['', 'how-it-works/', 'support/']) {
      const f = Bun.file(new URL(home(l) + page + 'index.html', ROOT))
      await Bun.write(f, frame(await f.text(), l, page))
    }
    const docs = {}
    for (const slug of SLUGS) {
      const n = names.find((x) => x.replace(/^\d+-|\.md$/g, '') === slug)
      docs[slug] = convert(await Bun.file(n ? new URL(`${l}/${n}`, SRC) : new URL(`${l}/${slug}.md`, OWN)).text(), home(l) + docPath(slug), l)
    }
    const missing = names.map((x) => x.replace(/^\d+-|\.md$/g, '')).filter((s) => !SLUGS.includes(s))
    if (missing.length) throw new Error(`panduan belum ada di GROUPS: ${missing}`)
    const titles = Object.fromEntries(SLUGS.map((s) => [s, docs[s].title]))
    await rm(new URL(home(l) + 'docs/', ROOT), { recursive: true, force: true }) // seluruh isinya buatan skrip ini
    for (const slug of SLUGS) {
      const dir = new URL(home(l) + docPath(slug), ROOT)
      await mkdir(dir, { recursive: true })
      await Bun.write(new URL('index.html', dir), frame(docPage(l, slug, titles, docs[slug]), l, docPath(slug)))
    }
  }
}
