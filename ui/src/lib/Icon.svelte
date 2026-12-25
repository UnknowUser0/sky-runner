<script module>
  const I = {
    search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>',
    bell: '<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4z"/><path d="M10 21h4"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    panel: '<rect x="4" y="5" width="16" height="14"/><path d="M10 5v14"/>',
    globe: '<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c5 5 5 12 0 17M12 3.5c-5 5-5 12 0 17"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4"/>',
    moon: '<path d="M19 14.5A8 8 0 0 1 9.5 5a8 8 0 1 0 9.5 9.5z"/>',
    exit: '<path d="M14 4H5v16h9M10 12h10l-4-4M20 12l-4 4"/>',
    home: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7v5l-3.5 2"/>',
    host: '<rect x="4" y="4" width="16" height="7" rx="2"/><rect x="4" y="13" width="16" height="7" rx="2"/><path d="M8 7.5h.01M8 16.5h.01"/>',
    job: '<path d="M7 4.5v15l12-7.5z"/>',
    tenant: '<path d="M4 20V8l7-4v16M11 10h9v10M4 20h16M15 14h1M15 17h1M7.5 11h.01M7.5 15h.01"/>',
    limit: '<path d="M4 17a8 8 0 1 1 16 0"/><path d="m12 17 4-5"/>',
    tag: '<path d="M4 4h8l8 8-8 8-8-8z"/><path d="M8.5 8.5h.01"/>',
    users: '<circle cx="9" cy="8" r="3.5"/><path d="M3 20a6 6 0 0 1 12 0M16 5a3.5 3.5 0 0 1 0 6.5M18 14.5a6 6 0 0 1 3 5.5"/>',
    repo: '<path d="M6 4h13v16H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z"/><path d="M4 17a2 2 0 0 1 2-1.5h13M9 8h6"/>',
    book: '<path d="M12 6c-2-1.5-4.5-2-8-2v14c3.5 0 6 .5 8 2 2-1.5 4.5-2 8-2V4c-3.5 0-6 .5-8 2zM12 6v14"/>',
    term: '<rect x="3" y="5" width="18" height="14"/><path d="m7 9 3 3-3 3M12 15h5"/>',
    gear: '<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>',
    swap: '<path d="M4 8h15l-4-4M20 16H5l4 4"/>',
    back: '<path d="M19 12H5l6-6M5 12l6 6"/>',
    next: '<path d="M5 12h14l-6-6M19 12l-6 6"/>',
    copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5h10"/>',
    check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
    x: '<path d="M6 6l12 12M18 6 6 18"/>',
    menu: '<path d="M5 7h14M5 12h14M5 17h14"/>',
    chevron: '<path d="m6 9 6 6 6-6"/>',
    eye: '<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
    eyeoff: '<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z"/><path d="M4 4l16 16"/>',
    inf: '<path d="M8 8.5c-5 0-5 7 0 7 4 0 4-7 8-7 5 0 5 7 0 7-4 0-4-7-8-7z"/>',
    github: '<path d="M9 19c-4 1.3-4-2-6-2.5M15 21v-3.5c0-1 .1-1.4-.5-2 2.8-.3 5.5-1.4 5.5-6a4.6 4.6 0 0 0-1.3-3.2 4.2 4.2 0 0 0-.1-3.2s-1.1-.3-3.5 1.3a12 12 0 0 0-6.2 0C6.5 2.800 5.400 3.100 5.400 3.100a4.200 4.200 0 0 0-.1 3.200A4.600 4.600 0 0 0 4 9.5c0 4.600 2.700 5.700 5.5 6-.6.600-.6 1.200-.5 2V21"/>',
    gitlab: '<path d="M12 21 3 13.500 5.500 4l3 6.500h7l3-6.500L21 13.500z"/>',
    gitea: '<path d="M5 9h12v5a5 5 0 0 1-5 5h-2a5 5 0 0 1-5-5zM17 10.500h1.500a2.250 2.250 0 0 1 0 4.500H17M9 3v2.500M13 3v2.500"/>',
    // status
    run: '<circle cx="12" cy="12" r="6" fill="currentColor"/>',
    prep: '<circle cx="12" cy="12" r="7" stroke-dasharray="4 4"/>',
    off: '<path d="M6 12h12"/>',
    rej: '<circle cx="12" cy="12" r="8"/><path d="m7 17 10-10"/>',
    dot: '<circle cx="12" cy="12" r="6"/>',
  }
</script>

<script>
  let { name, size = 20 } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <!-- eslint-disable-next-line svelte/no-at-html-tags -- konstanta di berkas ini -->
  {@html I[name]}
</svg>

<style>
  svg { flex: none; }
</style>
