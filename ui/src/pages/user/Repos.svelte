<script>
  import { get } from '../../lib/api.js'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import Icon from '../../lib/Icon.svelte'
  import { tr } from '../../lib/i18n.js'
  let { st, me } = $props()

  // Sepuluh repo pertama yang diizinkan, diambil dari GitHub saat halaman dibuka; gagal berarti hanya jumlahnya yang tampil.
  let names = $state({})
  for (const t of me.installations) get(`/me/installations/${t.installation_id}/repos?allowed=1`).then((r) => (names[t.installation_id] = r), () => {})
  const count = (t) => (t.repo_mode === 'all' ? tr('semua repo diizinkan, termasuk yang baru') : names[t.installation_id] ? tr('{repo_count} dari {n} repo diizinkan', { repo_count: t.repo_count, n: names[t.installation_id].all }) : tr('{repo_count} repo diizinkan', { repo_count: t.repo_count }))
</script>

<div class="body">
  <Head title={tr('Repo')} sub={tr('Hanya repo di bawah ini yang boleh memakai runner.')}>
    {#if me.installations.length}
      <a class="btn" href="/auth/github/start">{tr('Segarkan dari GitHub')}</a>
      {#if me.install_url}<a class="btn main" href={me.install_url} target="_blank" rel="noreferrer noopener"><Icon name="plus" />{tr('Tambah akun')}</a>{/if}
    {/if}
  </Head>
  {#if !me.installations.length}
    <Empty title={tr('Belum ada akun GitHub')} text={st.user.github_login ? tr('Pasang GitHub App di akun atau organisasi Anda, lalu pilih repo yang boleh memakai runner.') : tr('Kaitkan akun GitHub Anda dulu, lalu pilih repo yang boleh memakai runner.')}><a class="btn main" href="#/">{tr('Lanjutkan persiapan')}</a></Empty>
  {/if}
  <div class="stack" style="gap: 40px">
    {#each me.installations as t (t.installation_id)}
      {@const l = names[t.installation_id]}
      <section>
        <div class="sec">
          <div><h2>{t.login}</h2><span class="soft">{t.type === 'Organization' ? tr('Organisasi') : tr('Pribadi')}, {count(t)}</span></div>
          <a class="btn" href={'#/repos/' + t.installation_id}>{tr('Atur repo')}</a>
        </div>
        {#if t.suspended}<p class="error" style="margin-top: 12px">{tr('Ditangguhkan admin. Job baru dari akun ini tidak diterima.')}</p>{/if}
        {#if l?.items.length}<ul>{#each l.items as r (r.full_name)}<li>{r.full_name.split('/').at(-1)}</li>{/each}{#if l.total > l.items.length}<li>{tr('{n} lainnya', { n: l.total - l.items.length })}</li>{/if}</ul>{/if}
      </section>
    {/each}
  </div>
</div>

<style>
  ul { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 18px; }
  li { padding: 8px 14px; background: var(--fill); font-weight: 500; overflow-wrap: anywhere; }
</style>
