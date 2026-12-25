// Nama platform asal job. Data lama tanpa provider berasal dari GitHub.
export const platformName = (p) => ({ gitea: 'Gitea', gitlab: 'GitLab' })[p] ?? 'GitHub'
