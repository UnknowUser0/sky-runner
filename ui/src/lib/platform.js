// Nama platform asal job. Data lama tanpa provider berasal dari GitHub.
export const platformName = (p) => ({ gitea: 'Gitea', gitlab: 'GitLab' })[p] ?? 'GitHub'
export const isForge = (p) => p === 'gitea' || p === 'gitlab'

// Dari /state: platform yang bisa dikaitkan, dan yang punya tombol masuk.
export const linkable = (st) => [...(st.github_link ? ['github'] : []), ...(st.forge_link ?? [])]
export const signins = (st) => [...(st.github_signin ? ['github'] : []), ...(st.forge_signin ?? [])]
// Akun platform milik satu pengguna: { github: 'nama', gitlab: 'nama' }.
export const logins = (u) => ({ ...(u.github_login ? { github: u.github_login } : {}), ...u.logins })
