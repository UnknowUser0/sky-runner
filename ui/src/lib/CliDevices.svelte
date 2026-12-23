<script>
  // Perangkat yang masuk lewat sky-sandbox-cli; tidak tampil bila belum ada.
  import { api, get } from './api.js'
  import { ago } from './format.js'
  import { date, tr } from './i18n.js'
  let items = $state([])
  let err = $state('')
  const load = () => get('/me/cli').then((r) => ((items = r.items), (err = '')), (e) => (err = e.message))
  load()
  const revoke = (t) => api('DELETE', '/me/cli/' + t.id).then(load, (e) => (err = e.message))
</script>

{#if err}<p class="error" role="alert">{err}</p>{/if}
{#if items.length}
  <section class="narrow">
    <div class="sec"><h2>{tr('Perangkat sky-sandbox-cli')}</h2></div>
    {#each items as t (t.id)}
      <div class="tr fold" style="--cols: minmax(0, 1fr) auto">
        <span class="lead"><b>{t.device}</b><small>{t.last_used_at ? tr('Dipakai {ago}', { ago: ago(t.last_used_at) }) : tr('Belum pernah dipakai')}, {tr('berlaku sampai {date}', { date: date(t.expires_at, { day: 'numeric', month: 'long' }) })}</small></span>
        <button class="btn text sm danger" onclick={() => revoke(t)} aria-label={tr('Cabut izin {device}', { device: t.device })}>{tr('Cabut izin')}</button>
      </div>
    {/each}
  </section>
{/if}
