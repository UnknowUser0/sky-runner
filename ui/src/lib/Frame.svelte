<script>
  // Kerangka kedua workspace: sidebar di layar lebar, bilah bawah di HP.
  import { route } from './router.svelte.js'
  import { live } from './live.js'
  import { notes, loadNotes } from './notes.svelte.js'
  import { githubError } from './flash.js'
  import { animate } from 'motion'
  import { tick } from 'svelte'
  import Icon from './Icon.svelte'
  import Pill from './Pill.svelte'
  import Logo from './Logo.svelte'
  import Weather from './Weather.svelte'

  // nav: [{ key, label, icon, count?, countLabel?, gap? }]; tabs: kunci nav untuk bilah bawah.
  // foot: [{ label, icon, href?, run?, key?, flag? }]; account: { name, sub, href, key, avatar }.
  let { nav, tabs, foot, account, weather = null, onsearch = null, children } = $props()
  const section = $derived(route.seg[0] ?? '')
  const bell = $derived({ key: 'notifications', label: 'Notifikasi', icon: 'bell', count: notes.unread, countLabel: 'belum dibaca' })
  const items = $derived([...nav, bell])

  $effect(() => {
    loadNotes()
    return live(['notifications'], loadNotes, 60000)
  })

  // Isi halaman terangkat sedikit saat berpindah; tidak saat pertama dimuat atau hanya filter yang berubah.
  const path = $derived(route.seg.join('/'))
  let main
  let first = true
  $effect(() => {
    path
    if (first) return void (first = false)
    tick().then(() => { const b = main?.querySelector('.body'); if (b) animate(b, { opacity: [0, 1], y: [14, 0] }, { duration: 0.28, ease: 'easeOut' }) })
  })
</script>

