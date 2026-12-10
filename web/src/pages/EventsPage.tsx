import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'

import { apiGet } from '../api/client'
import type { EventListResponse } from '../api/types'
import { formatAbsolute, shortId } from './deliveries/format'
import { SendTestEventDialog } from './events/SendTestEventDialog'

function buildEventsPath(filters: { type: string; cursor?: string }): string {
  const params = new URLSearchParams()
  params.set('limit', '20')
  if (filters.type) {
    params.set('type', filters.type)
  }
  if (filters.cursor) {
    params.set('cursor', filters.cursor)
  }
  return `/v1/events?${params.toString()}`
}

export function EventsPage() {
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const [sendOpen, setSendOpen] = useState(false)

  const typeFilter = searchParams.get('type') ?? ''
  const filters = useMemo(() => ({ type: typeFilter }), [typeFilter])
  const listQueryKey = useMemo(() => ['events', 'list', filters] as const, [filters])

  const setType = useCallback(
    (value: string) => {
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          if (value) {
            next.set('type', value)
          } else {
            next.delete('type')
          }
          return next
        },
        { replace: true },
      )
    },
    [setSearchParams],
  )

  const listQuery = useInfiniteQuery({
    queryKey: listQueryKey,
    queryFn: ({ pageParam }) =>
      apiGet<EventListResponse>(
        buildEventsPath({ ...filters, cursor: pageParam || undefined }),
      ),
    initialPageParam: '',
    getNextPageParam: (last) => last.next_cursor || undefined,
  })

  const rows = listQuery.data?.pages.flatMap((p) => p.data) ?? []
  const isFirstLoad = listQuery.isPending && !listQuery.data
  const isError = listQuery.isError && !listQuery.data

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-stone-900">Events</h1>
          <p className="mt-1 text-sm text-stone-600">
            Ingested webhook events for this tenant.
          </p>
        </div>
        <button
          type="button"
          onClick={() => setSendOpen(true)}
          className="rounded bg-stone-900 px-3 py-2 text-sm font-medium text-white hover:bg-stone-800"
        >
          Send test event
        </button>
      </div>

      <label className="flex max-w-sm flex-col gap-1 text-sm">
        <span className="font-medium text-stone-700">Type filter</span>
        <input
          type="text"
          value={typeFilter}
          onChange={(e) => setType(e.target.value.trim())}
          placeholder="order.created"
          className="rounded border border-stone-300 bg-white px-2 py-1.5 font-mono text-sm text-stone-900"
        />
      </label>

      {isFirstLoad ? (
        <div className="h-40 animate-pulse rounded border border-stone-200 bg-stone-100" />
      ) : null}

      {isError ? (
        <div role="alert" className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center">
          <p className="text-sm text-red-800">
            {listQuery.error instanceof Error
              ? listQuery.error.message
              : 'Failed to load events'}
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
          No events yet.
        </div>
      ) : null}

      {!isFirstLoad && !isError && rows.length > 0 ? (
        <>
          <div className="overflow-x-auto rounded border border-stone-200 bg-white">
            <table className="min-w-full text-left text-sm">
              <thead className="border-b border-stone-200 bg-stone-50 text-xs uppercase tracking-wide text-stone-500">
                <tr>
                  <th className="px-3 py-2 font-medium">ID</th>
                  <th className="px-3 py-2 font-medium">Type</th>
                  <th className="px-3 py-2 font-medium">Created</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-stone-100">
                    <td className="px-3 py-2">
                      <Link
                        to={`/events/${row.id}`}
                        className="font-mono text-xs text-stone-900 underline-offset-2 hover:underline"
                      >
                        {shortId(row.id)}
                      </Link>
                    </td>
                    <td className="px-3 py-2 font-mono text-xs text-stone-800">
                      {row.type}
                    </td>
                    <td className="px-3 py-2 text-stone-700">
                      {formatAbsolute(row.created_at)}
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

      <SendTestEventDialog
        open={sendOpen}
        onClose={() => setSendOpen(false)}
        onCreated={() => {
          void queryClient.invalidateQueries({ queryKey: ['events'] })
        }}
      />
    </div>
  )
}
