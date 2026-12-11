import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useCallback } from 'react'
import { useSearchParams } from 'react-router-dom'

import { apiGet } from '../../api/client'
import type { OperatorSummary, StatsWindow } from '../../api/types'
import { formatCount, formatSuccessRate } from '../overview/format'
import { WindowSelector } from '../overview/WindowSelector'
import { parseStatsWindow } from '../overview/window'

export function operatorSummaryKey(window: StatsWindow) {
  return ['operator', 'summary', window] as const
}

function fetchSummary(window: StatsWindow): Promise<OperatorSummary> {
  return apiGet<OperatorSummary>(
    `/v1/operator/stats/summary?window=${encodeURIComponent(window)}`,
  )
}

export function PlatformSummaryPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const window = parseStatsWindow(searchParams.get('window'))

  const setWindow = useCallback(
    (next: StatsWindow) => {
      setSearchParams(
        (prev) => {
          const params = new URLSearchParams(prev)
          params.set('window', next)
          return params
        },
        { replace: true },
      )
    },
    [setSearchParams],
  )

  const query = useQuery({
    queryKey: operatorSummaryKey(window),
    queryFn: () => fetchSummary(window),
    placeholderData: keepPreviousData,
  })

  const refresh = useCallback(() => {
    void query.refetch()
  }, [query])

  const isFirstLoad = query.isPending && !query.data
  const isError = query.isError && !query.data
  const summary = query.data

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-stone-900">
            Platform Summary
          </h1>
          <p className="mt-1 text-sm text-stone-600">
            Cross-tenant volume for the selected window.
          </p>
        </div>
        <WindowSelector value={window} onChange={setWindow} />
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
              : 'Failed to load platform summary'}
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

      {summary ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {[
            { label: 'Tenants', value: formatCount(summary.tenant_count) },
            { label: 'Events', value: formatCount(summary.events_received) },
            {
              label: 'Pending',
              value: formatCount(summary.deliveries_by_status.pending ?? 0),
            },
            {
              label: 'Succeeded',
              value: formatCount(summary.deliveries_by_status.succeeded ?? 0),
            },
            {
              label: 'Failed',
              value: formatCount(summary.deliveries_by_status.failed ?? 0),
            },
            {
              label: 'Cancelled',
              value: formatCount(summary.deliveries_by_status.cancelled ?? 0),
            },
            {
              label: 'Success rate',
              value: formatSuccessRate(summary.delivery_success_rate),
            },
          ].map((card) => (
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
        </div>
      ) : null}
    </div>
  )
}
