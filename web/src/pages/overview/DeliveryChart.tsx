import {
  Bar,
  CartesianGrid,
  ComposedChart,
  Legend,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

import type { DeliverySeries } from '../../api/types'
import { formatBucketLabel, formatLatencyMs, totalAttempts } from './format'

type DeliveryChartProps = {
  series: DeliverySeries
}

type ChartRow = {
  label: string
  attempts: number
  successes: number
  p95: number
}

function ChartTooltip({
  active,
  payload,
  label,
}: {
  active?: boolean
  payload?: Array<{ name?: string; value?: number; color?: string }>
  label?: string
}) {
  if (!active || !payload?.length) {
    return null
  }
  return (
    <div className="rounded border border-stone-200 bg-white px-3 py-2 text-sm shadow-sm">
      <div className="mb-1 font-medium text-stone-900">{label}</div>
      <ul className="space-y-0.5 text-stone-700">
        {payload.map((entry) => {
          const name = entry.name ?? ''
          const value = entry.value ?? 0
          const display =
            name === 'p95 latency' ? formatLatencyMs(value) : value.toLocaleString()
          return (
            <li key={name} className="flex items-center gap-2">
              <span
                className="inline-block h-2 w-2 rounded-full"
                style={{ background: entry.color }}
              />
              <span>
                {name}: {display}
              </span>
            </li>
          )
        })}
      </ul>
    </div>
  )
}

export function DeliveryChart({ series }: DeliveryChartProps) {
  if (totalAttempts(series.buckets) === 0) {
    return (
      <div className="flex h-72 items-center justify-center rounded border border-dashed border-stone-300 bg-white text-sm text-stone-500">
        No delivery attempts in this window.
      </div>
    )
  }

  const data: ChartRow[] = series.buckets.map((b) => ({
    label: formatBucketLabel(b.bucket, series.bucket),
    attempts: b.attempts,
    successes: b.successes,
    p95: b.p95_latency_ms,
  }))

  return (
    <div className="h-72 rounded border border-stone-200 bg-white p-3">
      <ResponsiveContainer width="100%" height="100%">
        <ComposedChart data={data} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="#e7e5e4" />
          <XAxis
            dataKey="label"
            tick={{ fontSize: 11, fill: '#78716c' }}
            interval="preserveStartEnd"
            minTickGap={24}
          />
          <YAxis
            yAxisId="count"
            allowDecimals={false}
            tick={{ fontSize: 11, fill: '#78716c' }}
            width={40}
          />
          <YAxis
            yAxisId="latency"
            orientation="right"
            tick={{ fontSize: 11, fill: '#78716c' }}
            width={48}
            tickFormatter={(v: number) => (v >= 1000 ? `${(v / 1000).toFixed(1)}s` : `${v}`)}
          />
          <Tooltip content={<ChartTooltip />} />
          <Legend wrapperStyle={{ fontSize: 12 }} />
          <Bar
            yAxisId="count"
            dataKey="attempts"
            name="attempts"
            fill="#a8a29e"
            radius={[2, 2, 0, 0]}
            maxBarSize={28}
          />
          <Bar
            yAxisId="count"
            dataKey="successes"
            name="successes"
            fill="#44403c"
            radius={[2, 2, 0, 0]}
            maxBarSize={28}
          />
          <Line
            yAxisId="latency"
            type="monotone"
            dataKey="p95"
            name="p95 latency"
            stroke="#b45309"
            strokeWidth={2}
            dot={false}
          />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  )
}

export function DeliveryChartSkeleton() {
  return (
    <div
      className="h-72 animate-pulse rounded border border-stone-200 bg-stone-100"
      aria-hidden
    />
  )
}
