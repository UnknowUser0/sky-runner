<script>
  // Peta blok runner yang hidup: satu blok per pemilik (atau repo), makin besar makin banyak. Memilih blok menyaring papan
  // (DepBoard) lewat query alamat bernama sama dengan by. d: jawaban server (LivePage).
  import { blocks } from './blocks.js'
  import { NEUTRAL, since, toneOf } from './dial.js'
  import { clock } from './clock.svelte.js'
  import { calm } from './motion.js'
  import { replaceQuery, route } from './router.svelte.js'
  import { num, tr } from './i18n.js'
  import { tick } from 'svelte'
  import Hopper from './Hopper.svelte'
  import { perches } from './blocks.js'
  let { d, by = 'owner' } = $props()
  let on = $state('') // blok yang sedang ditunjuk
  let w = $state(0), h = $state(0)
  const tone = $derived(toneOf(d.groups))
  const map = $derived(blocks(d.groups, w, h, d.all, d.group_count))
  const picked = $derived(route.q[by])
  const about = $derived(d.groups.find((o) => o.name === (on || picked)))
  const pct = (n) => { const p = (n / d.all) * 100; return p < 1 ? '<1%' : Math.round(p) + '%' }
  const rest = (n) => by === 'repo' ? (n === d.group_count ? tr('{n} repo', { n }) : tr('{n} repo lain', { n })) : n === d.group_count ? tr('{n} pemilik', { n }) : tr('{n} pemilik lain', { n })
  // Tempat si Kubus berdiri: lantai tiap blok yang tidak ditempati angka dan nama. Diukur setelah blok selesai bergeser.
  let el, spots = $state.raw([])
  const size = $derived(w < 700 ? 44 : 60)
  $effect(() => {
    const now = [map, w, h, size]
    let off = false
    const t = setTimeout(async () => {
      await tick()
      if (off) return
      const box = el.getBoundingClientRect()
      const next = perches([...el.querySelectorAll('.block')].map((b) => {
        const r = b.getBoundingClientRect(), text = document.createRange()
        const parts = [...b.querySelectorAll('.in > *')].map((n) => (text.selectNodeContents(n), text.getBoundingClientRect())).filter((p) => p.width)
        return { x: r.left - box.left, y: r.top - box.top, w: r.width, h: r.height,
          right: Math.min(r.width, Math.max(0, ...parts.map((p) => p.right - r.left))), bottom: Math.max(0, ...parts.map((p) => p.bottom - r.top)) }
      }), size)
      spots = next
    }, spots.length ? 400 : 0)
    return () => ((off = true), clearTimeout(t), now)
  })
  function choose(name) {
    const drop = name === picked
    replaceQuery({ [by]: drop ? '' : name, page: '' })
    if (!drop) document.getElementById('papan')?.scrollIntoView({ block: 'nearest', behavior: calm() ? 'auto' : 'smooth' })
  }
</script>

{#snippet name(b)}<span class="in"><strong>{num(b.n)}</strong><span>{b.rest ? rest(b.rest) : b.name}</span></span>{/snippet}

<div class="map" role="group" aria-label={by === 'repo' ? tr('Runner menurut repo') : tr('Runner menurut pemilik repo')} bind:this={el} bind:clientWidth={w} bind:clientHeight={h}>
  {#each map as b, i (b.name)}
    {@const c = b.rest ? NEUTRAL : tone(b.name)}
    {@const pos = `left:${b.x}%;top:${b.y}%;width:${b.w}%;height:${b.h}%;` + (c === NEUTRAL ? `background:${b.rest ? '#5f583f' : i % 2 ? '#4a4535' : '#38331f'};color:#fff` : `background:${c};color:#17150f`)}
    {#if b.rest}<div class="block" style={pos}>{@render name(b)}</div>
    {:else}<button type="button" class="block" style={pos} aria-pressed={picked === b.name} title={b.name} onclick={() => choose(b.name)} onpointerenter={() => (on = b.name)} onpointerleave={() => (on = '')} onfocus={() => (on = b.name)} onblur={() => (on = '')}>{@render name(b)}</button>{/if}
  {/each}
  {#if spots.length}<Hopper {spots} {size} cheer={d.all} edge />{/if}
</div>
<p class="about">
  {#if about}<b>{about.name}</b><span>{tr('{count} runner', { n: about.n, count: num(about.n) })}</span><span>{tr('{pct} dari semua', { pct: pct(about.n) })}</span><span>{tr('terlama {time}', { time: since(about.start, clock.t) })}</span>
  {:else}{tr('Makin besar bloknya, makin banyak runnernya. Pilih satu blok untuk menyaring papan di bawah.')}{/if}
</p>

<style>
  .map { position: relative; flex: 1 0 auto; height: var(--map, 470px); margin-top: 24px; background: #17150f; }
  .block { position: absolute; padding: 0; border: 2px solid #17150f; border-radius: 0; text-align: left; overflow: hidden; container-type: size; transition: left 350ms, top 350ms, width 350ms, height 350ms; }
  .in { display: flex; flex-direction: column; justify-content: center; height: 100%; padding: 4px 10px; line-height: 1.15; }
  .in strong { font-size: clamp(19px, 17cqmin, 68px); line-height: 1; font-weight: 900; letter-spacing: -0.04em; }
  .in > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 16px; }
  @container (max-width: 48px) or (max-height: 42px) { .in { display: none; } }
  button.block:hover { filter: brightness(1.12); }
  .block[aria-pressed='true'] { box-shadow: inset 0 0 0 5px currentColor; }
  .block:focus-visible { outline: 3px solid currentColor; outline-offset: -8px; }
  .about { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 22px; min-height: 48px; padding-top: 12px; font-size: 18px; }
  .about b { overflow-wrap: anywhere; }
  @media (prefers-reduced-motion: reduce) { .block { transition: none; } }
  @container main (max-width: 760px) {
    .map { height: min(420px, var(--map, 420px)); margin-top: 18px; }
    .about { min-height: 76px; align-content: flex-start; font-size: 17px; }
  }
</style>
