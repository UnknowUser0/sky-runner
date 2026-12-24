<script>
  // Kerangka dashboard kedua workspace: sidebar bergrup, bilah atas dengan menu, dan bilah bawah plus laci di HP.
  import { animate } from 'motion'
  import { tick, untrack } from 'svelte'
  import { route } from './router.svelte.js'
  import { live } from './live.js'
  import { ago } from './format.js'
  import { activeKey } from './nav.js'
  import { notes, loadNotes } from './notes.svelte.js'
  import { githubError } from './flash.js'
  import { calm, enter, fold, spring } from './motion.js'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  import Pill from './Pill.svelte'
  import Prefs from './Prefs.svelte'
  import Donate from './Donate.svelte'
  import Logo from './Logo.svelte'
  import { tr } from './i18n.js'

  // nav: [{ key, label, short?, icon, count?, countLabel?, flag? }] atau grup [{ label, icon, items: [...] }].
  // tabs: kunci untuk bilah bawah HP. space: { name, items } pemilih workspace. account: { name, href, avatar }.
  // opennote(event, note): dipanggil saat notifikasi di menu dibuka.
  let { nav, tabs, space, account, onsearch = null, onlogout, opennote = undefined, children } = $props()
  const flat = $derived(nav.flatMap((n) => n.items ?? [n]))
  const active = $derived(activeKey(flat.map((n) => n.key), route.seg))
  const group = $derived(nav.find((n) => n.items?.some((i) => i.key === active)))
  const here = $derived(flat.find((n) => n.key === active))
  const crumbs = $derived(here ? [group?.label, here.label].filter(Boolean) : [{ notifications: tr('Notifikasi'), account: tr('Akun saya') }[route.seg[0]] ?? tr('Halaman lain')])
  const unread = $derived(notes.unread ? tr('Notifikasi, {unread} belum dibaca', { unread: notes.unread }) : tr('Notifikasi'))

  // Grup yang memuat halaman aktif selalu terbuka; sisanya mengikuti pilihan pengguna.
  let opened = $state({})
  $effect(() => {
    if (group) opened[group.label] = true
  })

  const KEY = 'sky.rail'
  let rail = $state(localStorage.getItem(KEY) === '1')
  let aside
  function setRail(v) {
    const from = aside.offsetWidth
    rail = v
    localStorage.setItem(KEY, v ? '1' : '0')
    tick().then(() => {
      aside.style.width = ''
      animate(aside, { width: [from + 'px', aside.offsetWidth + 'px'] }, { duration: 0.28, ease: [0.2, 0.7, 0.2, 1] }).then(() => (aside.style.width = ''))
    })
  }
  function toggle(n) {
    if (rail) (setRail(false), (opened[n.label] = true))
    else opened[n.label] = !opened[n.label]
  }

  // Laci di HP: isi yang sama dengan sidebar.
  let drawer = $state(false)
  let box = $state()
  const slideIn = (el) => (el.showModal(), void animate(el, { x: ['-100%', '0%'] }, { ...spring, damping: 40 }))
  function shut() {
    if (!box || calm()) return void (drawer = false)
    animate(box, { x: '-100%' }, { duration: 0.18 }).then(() => (drawer = false))
  }

  $effect(() => {
    loadNotes()
    return live(['notifications'], loadNotes, 60000)
  })
  // Lonceng bergoyang hanya saat ada kabar baru.
  let bell = $state()
  let seen = null
  $effect(() => {
    const n = notes.unread
    if (seen !== null && n > seen && bell) animate(bell, { rotate: [0, -16, 14, -9, 6, 0] }, { duration: 0.7 })
    if (notes.items) seen = n
  })

  const path = $derived(route.seg.join('/'))
  let main
  $effect(() => {
    path
    untrack(() => drawer && shut())
    let stop
    let gone = false
    tick().then(() => gone || (stop = enter(main)))
    return () => ((gone = true), stop?.())
  })

  const me = $derived([
    { label: tr('Akun saya'), sub: account.name, icon: 'users', href: account.href },
    { label: tr('Keluar'), icon: 'exit', run: onlogout },
  ])
</script>

