import { expect, test } from 'bun:test'
import { parseLog } from './log.js'

test('log dibersihkan tanpa mengubah isinya', () => {
  const T = '2026-01-02T03:04:05.1234567Z '
  expect(parseLog(`\uFEFF${T}##[group]Run make\r\n${T}##[command]make test\n${T}\x1b[31mFAIL\x1b[0m <b>x</b>\n${T}##[endgroup]\n${T}\n${T}##[error]Process completed\n`)).toEqual([
    { t: 'Run make', k: 'group' }, { t: 'make test', k: 'cmd' }, { t: 'FAIL <b>x</b>', k: '' }, { t: '', k: '' }, { t: 'Process completed', k: 'error' },
  ])
})
