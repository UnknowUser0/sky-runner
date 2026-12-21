<script>
  import { get, api } from '../lib/api.js'
  import Header from '../lib/Header.svelte'
  import Toolbar from '../lib/Toolbar.svelte'
  import Search from '../lib/Search.svelte'
  import Modal from '../lib/Modal.svelte'

  let tenants = $state([])
  let q = $state('')
  let err = $state('')
  let edit = $state(null)
  let formErr = $state('')

  async function load() {
    try {
      tenants = await get('/tenants')
      err = ''
    } catch (e) {
      err = e.message
    }
  }
  $effect(() => {
    load()
  })
  const shown = $derived(tenants.filter((t) => t.login.toLowerCase().includes(q.toLowerCase())))

  function open(t) {
    formErr = ''
    edit = { ...t }
  }
  async function save(e) {
    e.preventDefault()
    formErr = ''
    try {
      await api('PATCH', '/tenants/' + edit.installation_id, {
        max_parallel: +edit.max_parallel, max_jobs_per_day: +edit.max_jobs, max_minutes_per_day: +edit.max_minutes,
        max_job_timeout: +edit.max_timeout, allow_fork_jobs: !!edit.allow_fork_jobs, suspended: !!edit.suspended,
      })
      edit = null
      await load()
    } catch (x) {
      formErr = x.message
    }
  }
  const pct = (a, b) => Math.min(100, b ? Math.round((a * 100) / b) : 0)
</script>

<Header title="Tenants"><Search bind:value={q} placeholder="Cari tenant…" /></Header>
{#if err}<p class="error" role="alert">{err}</p>{/if}
<Toolbar count={shown.length} noun="Tenants" />
{#if shown.length === 0}
  <div class="card empty">Belum ada tenant. Tenant muncul otomatis saat sebuah akun memasang GitHub App dan menjalankan job pertama.</div>
{:else}
  <div class="grid">
    {#each shown as t (t.installation_id)}
      <article class="card">
        <header>
          <h3>{t.login} <span class="muted">· {t.type}</span></h3>
          {#if t.suspended}<span class="badge bad">ditangguhkan</span>{/if}
        </header>
        <div class="bars">
          {#each [['VM paralel', t.active_vms, t.max_parallel, ''], ['Job hari ini', t.jobs_today, t.max_jobs, ''], ['Menit hari ini', Math.round(t.minutes_today), t.max_minutes, '']] as [label, used, max]}
            <div>
              <div class="row"><span class="muted">{label}</span><span>{used}/{max}</span></div>
              <div class="bar"><span style:width={pct(used, max) + '%'}></span></div>
            </div>
          {/each}
        </div>
        <button class="btn small" onclick={() => open(t)}>Ubah kuota</button>
      </article>
    {/each}
  </div>
{/if}

{#if edit}
  <Modal title="Kuota {edit.login}" onclose={() => (edit = null)}>
    <form onsubmit={save} class="form">
      <label class="field">VM paralel maksimum<input class="input" type="number" min="1" bind:value={edit.max_parallel} required /></label>
      <label class="field">Job per hari<input class="input" type="number" min="1" bind:value={edit.max_jobs} required /></label>
      <label class="field">Menit per hari<input class="input" type="number" min="1" bind:value={edit.max_minutes} required /></label>
      <label class="field">Batas waktu job (menit)<input class="input" type="number" min="1" bind:value={edit.max_timeout} required /></label>
      <label class="check"><input type="checkbox" bind:checked={edit.allow_fork_jobs} /> Izinkan job dari fork (berisiko untuk repo publik)</label>
      <label class="check"><input type="checkbox" bind:checked={edit.suspended} /> Tangguhkan tenant (tidak ada job baru)</label>
      {#if formErr}<p class="error" role="alert">{formErr}</p>{/if}
      <button class="btn primary">Simpan</button>
    </form>
  </Modal>
{/if}

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 14px; }
  article { padding: 14px; display: grid; gap: 14px; align-content: start; }
  header { display: flex; justify-content: space-between; align-items: center; }
  h3 { font-size: 14px; font-weight: 600; }
  .bars { display: grid; gap: 10px; font-size: 13px; }
  .row { display: flex; justify-content: space-between; margin-bottom: 4px; }
  .bar { height: 4px; border-radius: 2px; background: var(--surface-2); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--primary); }
  .form { display: grid; gap: 12px; }
  .check { display: flex; gap: 8px; align-items: center; font-size: 14px; }
  .btn.small { justify-self: start; }
</style>
