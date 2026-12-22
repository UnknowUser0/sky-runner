// Grafik dengan recharts. React hanya hidup di dalam pulau grafik ini; seluruh UI lain Svelte.
import { createRoot } from 'react-dom/client'
import { Bar, BarChart, CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

const css = (v) => `var(${v})`
const axis = { stroke: css('--soft'), fontSize: 14, tickLine: false, axisLine: { stroke: css('--line') } }
const tip = {
  contentStyle: { background: css('--bg'), border: '2px solid var(--edge)', borderRadius: 14, fontSize: 15, color: css('--ink') },
  labelStyle: { color: css('--ink'), fontWeight: 600 },
  itemStyle: { color: css('--ink') },
  cursor: { fill: 'color-mix(in srgb, var(--ink) 8%, transparent)' },
}
const legend = { wrapperStyle: { fontSize: 15, color: 'var(--soft)' }, iconType: 'circle', iconSize: 10 }

// Warna berpasangan dengan bentuk/label: tidak hanya bergantung pada warna.
const JOB_SERIES = [
  ['succeeded', 'Berhasil', css('--run')],
  ['failed', 'Gagal', css('--bad')],
  ['rejected', 'Ditolak', css('--storm')],
  ['other', 'Antre / berjalan', css('--sun')],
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
      <BarChart data={data} margin={{ top: 8, right: 8, left: -14, bottom: 0 }}>
        <CartesianGrid stroke={css('--line')} vertical={false} />
        <XAxis dataKey="t" tickFormatter={fmtTick(step)} {...axis} minTickGap={36} />
        <YAxis allowDecimals={false} {...axis} />
        <Tooltip {...tip} labelFormatter={fmtLabel(step)} />
        <Legend {...legend} />
        {JOB_SERIES.map(([k, name, c]) => <Bar key={k} dataKey={k} name={name} stackId="j" fill={c} isAnimationActive={false} />)}
      </BarChart>
    </ResponsiveContainer>
  )
}

function Boot({ data, step }) {
  return (
    <ResponsiveContainer width="100%" height="100%">
      <LineChart data={data} margin={{ top: 8, right: 8, left: 4, bottom: 0 }}>
        <CartesianGrid stroke={css('--line')} vertical={false} />
        <XAxis dataKey="t" tickFormatter={fmtTick(step)} {...axis} minTickGap={36} />
        <YAxis tickFormatter={(v) => v.toLocaleString('id-ID', { maximumFractionDigits: 1 }) + ' dtk'} {...axis} />
        <Tooltip {...tip} labelFormatter={fmtLabel(step)} formatter={(v) => [Number(v).toLocaleString('id-ID', { maximumFractionDigits: 1 }) + ' dtk', 'Boot rata-rata']} />
        <Line type="monotone" dataKey="boot_sec" name="Boot rata-rata" stroke={css('--run')} strokeWidth={4} strokeLinecap="round" dot={false} isAnimationActive={false} />
      </LineChart>
    </ResponsiveContainer>
  )
}

const kinds = { jobs: Jobs, boot: Boot }

export function mount(el, kind, props) {
  const root = createRoot(el)
  const C = kinds[kind]
  root.render(<C {...props} />)
  return { update: (p) => root.render(<C {...p} />), destroy: () => root.unmount() }
}