{#snippet count(n)}
  {#if n.count}<span class="count">{n.count > 99 ? '99+' : n.count}<span class="sr"> {n.countLabel}</span></span>
  {:else if n.flag}<span class="count" aria-hidden="true">!</span><span class="sr">{tr('perlu ditangani')}</span>{/if}
{/snippet}
{#snippet face()}<span class="ava" aria-hidden="true">{#if account.avatar}<img src={account.avatar} alt="" />{:else}{account.name.replace('@', '').slice(0, 1).toUpperCase()}{/if}</span>{/snippet}

{#snippet side(rail)}
  <a class="brand" href="#/" aria-label={tr('sky-runner, ke beranda')}><Logo size={30} />{#if !rail}<span>sky-runner</span>{/if}</a>
  <Menu label={tr('Pindah workspace, sekarang {name}', { name: space.name })} title={rail ? space.name : undefined} items={space.items} side="left" width={248} cls="space">
    {#snippet trigger()}<Icon name="swap" size={22} />{#if !rail}<span class="grow">{space.name}</span><Icon name="chevron" size={19} />{/if}{/snippet}
  </Menu>
  <nav aria-label={tr('Utama')}>
    <Pill dep={[active, rail, nav, JSON.stringify(opened)]} />
    {#each nav as n (n.label)}
      {#if n.items}
        {@const on = !rail && !!opened[n.label]}
        <button type="button" class="row" title={rail ? n.label : undefined} aria-label={rail ? n.label : undefined} aria-expanded={on} data-on={!on && group === n ? '' : undefined} onclick={() => toggle(n)}>
          <Icon name={n.icon} size={22} />{#if !rail}<span class="grow">{n.label}</span>{/if}
          {#if !on}{@render count(n.items.find((i) => i.count) ?? n.items.find((i) => i.flag) ?? {})}{/if}
          {#if !rail}<span class="chev" class:on><Icon name="chevron" size={19} /></span>{/if}
        </button>
        <div class="sub" use:fold={on}>
          {#each n.items as i (i.key)}<a class="row" href={'#/' + i.key} aria-current={active === i.key ? 'page' : undefined}><span class="grow">{i.label}</span>{@render count(i)}</a>{/each}
        </div>
      {:else}
        <a class="row" href={'#/' + n.key} title={rail ? n.label : undefined} aria-label={rail ? n.label : undefined} aria-current={active === n.key ? 'page' : undefined}><Icon name={n.icon} size={22} />{#if !rail}<span class="grow">{n.label}</span>{/if}{@render count(n)}</a>
      {/if}
    {/each}
  </nav>
  <Donate {rail} />
  <a class="row fit" href="/#/docs" title={rail ? tr('Dokumentasi') : undefined} aria-label={rail ? tr('Dokumentasi') : undefined}><Icon name="book" size={22} />{#if !rail}<span class="grow">{tr('Dokumentasi')}</span>{/if}</a>
{/snippet}

<a class="skip sr" href="#main" onclick={(e) => (e.preventDefault(), document.getElementById('main').focus())}>{tr('Lewati ke konten')}</a>
<div class="app">
  <aside class="side ground" class:rail bind:this={aside}>
    {@render side(rail)}
    <button type="button" class="row fit" onclick={() => setRail(!rail)} aria-label={rail ? tr('Lebarkan sidebar') : undefined} title={rail ? tr('Lebarkan sidebar') : undefined}><Icon name="panel" size={22} />{#if !rail}<span class="grow">{tr('Ciutkan sidebar')}</span>{/if}</button>
  </aside>
  <div class="work">
    <header>
      <a class="home" href="#/" aria-label={tr('sky-runner, ke beranda')}><Logo size={30} /></a>
      <p class="crumbs">{#each crumbs as c, i}{#if i}<Icon name="chevron" size={17} />{/if}<span class:last={i === crumbs.length - 1}>{c}</span>{/each}</p>
      {#if onsearch}<button class="find" onclick={onsearch} aria-label={tr('Cari')}><Icon name="search" size={21} /><span class="grow">{tr('Cari host, job, tenant')}</span><kbd>Ctrl K</kbd></button>{/if}
      <Prefs />
      <Menu label={unread} title={tr('Notifikasi')} width={380} cls="tool" onopen={loadNotes}>
        {#snippet trigger()}<span class="bell" bind:this={bell}><Icon name="bell" size={23} /></span>{#if notes.unread}<span class="count" aria-hidden="true">{notes.unread > 99 ? '99+' : notes.unread}</span>{/if}{/snippet}
        {#snippet children(close)}
          <p class="nh"><b>{tr('Notifikasi')}</b>{#if notes.unread}<span class="soft">{tr('{unread} belum dibaca', { unread: notes.unread })}</span>{/if}</p>
          {#each notes.items?.slice(0, 5) ?? [] as n (n.id)}
            <a class="nn" class:new={n.unread} href={n.link || '#/'} onclick={(e) => (opennote?.(e, n), close())}><b>{n.title}</b><span>{n.body}</span><small class="soft">{ago(n.created_at)}{#if n.unread}, <span>{tr('belum dibaca')}</span>{/if}</small></a>
          {:else}<p class="none soft">{notes.err || (notes.items ? tr('Belum ada notifikasi.') : tr('Memuat…'))}</p>{/each}
          <a class="all" href="#/notifications" onclick={close}>{tr('Lihat semua notifikasi')}</a>
        {/snippet}
      </Menu>
      <Menu label={tr('Menu akun {name}', { name: account.name })} title={account.name} items={me} width={270} cls="tool">
        {#snippet trigger()}{@render face()}{/snippet}
      </Menu>
    </header>
    <main bind:this={main} id="main" tabindex="-1">
      {#if githubError}<div class="flash"><div class="note bad" role="alert"><p><b>{tr('GitHub belum terkait.')}</b> {githubError}</p></div></div>{/if}
      {@render children()}
    </main>
  </div>
</div>

{#if drawer}
  <dialog bind:this={box} use:slideIn class="side ground" aria-label={tr('Menu')} oncancel={(e) => (e.preventDefault(), shut())} onmousedown={(e) => e.target === e.currentTarget && e.offsetX > e.currentTarget.offsetWidth && shut()} onclick={(e) => e.target.closest('a') && shut()}>
    <button type="button" class="shut" onclick={shut} aria-label={tr('Tutup menu')}><Icon name="x" size={24} /></button>
    {@render side(false)}
  </dialog>
{/if}

<nav class="bottom" aria-label={tr('Pintasan')}>
  <Pill dep={active} />
  {#each tabs.map((t) => flat.find((n) => n.key === t)) as n (n.key)}
    <a href={'#/' + n.key} aria-current={active === n.key ? 'page' : undefined}><Icon name={n.icon} size={23} /><span>{n.short ?? n.label}</span>{@render count(n)}</a>
  {/each}
  <button type="button" onclick={() => (drawer = true)} aria-haspopup="dialog" data-on={!tabs.includes(active) ? '' : undefined}><Icon name="menu" size={23} /><span>{tr('Menu')}</span></button>
</nav>

<style>
  .skip:focus { position: fixed; z-index: 40; top: 8px; left: 8px; width: auto; height: auto; clip-path: none; padding: 12px 18px; background: var(--btn); color: var(--btn-t); }
  .app { display: flex; min-height: 100vh; }
  .side { --pill: var(--btn); display: flex; flex-direction: column; gap: 10px; width: 264px; flex: none; padding: 14px 12px; }
  aside.side { position: sticky; z-index: 6; top: 0; height: 100vh; border-right: 1px solid light-dark(#ffc61a, #3d3828); }
  .rail { width: 72px; }
  .brand { display: flex; align-items: center; gap: 9px; min-height: 44px; padding: 0 9px; font-size: 22px; font-weight: 900; letter-spacing: -0.03em; text-decoration: none; white-space: nowrap; }
  .side :global(.space) { width: 100%; display: flex; align-items: center; gap: 9px; min-height: 48px; padding: 0 9px 0 11px; border: 2px solid var(--edge); background: none; font-size: 16px; font-weight: 700; letter-spacing: -0.01em; text-align: left; white-space: nowrap; overflow: hidden; }
  .side :global(.space:hover) { background: var(--fill); }
  .side nav { position: relative; isolation: isolate; flex: 1; min-height: 0; overflow: hidden auto; margin: 4px -4px 0; padding: 4px; }
  .row { width: 100%; display: flex; align-items: center; gap: 12px; min-height: 46px; padding: 0 13px; border: 0; background: none; color: var(--ink); font-size: 17px; font-weight: 600; text-align: left; text-decoration: none; white-space: nowrap; transition: color 160ms; }
  .row:hover { text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 5px; }
  .row:focus-visible { outline-offset: -3px; }
  .row[aria-current], .row[data-on] { color: var(--btn-t); }
  .row[aria-current]:focus-visible, .row[data-on]:focus-visible { outline-color: var(--btn-t); }
  .grow { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .sub .row { min-height: 44px; padding-left: 47px; font-weight: 500; }
  .sub .row[aria-current] { font-weight: 700; }
  .chev { display: grid; transition: rotate 220ms; }
  .chev.on { rotate: 180deg; }
  .fit { flex: none; font-size: 16px; }
  .count { min-width: 22px; height: 22px; padding: 0 6px; display: grid; place-items: center; flex: none; background: var(--btn); color: var(--btn-t); font-size: 14px; font-weight: 700; }
  .row[aria-current] .count, .row[data-on] .count { background: var(--btn-t); color: var(--btn); }
  .rail .row { position: relative; }
  .rail .row .count { position: absolute; top: 3px; right: 1px; min-width: 18px; height: 18px; padding: 0 4px; font-size: 13px; }

  .work { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  header { position: sticky; z-index: 5; top: 0; display: flex; align-items: center; gap: 6px; min-height: 64px; padding: 0 24px 0 32px; background: var(--bg); border-bottom: 1px solid var(--line); }
  .home { display: none; }
  .crumbs { flex: 1; min-width: 0; display: flex; align-items: center; gap: 6px; color: var(--soft); white-space: nowrap; }
  .crumbs :global(svg) { rotate: -90deg; }
  .crumbs .last { color: var(--ink); font-weight: 700; overflow: hidden; text-overflow: ellipsis; }
  .find { width: min(340px, 34vw); display: flex; align-items: center; gap: 10px; min-height: 44px; margin-right: 8px; padding: 0 12px; border: 2px solid var(--line); background: none; color: var(--soft); font-size: 16px; text-align: left; white-space: nowrap; }
  .find:hover { border-color: var(--edge); }
  kbd { padding: 1px 7px; background: var(--track); color: var(--ink); font: 500 14px var(--sans); }
  header :global(.tool) { position: relative; width: 46px; height: 46px; display: grid; place-items: center; border: 0; background: none; }
  header :global(.tool:hover), header :global(.tool[aria-expanded='true']) { background: var(--fill); }
  header :global(.tool .count) { position: absolute; top: 3px; right: 1px; min-width: 19px; height: 19px; padding: 0 4px; font-size: 13px; }
  .bell { display: grid; transform-origin: 50% 10%; }
  .ava { width: 34px; height: 34px; display: grid; place-items: center; overflow: hidden; border-radius: 50%; background: var(--btn); color: var(--btn-t); font-weight: 800; }
  .ava img { width: 100%; height: 100%; object-fit: cover; }
  .nh { display: flex; justify-content: space-between; align-items: baseline; padding: 8px 12px 10px; font-size: 16px; }
  header a.nn { display: grid; gap: 2px; padding: 11px 12px; border-top: 1px solid var(--line); font-size: 16px; line-height: 1.35; text-decoration: none; }
  header a.nn:hover, header a.all:hover { background: var(--fill); }
  .nn.new { box-shadow: inset 4px 0 #ffc61a; }
  .nn small { font-size: 15px; }
  .none { padding: 14px 12px; border-top: 1px solid var(--line); font-size: 16px; }
  header a.all { display: grid; place-items: center; min-height: 46px; font-size: 16px; text-decoration: none; border-top: 1px solid var(--line); font-weight: 700; }
  main { --pad: max(32px, calc((100cqw - 1560px) / 2)); container: main / inline-size; outline: none; flex: 1; }
  .flash { padding: 24px 32px 0; }
  .bottom { display: none; }
  dialog.side { position: fixed; inset: 0 auto 0 0; width: min(310px, 86vw); max-width: none; height: 100dvh; max-height: none; margin: 0; border: 0; color: var(--ink); overflow: visible; }
  dialog::backdrop { background: rgb(23 21 15 / 0.6); }
  .shut { position: absolute; top: 14px; right: 10px; width: 44px; height: 44px; display: grid; place-items: center; border: 0; background: none; }

  @media (max-width: 1100px) { .find { width: 46px; padding: 0; justify-content: center; border-color: transparent; margin: 0; color: var(--ink); } .find span, kbd { display: none; } }
  @media (max-width: 900px) {
    aside.side { display: none; }
    header { min-height: 60px; padding: 0 10px 0 16px; gap: 2px; }
    .home { display: grid; margin-right: 8px; }
    main { padding-bottom: calc(76px + env(safe-area-inset-bottom)); }
    .flash { padding: 20px 20px 0; }
    header :global(.panel) { position: fixed; top: 62px; right: 12px; }
    .bottom { position: fixed; isolation: isolate; z-index: 5; left: 0; right: 0; bottom: 0; display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); padding-bottom: env(safe-area-inset-bottom); background: #17150f; color: #fff; --pill: #ffc61a; --ink: #ffffff; }
    .bottom > a, .bottom > button { position: relative; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 3px; min-height: 62px; padding: 0; border: 0; background: none; font-size: 14px; font-weight: 700; text-decoration: none; }
    .bottom > [aria-current], .bottom > [data-on] { color: #17150f; }
    .bottom > :focus-visible { outline-offset: -4px; }
    .bottom .count { position: absolute; top: 5px; left: calc(50% + 8px); min-width: 19px; height: 19px; padding: 0 5px; font-size: 13px; background: #fff; color: #17150f; }
  }
</style>
