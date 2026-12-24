<script>
  // Pemakaian dan limit pengguna: sandbox miliknya, lalu job dari semua akun GitHub-nya.
  import Tile from './Tile.svelte'
  import { gibs } from './format.js'
  import { tr } from './i18n.js'

  let { me = null, sandboxes = null, link = false } = $props()
  const boxes = $derived(sandboxes?.items.filter((b) => b.status !== 'stopping') ?? [])
  const awake = $derived(boxes.filter((b) => b.status !== 'sleeping')) // yang tidur hanya memakai disk
  const sum = (k) => awake.reduce((n, b) => n + b[k], 0)
  // Jumlah semua akun. Satu akun tanpa batas berarti totalnya juga tanpa batas (max 0).
  const total = (used, max) => ({ used: Math.round(me.installations.reduce((n, t) => n + t[used], 0)), max: me.installations.every((t) => t[max]) ? me.installations.reduce((n, t) => n + t[max], 0) : 0 })
  const jobs = $derived(me?.installations.length ? [[tr('VM bersamaan'), total('active_vms', 'max_parallel')], [tr('Job hari ini'), total('jobs_today', 'max_jobs')], [tr('Menit VM hari ini'), total('minutes_today', 'max_minutes')]] : [])
</script>

{#if sandboxes?.enabled || jobs.length}
  <div class="tiles">
    {#if sandboxes?.enabled}
      <Tile label="Sandbox" value={boxes.length} of={tr('dari {max}', { max: sandboxes.per_user })} part={boxes.length / sandboxes.per_user} href={link ? '#/sandboxes' : null}
        note={awake.length ? tr('{n} vCPU, {n2} RAM', { n: sum('vcpu'), n2: gibs(sum('memory_mib')) }) : tr('Belum ada yang menyala')} />
    {/if}
    {#each jobs as [label, t] (label)}<Tile {label} value={t.used} of={t.max ? tr('dari {max}', { max: t.max }) : ''} part={t.max ? t.used / t.max : null} note={t.max ? '' : tr('Tanpa batas')} />{/each}
  </div>
{/if}
