import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { useCallback, useMemo } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'

import { apiGet } from '../api/client'
import type {
  DeliveryListResponse,
  DeliveryStatus,
  EndpointListResponse,
} from '../api/types'
import { ENDPOINTS_QUERY_KEY } from './EndpointsPage'
import { DeliveryDetailPanel } from './deliveries/DeliveryDetailPanel'
import { StatusBadge } from './deliveries/StatusBadge'
import { formatAbsolute, formatRelative, shortId } from './deliveries/format'

const STATUSES: DeliveryStatus[] = ['pending', 'succeeded', 'failed', 'cancelled']

function buildDeliveriesPath(filters: {
  status: string
  endpoint_id: string
  event_id: string
  cursor?: string
}): string {
  const params = new URLSearchParams()
  params.set('limit', '20')
  if (filters.status) {
    params.set('status', filters.status)
  }
  if (filters.endpoint_id) {
    params.set('endpoint_id', filters.endpoint_id)
  }
  if (filters.event_id) {
    params.set('event_id', filters.event_id)
  }
  if (filters.cursor) {
    params.set('cursor', filters.cursor)
  }
  return `/v1/deliveries?${params.toString()}`
}

export function DeliveriesPage() {
  const navigate = useNavigate()
  const { deliveryId } = useParams<{ deliveryId?: string }>()
  const [searchParams, setSearchParams] = useSearchParams()

  const status = searchParams.get('status') ?? ''
  const endpointId = searchParams.get('endpoint_id') ?? ''
  const eventId = searchParams.get('event_id') ?? ''

  const filters = useMemo(
    () => ({ status, endpoint_id: endpointId, event_id: eventId }),
    [status, endpointId, eventId],
  )

  const listQueryKey = useMemo(
    () => ['deliveries', 'list', filters] as const,
    [filters],
  )

  const setFilter = useCallback(
    (key: 'status' | 'endpoint_id' | 'event_id', value: string) => {
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          if (value) {
            next.set(key, value)
          } else {
            next.delete(key)
          }
          return next
        },
        { replace: true },
      )
    },
    [setSearchParams],
  )

  const endpointsQuery = useQuery({
    queryKey: ENDPOINTS_QUERY_KEY,
    queryFn: () => apiGet<EndpointListResponse>('/v1/endpoints?limit=100&offset=0'),
  })

  const listQuery = useInfiniteQuery({
    queryKey: listQueryKey,
    queryFn: ({ pageParam }) =>
      apiGet<DeliveryListResponse>(
        buildDeliveriesPath({ ...filters, cursor: pageParam || undefined }),
      ),
    initialPageParam: '',
    getNextPageParam: (last) => last.next_cursor || undefined,
    // Worker updates pending rows out-of-band; poll only while the loaded
    // pages still include something in flight.
    refetchInterval: (query) => {
      const loaded = query.state.data?.pages.flatMap((p) => p.data) ?? []
      return loaded.some((row) => row.status === 'pending') ? 5_000 : false
    },
  })

  const rows = listQuery.data?.pages.flatMap((p) => p.data) ?? []
  const isFirstLoad = listQuery.isPending && !listQuery.data
  const isError = listQuery.isError && !listQuery.data

  return (
    <div className={deliveryId ? 'flex min-h-[70vh] gap-0' : undefined}>
      <div className={deliveryId ? 'min-w-0 flex-1 space-y-4 pr-2' : 'space-y-4'}>
        <div>
          <h1 className="text-2xl font-semibold text-stone-900">Deliveries</h1>
          <p className="mt-1 text-sm text-stone-600">
            Fan-out jobs for this tenant.
          </p>
        </div>

        <div className="flex flex-wrap items-end gap-3">
          <label className="flex flex-col gap-1 text-sm">
            <span className="font-medium text-stone-700">Status</span>
            <select
              value={status}
              onChange={(e) => setFilter('status', e.target.value)}
              className="rounded border border-stone-300 bg-white px-2 py-1.5 text-stone-900"
            >
              <option value="">All</option>
              {STATUSES.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </select>
          </label>

          <label className="flex min-w-[14rem] flex-col gap-1 text-sm">
            <span className="font-medium text-stone-700">Endpoint</span>
            <select
              value={endpointId}
              onChange={(e) => setFilter('endpoint_id', e.target.value)}
              className="rounded border border-stone-300 bg-white px-2 py-1.5 text-stone-900"
            >
              <option value="">All</option>
              {(endpointsQuery.data?.data ?? []).map((ep) => (
                <option key={ep.id} value={ep.id}>
                  {ep.url}
                </option>
              ))}
            </select>
          </label>

          <label className="flex min-w-[16rem] flex-col gap-1 text-sm">
            <span className="font-medium text-stone-700">Event ID</span>
            <input
              type="text"
              value={eventId}
              onChange={(e) => setFilter('event_id', e.target.value.trim())}
              placeholder="uuid"
              className="rounded border border-stone-300 bg-white px-2 py-1.5 font-mono text-sm text-stone-900"
            />
          </label>
        </div>

        {isFirstLoad ? (
          <div className="h-40 animate-pulse rounded border border-stone-200 bg-stone-100" />
        ) : null}

        {isError ? (
          <div role="alert" className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center">
            <p className="text-sm text-red-800">
              {listQuery.error instanceof Error
                ? listQuery.error.message
                : 'Failed to load deliveries'}
            </p>
            <button
              type="button"
              onClick={() => void listQuery.refetch()}
              className="mt-3 rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-900 hover:bg-red-50"
            >
              Retry
            </button>
          </div>
        ) : null}

        {!isFirstLoad && !isError && rows.length === 0 ? (
          <div className="rounded border border-dashed border-stone-300 bg-white px-6 py-12 text-center text-stone-600">
            No deliveries match these filters.
          </div>
        ) : null}

        {!isFirstLoad && !isError && rows.length > 0 ? (
          <>
            <div className="overflow-x-auto rounded border border-stone-200 bg-white">
              <table className="min-w-full text-left text-sm">
                <thead className="border-b border-stone-200 bg-stone-50 text-xs uppercase tracking-wide text-stone-500">
                  <tr>
                    <th className="px-3 py-2 font-medium">ID</th>
                    <th className="px-3 py-2 font-medium">Event type</th>
                    <th className="px-3 py-2 font-medium">Endpoint</th>
                    <th className="px-3 py-2 font-medium">Status</th>
                    <th className="px-3 py-2 font-medium">Attempts</th>
                    <th className="px-3 py-2 font-medium">Next attempt</th>
                    <th className="px-3 py-2 font-medium">Completed</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr
                      key={row.id}
                      className={[
                        'border-b border-stone-100',
                        deliveryId === row.id ? 'bg-stone-50' : '',
                      ].join(' ')}
                    >
                      <td className="px-3 py-2">
                        <Link
                          to={`/deliveries/${row.id}?${searchParams.toString()}`}
                          className="font-mono text-xs text-stone-900 underline-offset-2 hover:underline"
                        >
                          {shortId(row.id)}
                        </Link>
                      </td>
                      <td className="px-3 py-2 font-mono text-xs text-stone-800">
                        {row.event_type}
                      </td>
                      <td className="max-w-xs break-all px-3 py-2 font-mono text-xs text-stone-800">
                        {row.endpoint_url}
                      </td>
                      <td className="px-3 py-2">
                        <StatusBadge status={row.status} />
                      </td>
                      <td className="px-3 py-2 tabular-nums text-stone-800">
                        {row.attempt_count}
                      </td>
                      <td className="px-3 py-2 text-stone-700">
                        {row.status === 'pending'
                          ? formatRelative(row.next_attempt_at)
                          : '—'}
                      </td>
                      <td className="px-3 py-2 text-stone-700">
                        {formatAbsolute(row.completed_at)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {listQuery.hasNextPage ? (
              <button
                type="button"
                disabled={listQuery.isFetchingNextPage}
                onClick={() => void listQuery.fetchNextPage()}
                className="rounded border border-stone-300 bg-white px-3 py-2 text-sm text-stone-800 hover:bg-stone-50 disabled:opacity-60"
              >
                {listQuery.isFetchingNextPage ? 'Loading…' : 'Load more'}
              </button>
            ) : null}
          </>
        ) : null}
      </div>

      {deliveryId ? (
        <aside className="w-full max-w-md shrink-0 lg:w-[28rem]">
          <div className="sticky top-0 h-[min(100vh,56rem)]">
            <DeliveryDetailPanel
              deliveryId={deliveryId}
              listQueryKey={listQueryKey}
              onClose={() => {
                const qs = searchParams.toString()
                navigate(qs ? `/deliveries?${qs}` : '/deliveries')
              }}
            />
          </div>
        </aside>
      ) : null}
    </div>
  )
}
