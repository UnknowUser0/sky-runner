// Pesan gagal dari alur pengaitan GitHub (?github_error=…); dibaca sekali lalu dihapus dari alamat.
const q = new URLSearchParams(location.search)
export const githubError = q.get('github_error') ?? ''
if (q.has('github_error')) history.replaceState(null, '', location.pathname + location.hash)
