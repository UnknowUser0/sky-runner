// Pesan gagal dari alur masuk atau mengaitkan akun (?link_error=…); dibaca sekali lalu dihapus dari alamat.
import { trs } from './i18n.js'
const q = new URLSearchParams(location.search)
export const linkError = trs(q.get('link_error') ?? '')
if (q.has('link_error')) history.replaceState(null, '', location.pathname + location.hash)