{#snippet count(n)}
  {#if n.count}<span class="count" class:bad={n.bad}>{n.count > 99 ? '99+' : n.count}<span class="sr"> {n.countLabel}</span></span>{/if}
{/snippet}
{#snippet link(n)}
  <a class="item" class:gap={n.gap} href={'#/' + n.key} aria-current={section === n.key ? 'page' : undefined}><Icon name={n.icon} size={21} /><span>{n.label}</span>{@render count(n)}</a>
{/snippet}

<a class="skip sr" href="#main" onclick={(e) => (e.preventDefault(), document.getElementById('main').focus())}>Lewati ke konten</a>
<div class="shell">
  <aside>
    <Pill dep={[section, weather?.kind, foot.length, nav.length]} />
    <a class="brand" href="#/"><Logo size={36} />sky-runner</a>
    {#if onsearch}
      <div>
        <button class="item" onclick={onsearch}><Icon name="search" size={21} /><span>Cari</span><kbd>Ctrl K</kbd></button>
        {@render link(bell)}
      </div>
    {/if}
    <nav aria-label="Utama">
      {#each nav as n (n.key)}{@render link(n)}{/each}
      {#if !onsearch}{@render link({ ...bell, gap: true })}{/if}
    </nav>
    <div class="foot">
      {#if weather && section !== ''}
        <a class="chip-w sky {weather.kind}" href="#/"><Weather kind={weather.kind} width={46} onsky /><span><b>{weather.title}</b><br />{weather.short}</span></a>
      {/if}
      {#each foot as f}
        {#if f.run}<button class="item" onclick={f.run}><Icon name={f.icon} size={21} /><span>{f.label}</span></button>
        {:else}{@render link({ ...f, count: f.flag ? '!' : 0, countLabel: 'perlu ditangani' })}{/if}
      {/each}
      <a class="acct" href={account.href} aria-current={section === account.key ? 'page' : undefined}>
        <span class="ava" aria-hidden="true">{#if account.avatar}<img src={account.avatar} alt="" />{:else}{account.name.replace('@', '').slice(0, 1).toUpperCase()}{/if}</span>
        <span class="who"><b>{account.name}</b><span class="soft">{account.sub}</span></span>
      </a>
    </div>
  </aside>
  <main bind:this={main} id="main" tabindex="-1">
    {#if githubError}<div class="flash"><div class="note bad" role="alert"><p><b>GitHub belum terkait.</b> {githubError}</p></div></div>{/if}
    {@render children()}
  </main>
</div>
<nav class="bottom" aria-label="Utama">
  <Pill dep={section} radius={16} />
  {#each tabs as t}
    {@const n = items.find((x) => x.key === t) ?? t}
    <a href={'#/' + n.key} aria-current={section === n.key || n.also?.includes(section) ? 'page' : undefined}><Icon name={n.icon} size={23} /><span>{n.short ?? n.label}</span>{@render count(n)}</a>
  {/each}
</nav>

<style>
  .skip:focus { position: fixed; z-index: 9; top: 8px; left: 8px; width: auto; height: auto; clip-path: none; padding: 12px 18px; border-radius: 99px; background: var(--btn); color: var(--btn-t); }
  .shell { display: grid; grid-template-columns: 268px minmax(0, 1fr); min-height: 100vh; }
  aside { position: sticky; top: 0; height: 100vh; overflow-y: auto; display: flex; flex-direction: column; gap: 18px; padding: 22px 14px 18px; background: var(--side); isolation: isolate; }
  main { container: main / inline-size; outline: none; }
  .brand { display: flex; align-items: center; gap: 10px; padding: 0 10px; font-size: 22px; font-weight: 700; letter-spacing: -0.02em; text-decoration: none; }
  .item { width: 100%; display: flex; align-items: center; gap: 12px; min-height: 46px; margin-top: 2px; padding: 0 14px; border: 0; border-radius: 14px; background: none; color: var(--ink); font-weight: 600; text-align: left; text-decoration: none; }
  .item > span:nth-of-type(1) { flex: 1; }
  .item:hover { background: color-mix(in srgb, var(--pill) 55%, transparent); }
  .item[aria-current]:hover, .acct[aria-current] { background: none; }
  .item.gap { margin-top: 18px; }
  .item:focus-visible, .acct:focus-visible { outline-offset: -3px; }
  kbd { font: inherit; font-size: 15px; font-weight: 500; color: var(--soft); }
  .count { min-width: 24px; height: 24px; padding: 0 7px; display: grid; place-items: center; border-radius: 99px; background: var(--btn); color: var(--btn-t); font-size: 15px; font-weight: 600; }
  .count.bad { background: var(--bad); color: var(--bg); }
  .foot { margin-top: auto; padding-top: 24px; }
  .chip-w { display: flex; align-items: center; gap: 12px; margin-bottom: 12px; padding: 10px 12px; border-radius: 18px; font-size: 16px; line-height: 1.25; text-decoration: none; }
  .chip-w b { font-weight: 700; }
  .acct { display: flex; align-items: center; gap: 10px; min-height: 56px; margin-top: 8px; padding: 0 12px; border-radius: 14px; font-size: 16px; line-height: 1.25; text-decoration: none; }
  .acct:not([aria-current]):hover { background: color-mix(in srgb, var(--pill) 55%, transparent); }
  .ava { width: 34px; height: 34px; flex: none; display: grid; place-items: center; overflow: hidden; border-radius: 50%; background: var(--btn); color: var(--btn-t); font-weight: 700; }
  .ava img { width: 100%; height: 100%; object-fit: cover; }
  .who { display: grid; min-width: 0; }
  .who > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .flash { padding: 20px 20px 0; }
  .bottom { display: none; }

  @media (max-width: 900px) {
    .shell { display: block; padding-bottom: calc(78px + env(safe-area-inset-bottom)); }
    aside { display: none; }
    .bottom { position: fixed; z-index: 5; left: 0; right: 0; bottom: 0; display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); padding: 8px 6px calc(10px + env(safe-area-inset-bottom)); background: var(--side); }
    .bottom a { position: relative; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 3px; min-height: 54px; border-radius: 16px; font-size: 14px; font-weight: 600; text-decoration: none; }
    .bottom .count { position: absolute; top: 2px; left: calc(50% + 6px); min-width: 20px; height: 20px; padding: 0 5px; font-size: 13px; }
  }
</style>
