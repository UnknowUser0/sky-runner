<script>
  // Dropdown bahasa dan tombol tema di semua kepala halaman. Isi dropdown mengikuti src/locales/index.js.
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  import { languages } from '../locales/index.js'
  import { lang, setLang, tr } from './i18n.js'
  import { isDark, toggleTheme } from './theme.svelte.js'
  const items = Object.entries(languages).map(([k, label]) => ({ label, on: k === lang, run: () => setLang(k) }))
  const next = $derived(isDark() ? tr('Pakai tema siang') : tr('Pakai tema malam'))
</script>

<div class="prefs">
  <Menu label="{tr('Bahasa')}: {languages[lang]}" title={tr('Bahasa')} width={220} cls="lang" {items}>
    {#snippet trigger()}<Icon name="globe" size={22} /><span>{lang}</span><Icon name="chevron" size={16} />{/snippet}
  </Menu>
  <button type="button" aria-label={next} title={next} onclick={toggleTheme}><Icon name={isDark() ? 'sun' : 'moon'} size={22} /></button>
</div>

<style>
  .prefs { display: flex; flex: none; }
  .prefs > button, .prefs :global(.lang) { display: flex; align-items: center; justify-content: center; gap: 5px; min-width: 44px; height: 46px; padding: 0 8px; border: 0; background: none; color: var(--ink); }
  .prefs > button:hover, .prefs :global(.lang:hover), .prefs :global(.lang[aria-expanded='true']) { background: var(--fill); }
  .prefs span { font-size: 16px; font-weight: 700; text-transform: uppercase; }
  @media (max-width: 760px) { .prefs :global(.lang) { gap: 3px; padding: 0 4px; } .prefs :global(.lang > svg:first-child) { display: none; } .prefs :global(.panel) { position: fixed; top: auto; right: 12px; margin-top: 6px; } }
</style>
