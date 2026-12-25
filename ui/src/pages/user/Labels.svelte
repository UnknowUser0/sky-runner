<script>
  import { animate } from 'motion'
  import { imageName, size } from '../../lib/format.js'
  import { labelBlock } from '../../lib/state.js'
  import CopyBtn from '../../lib/CopyBtn.svelte'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import Icon from '../../lib/Icon.svelte'
  import Machine from '../../lib/Machine.svelte'
  import Pill from '../../lib/Pill.svelte'
  import Status from '../../lib/Status.svelte'
  import { tr, trh } from '../../lib/i18n.js'

  let { me, labels } = $props()
  const accounts = $derived(me.installations.filter((t) => !t.suspended))
  const rows = $derived(labels.map((l) => {
    const no = accounts.flatMap((t) => { const b = labelBlock(l, t); return b ? [[t.login, b]] : [] })
    const yes = accounts.filter((t) => !no.some(([n]) => n === t.login)).map((t) => t.login)
    return { ...l, no, yes }
  }))
  // Awalnya terpilih: label terbesar kedua yang bisa dipakai, biasanya ukuran menengah.
  const sorted = $derived(rows.toSorted((a, b) => a.vcpu - b.vcpu))
  const usable = $derived(sorted.filter((r) => r.yes.length || !accounts.length))
  let chosen = $state('')
  const l = $derived(rows.find((r) => r.name === chosen) ?? usable[1] ?? usable[0] ?? sorted[0])
  const pick = $derived(l?.name)
  // GitLab menulis label di tags; GitHub dan Gitea di runs-on.
  const gitlab = $derived(accounts.some((t) => t.provider === 'gitlab'))
  const others = $derived(!gitlab || accounts.some((t) => t.provider !== 'gitlab'))
  const line = $derived(others ? `runs-on: ${pick}` : `tags: [${pick}]`)
  const example = $derived(['jobs:', '  test:', `    runs-on: ${pick}`, '    steps:', '      - uses: actions/checkout@v4', '      - run: npm test'])
  const job = $derived(['test:', `  tags: [${pick}]`, '  script:', '    - npm test'].join('\n'))
  const flash = (el) => void animate(el, { scale: [1.08, 1] }, { type: 'spring', stiffness: 400, damping: 14 })
</script>

<div class="body">
  <Head title={tr('Label runner')} sub={tr('Pilih ukuran, salin barisnya, lalu tempel di berkas workflow. Tiap job boleh memakai label yang berbeda.')} />
  {#if !labels.length}
    <Empty title={tr('Belum ada label')} text={tr('Admin belum membuka satu label pun. Hubungi admin Anda.')} />
  {:else}
    <section class="pick">
      <fieldset>
        <legend class="sr">{tr('Label')}</legend>
        <Pill dep={[pick, rows]} />
        {#each sorted as r (r.name)}
          <label data-on={r.name === pick ? '' : undefined}>
            <input class="sr" type="radio" name="label" value={r.name} checked={r.name === pick} onchange={() => (chosen = r.name)} />
            <span><code>{r.name}</code><small>{imageName(r.image)}, {size(r)}</small></span>
            {#if r.enabled === false}<Status kind="off" label={tr('Nonaktif, hanya admin')} />{/if}
            {#if accounts.length && !r.yes.length}<span class="no"><Icon name="x" />{tr('Terlalu besar')}</span>{/if}
          </label>
        {/each}
      </fieldset>
      <div class="black machine">
        <Machine label={l} all={rows} />
        <ul>
          {#if accounts.length && !l.no.length}<li><Icon name="check" />{tr('Bisa dipakai di semua akun Anda')}</li>
          {:else if l.yes.length}<li><Icon name="check" />{tr('Bisa dipakai di {accounts}', { accounts: l.yes.join(', ') })}</li>{/if}
          {#each l.no as [login, b]}<li><Icon name="x" />{tr('Tidak bisa di {login}, batasnya {b}', { login, b })}</li>{/each}
        </ul>
        {#key pick}<CopyBtn value={line} text={tr('Salin barisnya')} label={tr('Salin {name}', { name: line })} cls="main" />{/key}
      </div>
    </section>
    <div class="cols" style="--min: 380px">
      <section>
        <div class="sec"><h2>{tr('Contoh pemakaian')}</h2></div>
        {#if others}<div class="code"><pre>{#each example as line, i}{#if i === 2}{'    '}{#key pick}<mark use:flash>{line.trim()}</mark>{/key}{:else}{line}{/if}{'\n'}{/each}</pre><CopyBtn value={example.join('\n')} text={tr('Salin contoh')} cls="sm" /></div>{/if}
        {#if gitlab}
          <p class="soft gl">{@html trh('Di <code>.gitlab-ci.yml</code>:')}</p>
          <div class="code"><pre>{job}</pre><CopyBtn value={job} text={tr('Salin contoh')} cls="sm" /></div>
        {/if}
      </section>
      <section>
        <div class="sec"><h2>{tr('Kalau job ditolak')}</h2></div>
        <div class="tr"><span><b>{tr('Nama label tidak ada di halaman ini')}</b><small>{tr('Periksa ejaannya di baris runs-on atau tags.')}</small></span></div>
        <div class="tr"><span><b>{tr('Repo belum diizinkan')}</b><small>{@html trh('Aktifkan repo itu di halaman <a href="#/repos">Repo</a>.')}</small></span></div>
        <div class="tr"><span><b>{tr('Label lebih besar dari batas akun')}</b><small>{tr('Pakai ukuran yang lebih kecil, atau minta admin menaikkan batasnya.')}</small></span></div>
      </section>
    </div>
  {/if}
</div>

<style>
  .pick { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 32px; align-items: start; }
  fieldset { position: relative; isolation: isolate; }
  label { position: relative; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 16px; min-height: 76px; padding: 12px 20px; cursor: pointer; }
  label:hover code { text-decoration: underline; }
  label:has(:focus-visible) { outline: 3px solid var(--ink); outline-offset: -3px; }
  label code { font-size: 19px; }
  label small { color: var(--soft); }
  label[data-on] small { color: var(--ink); }
  .no { display: flex; align-items: center; gap: 6px; color: var(--warn); font-weight: 600; font-size: 16px; }
  label[data-on] .no { color: var(--ink); }
  .machine { padding: 28px; }
  ul { display: grid; gap: 6px; margin: 20px 0; }
  li { display: flex; gap: 8px; }
  li :global(svg) { margin-top: 2px; }
  .gl { margin: 16px 0 8px; }
  .tr { --cols: minmax(0, 1fr); }
  mark { display: inline-block; background: #ffc61a; color: #17150f; padding: 0 6px; margin-left: -6px; transform-origin: 0 50%; }
  @container main (max-width: 760px) { .pick { grid-template-columns: minmax(0, 1fr); gap: 20px; } .machine { padding: 20px; } }
</style>
