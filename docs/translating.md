# Menerjemahkan konsol / Translating the console

*English below.*

Bahasa sumber konsol adalah Indonesia, dan teks sumbernya sekaligus menjadi kunci katalog. Satu bahasa = satu berkas di `ui/src/locales/`.

## Menambah bahasa

1. Salin `ui/src/locales/en.json` menjadi `<kode>.json`, misalnya `ja.json` atau `pt-BR.json`.
2. Terjemahkan nilai di sebelah kanan. Jangan ubah kunci di sebelah kiri.
3. Tambahkan satu baris di `ui/src/locales/index.js`, misalnya `ja: '日本語',`.
4. Jalankan `cd ui && bun install && bun test && bun run dev`, lalu pilih bahasanya di dropdown bahasa di kepala halaman.

Terjemahan boleh sebagian: hapus baris yang belum diterjemahkan, dan konsol memakai bahasa Inggris untuk baris itu.

Aturan nilai:

- `{nama}` dan tag seperti `<b>` atau `<a href="…">` harus tetap ada. Urutannya boleh berubah.
- Bentuk jamak ditulis sebagai objek: `{ "one": "{n} job", "other": "{n} jobs" }`. Nama bentuknya (`one`, `few`, `many`, `other`, …) mengikuti [CLDR](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html); `other` wajib ada. Bahasa tanpa bentuk jamak cukup memakai teks biasa.
- `numbers` berisi angka sebagai kata mulai dari nol, untuk judul seperti "Three runners are live". Hapus bila tidak cocok; angka biasa akan dipakai.
- `server` berisi pesan dari server dan notifikasi.

`bun test` memberi tahu bila ada `{nama}` atau tag yang hilang, atau kunci yang sudah tidak dipakai.

Dua bagian lain, keduanya opsional:

- **Halaman dokumentasi:** salin `ui/src/docs/en/` menjadi `ui/src/docs/<kode>/` dan terjemahkan. Nama berkas tidak berubah. Halaman yang belum ada tampil dalam bahasa Inggris.
- **Email undangan:** tambahkan satu entri di `internal/web/invitemail.go`.

## Menulis teks baru di kode

- Teks biasa: `tr('Tersimpan')` atau `tr('{n} job', { n })`. Tulis kunci langsung sebagai teks berkutip tunggal, karena tes mencarinya di kode.
- Teks dengan tag: `{@html trh('Buka <b>{name}</b>', { name })}`. Nilai selalu di-escape.
- Pesan dari server: `trs(pesan)`, lalu tambahkan teksnya ke `server` di `en.json`. Pesan yang belum terdaftar tampil dalam bahasa Indonesia, dan tidak ada tes yang menangkapnya.
- Tulis kalimat utuh. Jangan menyambung potongan kalimat, karena urutan kata berbeda di tiap bahasa.
- `en.json` harus lengkap; tes gagal bila ada teks yang terlewat.

---

# English

The console's source language is Indonesian, and the source text is also the catalog key. One language is one file in `ui/src/locales/`.

## Adding a language

1. Copy `ui/src/locales/en.json` to `<code>.json`, for example `ja.json` or `pt-BR.json`.
2. Translate the values on the right. Leave the keys on the left as they are. You don't need to know Indonesian: translate from the English values.
3. Add one line to `ui/src/locales/index.js`, for example `ja: '日本語',`.
4. Run `cd ui && bun install && bun test && bun run dev`, then pick your language from the language dropdown in the header.

Partial translations are fine: delete the lines you haven't translated, and the console uses English for them.

Rules for values:

- Keep every `{name}` and every tag such as `<b>` or `<a href="…">`. You can change their order.
- Plurals are objects: `{ "one": "{n} job", "other": "{n} jobs" }`. Form names (`one`, `few`, `many`, `other`, …) follow [CLDR](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html); `other` is required. Languages without plural forms can use plain text.
- `numbers` lists numbers as words from zero up, for titles like "Three runners are live". Delete it if it doesn't fit your language; digits are used instead.
- `server` holds server messages and notifications.

`bun test` tells you about a missing `{name}` or tag, and about keys that are no longer used.

Two more parts, both optional:

- **Docs pages:** copy `ui/src/docs/en/` to `ui/src/docs/<code>/` and translate. Keep the file names. Missing pages are shown in English.
- **Invitation email:** add one entry to `internal/web/invitemail.go`.
