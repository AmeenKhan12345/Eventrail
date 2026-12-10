import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'

import { apiGet } from '../api/client'
import type { DeliverySeries, StatsSummary, StatsWindow } from '../api/types'
import { DeliveryChart, DeliveryChartSkeleton } from './overview/DeliveryChart'
import { FailureKindsPanel, FailureKindsPanelSkeleton } from './overview/FailureKindsPanel'
import { RefreshControls } from './overview/RefreshControls'
import { SummaryCards, SummaryCardsSkeleton } from './overview/SummaryCards'
import { WindowSelector } from './overview/WindowSelector'
import { parseStatsWindow } from './overview/window'

const REFETCH_MS = 30_000

export function overviewSummaryKey(window: StatsWindow) {
  return ['stats', 'summary', window] as const
}

export function overviewDeliveriesKey(window: StatsWindow) {
  return ['stats', 'deliveries', window] as const
}

function fetchSummary(window: StatsWindow): Promise<StatsSummary> {
  return apiGet<StatsSummary>(`/v1/stats/summary?window=${encodeURIComponent(window)}`)
}

function fetchDeliveries(window: StatsWindow): Promise<DeliverySeries> {
  return apiGet<DeliverySeries>(
    `/v1/stats/deliveries?window=${encodeURIComponent(window)}`,
  )
}

export function OverviewPage() {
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

  const summaryQuery = useQuery({
    queryKey: overviewSummaryKey(window),
    queryFn: () => fetchSummary(window),
    placeholderData: keepPreviousData,
    refetchInterval: REFETCH_MS,
    refetchIntervalInBackground: false,
  })

  const deliveriesQuery = useQuery({
    queryKey: overviewDeliveriesKey(window),
    queryFn: () => fetchDeliveries(window),
    placeholderData: keepPreviousData,
    refetchInterval: REFETCH_MS,
    refetchIntervalInBackground: false,
  })

  const isFirstLoad =
    (summaryQuery.isPending && !summaryQuery.data) ||
    (deliveriesQuery.isPending && !deliveriesQuery.data)

  const isError =
    (summaryQuery.isError && !summaryQuery.data) ||
    (deliveriesQuery.isError && !deliveriesQuery.data)

  const errorMessage = useMemo(() => {
    const err = summaryQuery.error ?? deliveriesQuery.error
    if (err instanceof Error) {
      return err.message
    }
    return 'Failed to load overview stats'
  }, [summaryQuery.error, deliveriesQuery.error])

  const isFetching = summaryQuery.isFetching || deliveriesQuery.isFetching
  const updatedStamps = [summaryQuery.dataUpdatedAt, deliveriesQuery.dataUpdatedAt].filter(
    (t) => t > 0,
  )
  const resolvedUpdatedAt =
    updatedStamps.length > 0 ? Math.min(...updatedStamps) : 0

  const refresh = useCallback(() => {
    void summaryQuery.refetch()
    void deliveriesQuery.refetch()
  }, [summaryQuery, deliveriesQuery])

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-stone-900">Overview</h1>
          <p className="mt-1 text-sm text-stone-600">
            Delivery health for the selected window.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <WindowSelector value={window} onChange={setWindow} />
          {!isFirstLoad && !isError ? (
            <RefreshControls
              dataUpdatedAt={resolvedUpdatedAt}
              isFetching={isFetching}
              onRefresh={refresh}
            />
          ) : null}
        </div>
      </div>

      {isFirstLoad ? (
        <div className="space-y-6">
          <SummaryCardsSkeleton />
          <div className="grid gap-4 lg:grid-cols-3">
            <div className="lg:col-span-2">
              <DeliveryChartSkeleton />
            </div>
            <FailureKindsPanelSkeleton />
          </div>
        </div>
      ) : null}

      {isError ? (
        <div
          role="alert"
          className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center"
        >
          <p className="text-sm text-red-800">{errorMessage}</p>
          <button
            type="button"
            onClick={refresh}
            className="mt-3 rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-900 hover:bg-red-50"
          >
            Retry
          </button>
        </div>
      ) : null}

      {!isFirstLoad && !isError && summaryQuery.data && deliveriesQuery.data ? (
        <>
          <SummaryCards summary={summaryQuery.data} />
          <div className="grid gap-4 lg:grid-cols-3">
            <div className="lg:col-span-2">
              <DeliveryChart series={deliveriesQuery.data} />
            </div>
            <FailureKindsPanel series={deliveriesQuery.data} />
          </div>
        </>
      ) : null}
    </div>
  )
}
