<script>
  // Satu host sebagai lanskap kecil: langit = keadaannya, tinggi bukit = beban vCPU.
  import { ago } from './format.js'
  import { slide } from './motion.js'
  import { hostWeather } from './weather.js'
  import Weather from './Weather.svelte'
  let { h } = $props()
  const w = $derived(hostWeather(h))
  const load = $derived(h.vcpu && h.status !== 'unhealthy' ? Math.min(1, h.used_vcpu / h.vcpu) : 0)
</script>

<a class="sky {w.kind}" href={'#/hosts/' + h.id}>
  <span class="top"><Weather kind={w.kind} width={62} onsky /><b>{h.name}</b><span>{w.text}</span></span>
  <span class="hill" use:slide={{ height: 44 + load * 46 + 'px' }}>
    <svg aria-hidden="true" viewBox="0 0 300 24" preserveAspectRatio="none"><path d="M0 14C50 -4 95 4 150 12S250 24 300 6V24H0z" /></svg>
    <span class="cap">{h.status === 'unhealthy' ? 'Kabar ' + ago(h.last_heartbeat) : `${h.used_vcpu} dari ${h.vcpu} vCPU, ${h.active_vms} VM`}</span>
  </span>
</a>

<style>
  a { position: relative; display: block; height: 240px; overflow: hidden; border-radius: 24px; text-decoration: none; }
  .top { display: grid; justify-items: start; padding: 14px 18px 0; }
  b { max-width: 100%; margin-top: 4px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 20px; line-height: 1.25; font-weight: 700; }
  a:hover b { text-decoration: underline; }
  a:focus-visible { outline-color: var(--ink); }
  .hill { position: absolute; left: 0; right: 0; bottom: 0; background: var(--h2); }
  svg { display: block; }
  .hill > svg { position: absolute; bottom: calc(100% - 1px); width: 100%; height: 22px; }
  path { fill: var(--h2); }
  .cap { position: absolute; left: 18px; right: 12px; bottom: 12px; color: #fff; font-weight: 600; font-size: 16px; }
</style>
