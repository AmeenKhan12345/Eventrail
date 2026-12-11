import { useQuery } from '@tanstack/react-query'
import { useCallback } from 'react'

import { apiGet } from '../../api/client'
import type { QueueStats } from '../../api/types'
import { formatCount } from '../overview/format'
import {
  formatOldestDueAge,
  oldestDueLevel,
  oldestDueLevelClass,
} from './queueAge'

const REFETCH_MS = 10_000

export const OPERATOR_QUEUE_KEY = ['operator', 'queue'] as const

function fetchQueue(): Promise<QueueStats> {
  return apiGet<QueueStats>('/v1/operator/stats/queue')
}

export function QueueHealthPage() {
  const query = useQuery({
    queryKey: OPERATOR_QUEUE_KEY,
    queryFn: fetchQueue,
    refetchInterval: REFETCH_MS,
    refetchIntervalInBackground: false,
  })

  const refresh = useCallback(() => {
    void query.refetch()
  }, [query])

  const isFirstLoad = query.isPending && !query.data
  const isError = query.isError && !query.data

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-stone-900">Queue Health</h1>
          <p className="mt-1 text-sm text-stone-600">
            Cross-tenant delivery queue. Refreshes every 10 seconds while this tab
            is visible.
          </p>
        </div>
        {!isFirstLoad && !isError ? (
          <button
            type="button"
            onClick={refresh}
            disabled={query.isFetching}
            className="rounded border border-stone-300 bg-white px-3 py-1.5 text-sm text-stone-800 hover:bg-stone-50 disabled:opacity-50"
          >
            {query.isFetching ? 'Refreshing…' : 'Refresh'}
          </button>
        ) : null}
      </div>

      {isFirstLoad ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3" aria-hidden>
          {Array.from({ length: 6 }).map((_, i) => (
            <div
              key={i}
              className="h-[72px] animate-pulse rounded border border-stone-200 bg-stone-100"
            />
          ))}
        </div>
      ) : null}

      {isError ? (
        <div
          role="alert"
          className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center"
        >
          <p className="text-sm text-red-800">
            {query.error instanceof Error
              ? query.error.message
              : 'Failed to load queue stats'}
          </p>
          <button
            type="button"
            onClick={refresh}
            className="mt-3 rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-900 hover:bg-red-50"
          >
            Retry
          </button>
        </div>
      ) : null}

      {query.data ? <QueueBody stats={query.data} /> : null}
    </div>
  )
}

function QueueBody({ stats }: { stats: QueueStats }) {
  const level = oldestDueLevel(stats.oldest_due_age_seconds)
  const ageLabel = formatOldestDueAge(stats.oldest_due_age_seconds)

  const cards = [
    { label: 'Due now', value: formatCount(stats.pending_due) },
    { label: 'In flight', value: formatCount(stats.in_flight) },
    { label: 'Scheduled', value: formatCount(stats.pending_scheduled) },
    { label: 'Failed (24h)', value: formatCount(stats.failed_last_24h) },
    { label: 'Attempts (5m)', value: formatCount(stats.attempts_last_5m) },
  ]

  return (
    <>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {cards.map((card) => (
          <div
            key={card.label}
            className="rounded border border-stone-200 bg-white px-3 py-3"
          >
            <div className="text-xs font-medium uppercase tracking-wide text-stone-500">
              {card.label}
            </div>
            <div className="mt-1 text-2xl font-semibold tabular-nums text-stone-900">
              {card.value}
            </div>
          </div>
        ))}
        <div
          className={[
            'rounded border px-3 py-3',
            oldestDueLevelClass(level),
          ].join(' ')}
          data-testid="oldest-due-indicator"
          data-level={level}
        >
          <div className="text-xs font-medium uppercase tracking-wide opacity-80">
            Oldest due age
          </div>
          <div className="mt-1 text-2xl font-semibold tabular-nums">{ageLabel}</div>
        </div>
      </div>

      <section>
        <h2 className="text-sm font-semibold text-stone-900">
          Top tenants by due backlog
        </h2>
        {stats.top_tenants_by_due.length === 0 ? (
          <p className="mt-2 text-sm text-stone-500">No due backlog.</p>
        ) : (
          <div className="mt-3 overflow-x-auto rounded border border-stone-200 bg-white">
            <table className="min-w-full text-left text-sm">
              <thead className="border-b border-stone-200 bg-stone-50 text-xs uppercase tracking-wide text-stone-500">
                <tr>
                  <th className="px-3 py-2 font-medium">Tenant ID</th>
                  <th className="px-3 py-2 font-medium">Due count</th>
                </tr>
              </thead>
              <tbody>
                {stats.top_tenants_by_due.map((row) => (
                  <tr key={row.tenant_id} className="border-b border-stone-100">
                    <td className="px-3 py-2 font-mono text-xs text-stone-800">
                      {row.tenant_id}
                    </td>
                    <td className="px-3 py-2 tabular-nums text-stone-900">
                      {formatCount(row.due_count)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  )
}
