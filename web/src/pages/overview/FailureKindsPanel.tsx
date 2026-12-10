import type { DeliverySeries } from '../../api/types'
import { aggregateFailureKinds, formatCount } from './format'

type FailureKindsPanelProps = {
  series: DeliverySeries
}

export function FailureKindsPanel({ series }: FailureKindsPanelProps) {
  const kinds = aggregateFailureKinds(series.buckets)

  return (
    <div className="rounded border border-stone-200 bg-white p-4">
      <h2 className="text-sm font-semibold text-stone-900">Failure kinds</h2>
      {kinds.length === 0 ? (
        <p className="mt-3 text-sm text-stone-500">No failures in this window.</p>
      ) : (
        <ul className="mt-3 divide-y divide-stone-100">
          {kinds.map((row) => (
            <li
              key={row.kind}
              className="flex items-center justify-between gap-3 py-1.5 text-sm"
            >
              <span className="truncate font-mono text-stone-800">{row.kind}</span>
              <span className="tabular-nums text-stone-600">{formatCount(row.count)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

export function FailureKindsPanelSkeleton() {
  return (
    <div
      className="h-40 animate-pulse rounded border border-stone-200 bg-stone-100"
      aria-hidden
    />
  )
}
