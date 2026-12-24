import { expect, test } from 'bun:test'
import { convert } from './build.js'

test('tautan konsol di panduan diubah untuk situs', () => {
  const { title, html } = convert('# Judul\r\n\r\nBuka [Repo](/dashboard#/repos), lihat [Sandbox](/#/docs/sandbox) atau [Mulai](/#/docs/start).\r\n', 'id/docs/labels/', 'id')
  expect(title).toBe('Judul')
  expect(html).toBe('<p>Buka <strong>Repo</strong>, lihat <a href="../sandbox/">Sandbox</a> atau <a href="../">Mulai</a>.</p>')
  expect(() => convert('# J\n\n[x](/#/docs/tidak-ada)', 'docs/', 'en')).toThrow()
})
