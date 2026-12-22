<script>
  import { gibs } from '../../lib/format.js'
  import { labelBlock } from '../../lib/weather.js'
  import CopyBtn from '../../lib/CopyBtn.svelte'
  import Empty from '../../lib/Empty.svelte'
  import Head from '../../lib/Head.svelte'
  import Icon from '../../lib/Icon.svelte'

  let { me, labels } = $props()
  const accounts = $derived(me.installations.filter((t) => !t.suspended))
  const rows = $derived(labels.map((l) => {
    const no = accounts.flatMap((t) => { const b = labelBlock(l, t); return b ? [[t.login, b]] : [] })
    const yes = accounts.filter((t) => !no.some(([n]) => n === t.login)).map((t) => t.login)
    return { ...l, no, yes }
  }))
  // Balok ukuran: satu kotak per vCPU, diskalakan bila label terbesar lebih dari 16.
  const top = $derived(Math.max(8, ...labels.map((l) => l.vcpu)))
  const cells = $derived(Math.min(16, top))
  // Contoh memakai label terbesar kedua yang bisa dipakai, biasanya ukuran menengah.
  const usable = $derived(rows.filter((r) => r.yes.length || !accounts.length).toSorted((a, b) => a.vcpu - b.vcpu))
  const pick = $derived((usable[1] ?? usable[0] ?? labels[0])?.name)
  const example = $derived(['jobs:', '  test:', `    runs-on: ${pick}`, '    steps:', '      - uses: actions/checkout@v4', '      - run: npm test'])
</script>

<div class="body">
  <Head title="Label runner" sub="Pilih ukuran, salin barisnya, lalu tempel di berkas workflow. Tiap job boleh memakai label yang berbeda." />
  {#if !labels.length}
    <Empty kind="cloudy" title="Belum ada label" text="Admin belum membuka satu label pun. Hubungi admin Anda." />
  {:else}
    <section class="cards">
      {#each rows as l (l.name)}
        <article class="panel">
          <h2><code>{l.name}</code></h2>
          <div>
            <span class="cells" aria-hidden="true" style:--n={cells}>{#each { length: cells }, i}<i class:on={i < Math.max(1, Math.round((l.vcpu / top) * cells))}></i>{/each}</span>
            <p class="v">{l.vcpu} vCPU</p>
            <p>{gibs(l.memory_mib)} RAM, {l.disk_gib} GiB disk</p>
          </div>
          <ul>
            {#if accounts.length && !l.no.length}<li><Icon name="check" />Bisa dipakai di semua akun Anda</li>
            {:else if l.yes.length}<li><Icon name="check" />Bisa dipakai di {l.yes.join(', ')}</li>{/if}
            {#each l.no as [login, b]}<li class="no"><Icon name="x" />Tidak bisa di {login}, batasnya {b}</li>{/each}
          </ul>
          <CopyBtn value="runs-on: {l.name}" text="Salin baris runs-on" label="Salin runs-on: {l.name}" cls="onfill" />
        </article>
      {/each}
    </section>
    <div class="cols" style="--min: 380px">
      <section>
        <div class="sec"><h2>Contoh pemakaian</h2></div>
        <div class="code"><pre>{#each example as line, i}{#if i === 2}{'    '}<mark>{line.trim()}</mark>{:else}{line}{/if}{'\n'}{/each}</pre><CopyBtn value={example.join('\n')} text="Salin contoh" cls="sm" /></div>
      </section>
      <section>
        <div class="sec"><h2>Kalau job ditolak</h2></div>
        <div class="tr"><span><b>Nama label tidak ada di halaman ini</b><small>Periksa ejaannya di baris runs-on.</small></span></div>
        <div class="tr"><span><b>Repo belum diizinkan</b><small>Aktifkan repo itu di halaman <a href="#/repos">Repo</a>.</small></span></div>
        <div class="tr"><span><b>Label lebih besar dari batas akun</b><small>Pakai ukuran yang lebih kecil, atau minta admin menaikkan batasnya.</small></span></div>
      </section>
    </div>
  {/if}
</div>

<style>
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr)); gap: 20px; }
  article { display: flex; flex-direction: column; gap: 18px; }
  h2 code { font-size: 20px; letter-spacing: 0; }
  .cells { display: grid; grid-template-columns: repeat(var(--n), 1fr); gap: 4px; }
  .cells i { height: 30px; border-radius: 8px; background: var(--sky); }
  .cells .on { background: var(--h2); }
  .v { margin-top: 12px; font-size: 27px; font-weight: 700; letter-spacing: -0.02em; }
  ul { display: grid; gap: 6px; font-size: 16px; }
  li { display: flex; gap: 8px; }
  li :global(svg) { margin-top: 2px; }
  .no { color: var(--warn); }
  article :global(.btn) { margin-top: auto; background: var(--bg); }
  .tr { --cols: minmax(0, 1fr); }
  mark { background: #ffd257; color: #10304f; border-radius: 6px; padding: 2px 6px; margin-left: -6px; }
</style>
