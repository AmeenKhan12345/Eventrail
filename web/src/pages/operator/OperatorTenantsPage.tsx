import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'

import { apiGet } from '../../api/client'
import type { OperatorTenantListResponse } from '../../api/types'

const PAGE_SIZE = 20

function parseNonNegativeInt(raw: string | null, fallback: number): number {
  if (raw === null || raw === '') {
    return fallback
  }
  const n = Number.parseInt(raw, 10)
  if (!Number.isFinite(n) || n < 0) {
    return fallback
  }
  return n
}

export function operatorTenantsKey(limit: number, offset: number) {
  return ['operator', 'tenants', limit, offset] as const
}

function fetchTenants(limit: number, offset: number): Promise<OperatorTenantListResponse> {
  const params = new URLSearchParams()
  params.set('limit', String(limit))
  params.set('offset', String(offset))
  return apiGet<OperatorTenantListResponse>(`/v1/tenants?${params.toString()}`)
}

function formatCreated(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) {
    return iso
  }
  return d.toLocaleString()
}

export function OperatorTenantsPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const offset = parseNonNegativeInt(searchParams.get('offset'), 0)
  const limit = PAGE_SIZE

  const setOffset = useCallback(
    (next: number) => {
      setSearchParams(
        (prev) => {
          const params = new URLSearchParams(prev)
          if (next <= 0) {
            params.delete('offset')
          } else {
            params.set('offset', String(next))
          }
          return params
        },
        { replace: true },
      )
    },
    [setSearchParams],
  )

  const query = useQuery({
    queryKey: operatorTenantsKey(limit, offset),
    queryFn: () => fetchTenants(limit, offset),
    placeholderData: keepPreviousData,
  })

  const rows = query.data?.data ?? []
  const hasPrev = offset > 0
  const hasNext = rows.length >= limit

  const rangeLabel = useMemo(() => {
    if (rows.length === 0) {
      return offset === 0 ? 'No tenants' : `Offset ${offset}`
    }
    const start = offset + 1
    const end = offset + rows.length
    return `${start}–${end}`
  }, [offset, rows.length])

  const isFirstLoad = query.isPending && !query.data
  const isError = query.isError && !query.data

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold text-stone-900">Tenants</h1>
        <p className="mt-1 text-sm text-stone-600">
          Read-only directory of platform tenants.
        </p>
      </div>

      {isFirstLoad ? (
        <div className="h-40 animate-pulse rounded border border-stone-200 bg-stone-100" />
      ) : null}

      {isError ? (
        <div
          role="alert"
          className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center"
        >
          <p className="text-sm text-red-800">
            {query.error instanceof Error
              ? query.error.message
              : 'Failed to load tenants'}
          </p>
          <button
            type="button"
            onClick={() => void query.refetch()}
            className="mt-3 rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-900 hover:bg-red-50"
          >
            Retry
          </button>
        </div>
      ) : null}

      {query.data ? (
        <>
          <div className="overflow-x-auto rounded border border-stone-200 bg-white">
            <table className="min-w-full text-left text-sm">
              <thead className="border-b border-stone-200 bg-stone-50 text-xs uppercase tracking-wide text-stone-500">
                <tr>
                  <th className="px-3 py-2 font-medium">Name</th>
                  <th className="px-3 py-2 font-medium">ID</th>
                  <th className="px-3 py-2 font-medium">Created</th>
                </tr>
              </thead>
              <tbody>
                {rows.length === 0 ? (
                  <tr>
                    <td colSpan={3} className="px-3 py-6 text-center text-stone-500">
                      No tenants on this page.
                    </td>
                  </tr>
                ) : (
                  rows.map((row) => (
                    <tr key={row.id} className="border-b border-stone-100">
                      <td className="px-3 py-2 text-stone-900">{row.name}</td>
                      <td className="px-3 py-2 font-mono text-xs text-stone-800">
                        {row.id}
                      </td>
                      <td className="px-3 py-2 text-stone-700">
                        {formatCreated(row.created_at)}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-sm text-stone-600">{rangeLabel}</p>
            <div className="flex gap-2">
              <button
                type="button"
                disabled={!hasPrev || query.isFetching}
                onClick={() => setOffset(Math.max(0, offset - limit))}
                className="rounded border border-stone-300 bg-white px-3 py-1.5 text-sm text-stone-800 hover:bg-stone-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Previous
              </button>
              <button
                type="button"
                disabled={!hasNext || query.isFetching}
                onClick={() => setOffset(offset + limit)}
                className="rounded border border-stone-300 bg-white px-3 py-1.5 text-sm text-stone-800 hover:bg-stone-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Next
              </button>
            </div>
          </div>
        </>
      ) : null}
    </div>
  )
}
