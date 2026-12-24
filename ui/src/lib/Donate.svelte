<script>
  // Kartu donasi di sidebar. rail: sidebar ciut, tinggal ikonnya.
  import Kubus from './Kubus.svelte'
  import { tr } from './i18n.js'
  let { rail = false } = $props()
</script>

{#snippet heart()}<svg class="heart" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 21 3.2 12.2a5.6 5.6 0 0 1 8.8-6.8 5.6 5.6 0 0 1 8.8 6.8z" fill="#ff7a45" /></svg>{/snippet}

<a class="give black" class:rail href="https://github.com/sponsors/UnknowUser0" target="_blank" rel="noreferrer noopener" title={rail ? tr('Donasi') : undefined} aria-label={rail ? tr('Donasi') : undefined}>
  {#if rail}{@render heart()}{:else}
    <span class="say"><b>{tr('Gratis untuk semua')}</b><span>{tr('Donasi Anda membantu proyek ini terus berkembang.')}</span></span>
    <span class="go">{tr('Donasi')}</span>
    <span class="pal">{@render heart()}<span class="cube"><Kubus look={-1} /></span></span>
  {/if}
</a>

<style>
  .give { position: relative; flex: none; display: grid; gap: 14px; padding: 15px 14px 14px; overflow: hidden; text-decoration: none; }
  .say { display: grid; gap: 5px; font-size: 15px; line-height: 1.4; color: var(--soft); }
  b { color: var(--ink); font-size: 18px; font-weight: 800; letter-spacing: -0.02em; line-height: 1.2; }
  .go { justify-self: start; display: grid; place-items: center; min-height: 44px; padding: 0 20px; background: var(--btn); color: var(--btn-t); font-size: 16px; font-weight: 700; }
  .pal { position: absolute; right: 16px; bottom: 0; width: 54px; }
  .cube { display: block; height: 54px; margin-bottom: -10px; transition: transform 260ms cubic-bezier(0.3, 1.6, 0.5, 1); }
  .heart { width: 22px; height: 22px; display: block; }
  .pal .heart { position: absolute; left: -20px; top: -10px; rotate: -12deg; transition: transform 260ms cubic-bezier(0.3, 1.6, 0.5, 1); }
  .give:hover .cube, .give:focus-visible .cube { transform: translateY(-9px); }
  .give:hover .pal .heart, .give:focus-visible .pal .heart { transform: translateY(-9px) scale(1.3); }
  .rail { place-items: center; min-height: 46px; padding: 0; }
  /* Layar pendek: menu lebih penting, jadi kartu tinggal tombolnya. */
  @media (max-height: 760px) { .say { display: none; } .give:not(.rail) { padding: 10px 14px; } }
  @media (prefers-reduced-motion: reduce) { .cube, .heart { transition: none; } }
</style>
