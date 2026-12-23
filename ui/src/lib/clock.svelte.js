// Waktu bersama untuk muka jam dan lama berjalan; satu detak tiap 10 detik.
import { date } from './i18n.js'
export const clock = $state({ t: Date.now() })
setInterval(() => (clock.t = Date.now()), 10000)
export const hhmm = (t) => date(t, { timeStyle: 'short' })
