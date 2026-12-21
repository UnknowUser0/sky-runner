// Grafik dengan recharts. React hanya hidup di dalam pulau grafik ini; seluruh UI lain Svelte.
import { createRoot } from 'react-dom/client'
import { Area, AreaChart, Bar, BarChart, CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

const css = (v) => `var(${v})`
const axis = { stroke: css('--soft'), fontSize: 12, tickLine: false, axisLine: { stroke: css('--rule-strong') } }
const tip = {
  contentStyle: { background: css('--sheet'), border: '1px solid var(--ink)', borderRadius: 0, fontSize: 13, color: css('--ink') },
  labelStyle: { color: css('--ink'), fontWeight: 600 },
  itemStyle: { color: css('--ink') },
  cursor: { fill: 'color-mix(in srgb, var(--ink) 8%, transparent)' },
}
const legend = { wrapperStyle: { fontSize: 13, color: 'var(--soft)' }, iconType: 'square', iconSize: 10 }

// Warna berpasangan dengan bentuk/label: tidak hanya bergantung pada warna.
const JOB_SERIES = [
  ['succeeded', 'Berhasil', css('--cobalt')],
  ['failed', 'Gagal', css('--red')],
  ['rejected', 'Ditolak', css('--rule-strong')],
  ['other', 'Antre / berjalan', css('--amber')],
]

function fmtTick(step) {
  return (t) => {
    const d = new Date(t)
    return step >= 86400 ? d.toLocaleDateString('id-ID', { day: 'numeric', month: 'short' })
      : step >= 21600 ? d.toLocaleString('id-ID', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
      : d.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })
  }
}
const fmtLabel = (step) => (t) => new Date(t).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: step >= 86400 ? undefined : 'short' })

function Jobs({ data, step }) {
  return (
    <ResponsiveContainer width="100%" height="100%">
      <BarChart data={data} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
        <CartesianGrid stroke={css('--rule')} vertical={false} />
        <XAxis dataKey="t" tickFormatter={fmtTick(step)} {...axis} minTickGap={36} />
        <YAxis allowDecimals={false} {...axis} />
        <Tooltip {...tip} labelFormatter={fmtLabel(step)} />
        <Legend {...legend} />
        {JOB_SERIES.map(([k, name, c]) => <Bar key={k} dataKey={k} name={name} stackId="j" fill={c} isAnimationActive={false} />)}
      </BarChart>
    </ResponsiveContainer>
  )
}

function Fleet({ data, step }) {
  return (
    <ResponsiveContainer width="100%" height="100%">
      <AreaChart data={data} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
        <CartesianGrid stroke={css('--rule')} vertical={false} />
        <XAxis dataKey="t" tickFormatter={fmtTick(step)} {...axis} minTickGap={36} />
        <YAxis allowDecimals={false} {...axis} />
        <Tooltip {...tip} labelFormatter={fmtLabel(step)} />
        <Legend {...legend} />
        <Area type="stepAfter" dataKey="vcpu" name="vCPU terpakai" stroke={css('--cobalt')} fill={css('--cobalt')} fillOpacity={0.16} strokeWidth={2} isAnimationActive={false} />
        <Area type="stepAfter" dataKey="vms" name="VM aktif" stroke={css('--amber')} fill="none" strokeWidth={2} strokeDasharray="5 3" isAnimationActive={false} />
      </AreaChart>
    </ResponsiveContainer>
  )
}

function Boot({ data, step }) {
  return (
    <ResponsiveContainer width="100%" height="100%">
      <LineChart data={data} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
        <CartesianGrid stroke={css('--rule')} vertical={false} />
        <XAxis dataKey="t" tickFormatter={fmtTick(step)} {...axis} minTickGap={36} />
        <YAxis unit=" dtk" {...axis} />
        <Tooltip {...tip} labelFormatter={fmtLabel(step)} formatter={(v) => [Number(v).toFixed(1) + ' dtk', 'Boot rata-rata']} />
        <Line type="monotone" dataKey="boot_sec" name="Boot rata-rata" stroke={css('--cobalt')} strokeWidth={2} dot={false} isAnimationActive={false} />
      </LineChart>
    </ResponsiveContainer>
  )
}

// Peringkat horizontal: data [{name, value, failed}]
function Rank({ data, unit }) {
  return (
    <ResponsiveContainer width="100%" height="100%">
      <BarChart data={data} layout="vertical" margin={{ top: 4, right: 16, left: 0, bottom: 0 }}>
        <CartesianGrid stroke={css('--rule')} horizontal={false} />
        <XAxis type="number" allowDecimals={false} {...axis} />
        <YAxis type="category" dataKey="name" width={130} {...axis} />
        <Tooltip {...tip} formatter={(v) => [v + (unit ? ' ' + unit : ''), 'Total']} />
        <Bar dataKey="value" name="Total" fill={css('--cobalt')} isAnimationActive={false} />
      </BarChart>
    </ResponsiveContainer>
  )
}

const kinds = { jobs: Jobs, fleet: Fleet, boot: Boot, rank: Rank }

export function mount(el, kind, props) {
  const root = createRoot(el)
  const C = kinds[kind]
  root.render(<C {...props} />)
  return { update: (p) => root.render(<C {...p} />), destroy: () => root.unmount() }
}
