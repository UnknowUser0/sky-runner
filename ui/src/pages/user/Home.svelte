<script>
  import { live } from '../../lib/live.js'
  import { get } from '../../lib/api.js'
  import { ago, duration, jobName, jobState, size } from '../../lib/format.js'
  import { notes } from '../../lib/notes.svelte.js'
  import CopyBtn from '../../lib/CopyBtn.svelte'
  import Hero from '../../lib/Hero.svelte'
  import Icon from '../../lib/Icon.svelte'
  import Meter from '../../lib/Meter.svelte'
  import Status from '../../lib/Status.svelte'
  import { flow } from '../../lib/motion.js'

  let { st, me, labels, weather } = $props()
  let jobs = $state(null)
  let err = $state('')
  $effect(() => {
    const load = () => get('/me/jobs').then((r) => ((jobs = r.jobs), (err = '')), (e) => (err = e.message))
    load()
    return live(['jobs'], load, 30000)
  })
  // Langkah persiapan: 0 kaitkan GitHub, 1 pasang App, 2 siap.
  const step = $derived(!me.user.github_login ? 0 : !me.installations.length ? 1 : 2)
  // Pemakaian harian dihitung per hari UTC; tampilkan jamnya menurut zona pengguna.
  const reset = new Date(Date.UTC(2026, 0, 1)).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit', timeZoneName: 'short' })
</script>

<Hero {weather}>
  {#snippet corner()}<a class="bell" href="#/notifications"><Icon name="bell" size={26} /><span class="sr">Notifikasi{notes.unread ? `, ${notes.unread} belum dibaca` : ''}</span>{#if notes.unread}<i></i>{/if}</a>{/snippet}
</Hero>

<div class="body">
  {#if step < 2}
    <ol class="steps">
      {#each ['Kaitkan GitHub', 'Pasang App dan pilih repo', 'Pilih label'] as t, i}
        <li class:done={i < step} class:on={i === step} aria-current={i === step ? 'step' : undefined}><span>{#if i < step}<Icon name="check" size={18} />{:else}{i + 1}{/if}</span>{t}</li>
      {/each}
    </ol>
    <section class="stack" style="max-width: 640px">
      {#if step === 0}
        <h2>Kaitkan akun GitHub Anda</h2>
        <p>Kami perlu tahu akun dan organisasi mana yang boleh Anda atur. Anda akan diminta menyetujuinya di GitHub.</p>
        {#if st.github_link}<div class="acts"><a class="btn main" href="/auth/github/start"><Icon name="github" />Kaitkan GitHub</a></div>
        {:else}<div class="note warn"><p><b>Belum bisa dikaitkan.</b> Admin belum mengaktifkan pengaitan GitHub. Hubungi admin Anda.</p></div>{/if}
      {:else}
        <h2>Pasang GitHub App</h2>
        <p>Pilih akun atau organisasi, lalu repo yang ingin dijalankan di sini. Setelah selesai, kembali ke halaman ini.</p>
        {#if !me.install_url}<div class="note warn"><p><b>Belum bisa dipasang.</b> Admin belum menghubungkan GitHub App. Hubungi admin Anda.</p></div>{/if}
        <div class="acts">{#if me.install_url}<a class="btn main" href={me.install_url} target="_blank" rel="noreferrer noopener">Pasang GitHub App</a>{/if}<a class="btn" href="/auth/github/start">Sudah dipasang, segarkan</a></div>
      {/if}
    </section>
  {:else}
    <div class="cols" style="--min: 380px">
      <section use:flow>
        <div class="sec"><h2>Job terbaru</h2><a href="#/jobs">Lihat semua job</a></div>
        {#if err}<p class="error" role="alert">{err}</p>{/if}
        {#each jobs?.slice(0, 4) ?? [] as j (j.id)}
          {@const [kind, label] = jobState(j)}
          <a class="tr" style="--cols: minmax(0, 1fr) auto" href={'#/jobs/' + j.id}><span><b>{j.repo}</b><small>{jobName(j)}, {ago(j.queued_at)}</small></span><Status {kind} label={kind === 'run' ? 'Berjalan ' + duration(j.started_at) : label} /></a>
        {:else}{#if jobs}<p class="soft">Belum ada job. Tulis salah satu label di workflow Anda, lalu push. Job pertama muncul di sini.</p>{/if}{/each}
      </section>
      <section>
        <div class="sec"><h2>Label yang bisa dipakai</h2><a href="#/labels">Lihat rinciannya</a></div>
        {#each labels as l (l.name)}
          <div class="tr" style="--cols: minmax(0, 1fr) auto"><span><code style="font-size: 17px">{l.name}</code><small>{size(l)}</small></span><CopyBtn value={l.name} label="Salin {l.name}" /></div>
        {/each}
        <p class="soft" style="margin-top: 14px">Tulis di baris <code>runs-on</code> pada workflow Anda.</p>
      </section>
    </div>
    <section style="--cols: minmax(120px, 170px) repeat(3, minmax(110px, 1fr))">
      <div class="sec"><h2>Pemakaian hari ini</h2><span class="soft">Mulai dari nol lagi pukul {reset}</span></div>
      {#each me.installations as t (t.installation_id)}
        <a class="tr use" href={'#/repos/' + t.installation_id}>
          <span><b>{t.login}</b><small>{t.suspended ? 'Ditangguhkan' : t.type === 'Organization' ? 'Organisasi' : 'Pribadi'}</small></span>
          <Meter label="VM bersamaan" used={t.active_vms} max={t.max_parallel} />
          <Meter label="Job" used={t.jobs_today} max={t.max_jobs} />
          <Meter label="Menit VM" used={Math.round(t.minutes_today)} max={t.max_minutes} />
        </a>
      {/each}
    </section>
  {/if}
</div>

<style>
  .bell { width: 48px; height: 48px; display: grid; place-items: center; position: relative; }
  .bell i { position: absolute; top: 8px; right: 8px; width: 12px; height: 12px; border-radius: 50%; background: var(--bad); }
  .steps { display: flex; flex-wrap: wrap; gap: 14px 32px; }
  .steps li { display: flex; align-items: center; gap: 10px; font-weight: 600; color: var(--soft); }
  .steps span { width: 34px; height: 34px; display: grid; place-items: center; border: 2px solid var(--edge); border-radius: 50%; }
  .steps .on, .steps .done { color: var(--ink); }
  .steps .on span { background: var(--sun); border-color: var(--sun); color: #10304f; }
  .steps .done span { background: var(--btn); border-color: var(--btn); color: var(--btn-t); }
  .use { padding: 16px 0; }
  @container main (max-width: 760px) { .use { grid-template-columns: minmax(0, 1fr); gap: 12px; } }
</style>
