<script>
  import { get } from '../../lib/api.js'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import Icon from '../../lib/Icon.svelte'
  let { st, me } = $props()

  // Nama repo diambil dari GitHub sekali saat halaman dibuka; gagal berarti hanya jumlahnya yang tampil.
  let names = $state({})
  for (const t of me.installations) get(`/me/installations/${t.installation_id}/repos`).then((r) => (names[t.installation_id] = r), () => {})
  const MAX = 12
  const allowed = (id) => (names[id]?.repos ?? []).filter((r) => names[id].mode === 'all' || r.selected).map((r) => r.full_name.split('/').at(-1))
  const count = (t) => (t.repo_mode === 'all' ? 'semua repo diizinkan, termasuk yang baru' : `${t.repo_count}${names[t.installation_id] ? ' dari ' + names[t.installation_id].repos.length : ''} repo diizinkan`)
</script>

<div class="body">
  <Head title="Repo" sub="Hanya repo di bawah ini yang boleh memakai runner.">
    {#if me.installations.length}
      <a class="btn" href="/auth/github/start">Segarkan dari GitHub</a>
      {#if me.install_url}<a class="btn main" href={me.install_url} target="_blank" rel="noreferrer noopener"><Icon name="plus" />Tambah akun</a>{/if}
    {/if}
  </Head>
  {#if !me.installations.length}
    <Empty title="Belum ada akun GitHub" text={st.user.github_login ? 'Pasang GitHub App di akun atau organisasi Anda, lalu pilih repo yang boleh memakai runner.' : 'Kaitkan akun GitHub Anda dulu, lalu pilih repo yang boleh memakai runner.'}><a class="btn main" href="#/">Lanjutkan persiapan</a></Empty>
  {/if}
  <div class="stack">
    {#each me.installations as t (t.installation_id)}
      {@const l = allowed(t.installation_id)}
      <section class="panel">
        <div class="sec" style="margin: 0">
          <div><h2>{t.login}</h2><span class="soft">{t.type === 'Organization' ? 'Organisasi' : 'Pribadi'}, {count(t)}</span></div>
          <a class="btn" href={'#/repos/' + t.installation_id}>Atur repo</a>
        </div>
        {#if t.suspended}<p class="error" style="margin-top: 12px">Ditangguhkan admin. Job baru dari akun ini tidak diterima.</p>{/if}
        {#if l.length}<ul>{#each l.slice(0, MAX) as n}<li>{n}</li>{/each}{#if l.length > MAX}<li>{l.length - MAX} lainnya</li>{/if}</ul>{/if}
      </section>
    {/each}
  </div>
</div>

<style>
  ul { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 18px; }
  li { padding: 8px 16px; border-radius: 99px; background: var(--bg); font-weight: 500; overflow-wrap: anywhere; }
</style>
