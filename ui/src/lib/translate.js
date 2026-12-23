// Aturan terjemahan, tanpa DOM supaya bisa dites. Kunci katalog adalah teks sumber (bahasa Indonesia).
// Katalog: { numbers: [...], ui: { sumber: teks | { one, other, … } }, server: { … } }.

// Pilih katalog bahasa untuk daftar bahasa browser: cocok persis, lalu induknya (en-GB ke en), lalu Inggris.
export function pickLang(wanted, known) {
  for (const w of wanted) {
    const hit = known.find((k) => k.toLowerCase() === w.toLowerCase()) ?? known.find((k) => k === w.toLowerCase().split('-')[0])
    if (hit) return hit
  }
  return 'en'
}

// Bentuk jamak mengikuti params.n, atau angka pertama bila n tidak ada (aturan CLDR lewat Intl.PluralRules).
export function translate(dicts, plural, s, params = {}, show = String) {
  let m = s
  for (const d of dicts) if (d?.[s]) { m = d[s]; break }
  if (typeof m === 'object') {
    const n = typeof params.n === 'number' ? params.n : Object.values(params).find((v) => typeof v === 'number')
    m = m[n === undefined ? 'other' : plural(n)] ?? m.other
  }
  return m.replace(/\{(\w+)\}/g, (all, k) => (k in params ? show(params[k]) : all))
}

// Pesan dari server datang sebagai teks Indonesia yang sudah terisi, termasuk notifikasi lama di database.
// Cocokkan dengan kunci bertanda {…}; yang tidak dikenal ditampilkan apa adanya.
export function serverText(dict) {
  const forms = Object.keys(dict).filter((k) => k.includes('{')).sort((a, b) => b.replace(/\{\w+\}/g, '').length - a.replace(/\{\w+\}/g, '').length).map((k) => {
    const names = []
    const re = k.split(/(\{\w+\})/).map((p) => (/^\{\w+\}$/.test(p) ? (names.push(p.slice(1, -1)), '(.+)') : p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))).join('')
    return { k, names, re: new RegExp(`^${re}$`, 's') }
  })
  const text = (s) => {
    if (!s) return s
    if (dict[s]) return dict[s]
    for (const f of forms) {
      const m = s.match(f.re)
      if (m) return translate([dict], () => 'other', f.k, Object.fromEntries(f.names.map((n, i) => [n, text(m[i + 1])])))
    }
    const at = s.indexOf(': ')
    return at < 0 ? s : s.slice(0, at + 2) + text(s.slice(at + 2))
  }
  return text
}
