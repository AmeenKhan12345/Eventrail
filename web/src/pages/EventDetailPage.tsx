import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'

import { apiGet } from '../api/client'
import type { EventDetail } from '../api/types'
import { StatusBadge } from './deliveries/StatusBadge'
import { formatAbsolute, shortId } from './deliveries/format'

function prettyPayload(data: unknown): string {
  try {
    return JSON.stringify(data, null, 2)
  } catch {
    return String(data)
  }
}

export function EventDetailPage() {
  const { eventId = '' } = useParams<{ eventId: string }>()

  const detailQuery = useQuery({
    queryKey: ['events', 'detail', eventId],
    queryFn: () => apiGet<EventDetail>(`/v1/events/${eventId}`),
    enabled: Boolean(eventId),
  })

  const detail = detailQuery.data

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="text-sm text-stone-500">
            <Link to="/events" className="underline-offset-2 hover:underline">
              Events
            </Link>
          </p>
          <h1 className="mt-1 text-2xl font-semibold text-stone-900">
            Event {shortId(eventId)}
          </h1>
        </div>
      </div>

      {detailQuery.isPending && !detail ? (
        <div className="h-40 animate-pulse rounded border border-stone-200 bg-stone-100" />
      ) : null}

      {detailQuery.isError && !detail ? (
        <div role="alert" className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center">
          <p className="text-sm text-red-800">
            {detailQuery.error instanceof Error
              ? detailQuery.error.message
              : 'Failed to load event'}
          </p>
          <button
            type="button"
            onClick={() => void detailQuery.refetch()}
            className="mt-3 rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-900 hover:bg-red-50"
          >
            Retry
          </button>
        </div>
      ) : null}

      {detail ? (
        <>
          <dl className="grid gap-3 rounded border border-stone-200 bg-white p-4 text-sm sm:grid-cols-2">
            <div>
              <dt className="text-xs uppercase tracking-wide text-stone-500">Type</dt>
              <dd className="mt-1 font-mono text-stone-900">{detail.type}</dd>
            </div>
            <div>
              <dt className="text-xs uppercase tracking-wide text-stone-500">Created</dt>
              <dd className="mt-1 text-stone-900">{formatAbsolute(detail.created_at)}</dd>
            </div>
            <div className="sm:col-span-2">
              <dt className="text-xs uppercase tracking-wide text-stone-500">ID</dt>
              <dd className="mt-1 break-all font-mono text-xs text-stone-800">{detail.id}</dd>
            </div>
          </dl>

          <section>
            <h2 className="text-sm font-semibold text-stone-900">Payload</h2>
            <pre className="mt-2 max-h-[28rem] overflow-auto whitespace-pre-wrap break-all rounded border border-stone-200 bg-white p-3 font-mono text-xs text-stone-800">
              {prettyPayload(detail.data)}
            </pre>
          </section>

          <section>
            <h2 className="text-sm font-semibold text-stone-900">Deliveries</h2>
            {detail.deliveries.length === 0 ? (
              <p className="mt-2 text-sm text-stone-500">No deliveries for this event.</p>
            ) : (
              <div className="mt-2 overflow-x-auto rounded border border-stone-200 bg-white">
                <table className="min-w-full text-left text-sm">
                  <thead className="border-b border-stone-200 bg-stone-50 text-xs uppercase tracking-wide text-stone-500">
                    <tr>
                      <th className="px-3 py-2 font-medium">ID</th>
                      <th className="px-3 py-2 font-medium">Status</th>
                      <th className="px-3 py-2 font-medium">Attempts</th>
                      <th className="px-3 py-2 font-medium">Completed</th>
                    </tr>
                  </thead>
                  <tbody>
                    {detail.deliveries.map((d) => (
                      <tr key={d.id} className="border-b border-stone-100">
                        <td className="px-3 py-2">
                          <Link
                            to={`/deliveries/${d.id}`}
                            className="font-mono text-xs text-stone-900 underline-offset-2 hover:underline"
                          >
                            {shortId(d.id)}
                          </Link>
                        </td>
                        <td className="px-3 py-2">
                          <StatusBadge status={d.status} />
                        </td>
                        <td className="px-3 py-2 tabular-nums">{d.attempt_count}</td>
                        <td className="px-3 py-2 text-stone-700">
                          {formatAbsolute(d.completed_at)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </>
      ) : null}
    </div>
  )
}
