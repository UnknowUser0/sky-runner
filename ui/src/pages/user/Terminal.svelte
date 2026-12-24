<script>
  // Terminal satu sandbox. Shell-nya hidup di VM, jadi menutup tab atau koneksi putus tidak menghentikan apa pun.
  import { FitAddon } from '@xterm/addon-fit'
  import { Terminal } from '@xterm/xterm'
  import '@xterm/xterm/css/xterm.css'
  import Status from '../../lib/Status.svelte'
  import { calm } from '../../lib/motion.js'
  import { resized, typed } from '../../lib/term.js'
  import { tr, trs } from '../../lib/i18n.js'

  let { id } = $props()
  let el
  let note = $state()
  let up = $state(false)
  let why = $state('')
  let retry = () => {}

  $effect(() => {
    const term = new Terminal({
      fontFamily: "'IBM Plex Mono', ui-monospace, monospace", fontSize: 15, lineHeight: 1.25, scrollback: 10000, cursorBlink: !calm(),
      theme: { background: '#17150f', foreground: '#ffffff', cursor: '#ffc61a', cursorAccent: '#17150f', selectionBackground: '#6b6040', scrollbarSliderBackground: '#8f8872', scrollbarSliderHoverBackground: '#ffc61a', scrollbarSliderActiveBackground: '#ffc61a', black: '#4a4535', brightBlack: '#a79f86', red: '#ff9a85', brightRed: '#ffb5a5', green: '#9ddb8b', brightGreen: '#b9ecaa', yellow: '#ffc61a', brightYellow: '#ffdc6b', blue: '#9cc3ff', brightBlue: '#bdd7ff', magenta: '#e8b0f0', brightMagenta: '#f3cdf8', cyan: '#86dcd8', brightCyan: '#b0ecea', white: '#e9e2c8', brightWhite: '#ffffff' },
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    let ws, wait, tries = 0, gone = false
    const send = (b) => ws?.readyState === 1 && ws.send(b)
    term.onData((s) => typed(s).forEach(send))
    term.onResize(({ cols, rows }) => send(resized(cols, rows)))
    term.attachCustomKeyEventHandler((e) => {
      if (e.key === 'F6') return e.type === 'keydown' && (e.preventDefault(), note.focus()), false // jalan keluar untuk pengguna keyboard
      // Ctrl+V menempel, dan Ctrl+C menyalin bila ada teks terpilih; selain itu tetap menuju shell.
      return !(e.ctrlKey && !e.altKey && !e.shiftKey && (e.key === 'v' || (e.key === 'c' && term.hasSelection())))
    })

    function connect() {
      clearTimeout(wait)
      ws = new WebSocket(`${location.origin.replace('http', 'ws')}/api/v1/me/sandboxes/${id}/terminal`)
      ws.binaryType = 'arraybuffer'
      ws.onopen = () => {
        term.reset() // server memutar ulang keluaran terakhir
        ;[up, why, tries] = [true, '', 0]
        send(resized(term.cols, term.rows))
      }
      ws.onmessage = (e) => term.write(new Uint8Array(e.data))
      ws.onclose = (e) => {
        if (gone) return
        up = false
        why = trs(e.reason)
        wait = setTimeout(connect, Math.min(15000, 1000 * 2 ** tries++))
      }
    }
    retry = () => (ws.close(), (tries = 0), connect())

    // Ukuran huruf dihitung sekali saat dibuka, jadi tunggu hurufnya siap.
    const size = new ResizeObserver(() => term.element && fit.fit())
    document.fonts.load("15px 'IBM Plex Mono'").catch(() => {}).then(() => {
      if (gone) return
      term.open(el)
      term.textarea.setAttribute('aria-label', tr('Terminal'))
      fit.fit()
      size.observe(el)
      term.focus()
      connect()
    })
    return () => {
      gone = true
      clearTimeout(wait)
      size.disconnect()
      ws?.close()
      term.dispose()
    }
  })
</script>

<section class="bare">
  <div class="screen"><div bind:this={el}></div></div>
  <div class="foot" tabindex="-1" bind:this={note}>
    <span role="status"><Status kind={up ? 'run' : 'prep'} label={up ? tr('Tersambung') : tr('Menyambungkan…')} /></span>
    {#if !up && why}<span class="error">{why}</span><button class="btn sm" onclick={() => retry()}>{tr('Coba sekarang')}</button>{/if}
    <span class="hint">{tr('F6 untuk keluar dari terminal. Shell tetap berjalan saat tab ditutup.')}</span>
  </div>
</section>

<style>
  .screen { height: clamp(320px, calc(100dvh - 330px), 900px); padding: 14px 6px 14px 16px; background: #17150f; }
  .screen > div { height: 100%; }
  .screen:focus-within { outline: 3px solid var(--sun); outline-offset: -3px; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 18px; min-height: 48px; padding-top: 8px; }
  .hint { margin-left: auto; }
  @container main (max-width: 760px) { .screen { padding: 10px 2px 10px 10px; } .hint { margin: 0; } }
</style>
