import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router-dom'

import { ApiError, apiGet, apiPost } from '../../api/client'
import type { DeliveryDetail } from '../../api/types'
import { ConfirmDialog } from '../../components/ConfirmDialog'
import { StatusBadge } from './StatusBadge'
import {
  failureKindLabel,
  formatAbsolute,
  formatRelative,
  isFinishedStatus,
  shortId,
} from './format'

type DeliveryDetailPanelProps = {
  deliveryId: string
  listQueryKey: readonly unknown[]
  onClose: () => void
}

export function DeliveryDetailPanel({
  deliveryId,
  listQueryKey,
  onClose,
}: DeliveryDetailPanelProps) {
  const queryClient = useQueryClient()
  const [confirm, setConfirm] = useState<'cancel' | 'replay' | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)

  const detailQuery = useQuery({
    queryKey: ['deliveries', 'detail', deliveryId],
    queryFn: () => apiGet<DeliveryDetail>(`/v1/deliveries/${deliveryId}`),
    refetchInterval: (query) =>
      query.state.data?.status === 'pending' ? 5_000 : false,
  })

  const cancelMutation = useMutation({
    mutationFn: () => apiPost(`/v1/deliveries/${deliveryId}/cancel`),
    onSuccess: async () => {
      setConfirm(null)
      setActionError(null)
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['deliveries', 'detail', deliveryId] }),
        queryClient.invalidateQueries({ queryKey: listQueryKey }),
      ])
    },
  })

  const replayMutation = useMutation({
    mutationFn: () => apiPost(`/v1/deliveries/${deliveryId}/replay`),
    onSuccess: async () => {
      setConfirm(null)
      setActionError(null)
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['deliveries', 'detail', deliveryId] }),
        queryClient.invalidateQueries({ queryKey: listQueryKey }),
      ])
    },
  })

  async function runConfirm() {
    setActionError(null)
    try {
      if (confirm === 'cancel') {
        await cancelMutation.mutateAsync()
      } else if (confirm === 'replay') {
        await replayMutation.mutateAsync()
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setActionError(err.message)
      } else {
        setActionError(err instanceof Error ? err.message : 'Action failed')
      }
      setConfirm(null)
    }
  }

  const detail = detailQuery.data
  const busy = cancelMutation.isPending || replayMutation.isPending

  let replayDisabledReason: string | null = null
  if (detail && isFinishedStatus(detail.status)) {
    if (detail.endpoint_deleted) {
      replayDisabledReason = 'Endpoint is deleted — replay is unavailable.'
    } else if (!detail.endpoint_is_active) {
      replayDisabledReason = 'Endpoint is disabled — enable it before replaying.'
    }
  }

  return (
    <div className="flex h-full flex-col border-l border-stone-200 bg-white">
      <div className="flex items-start justify-between gap-3 border-b border-stone-200 px-4 py-3">
        <div>
          <h2 className="text-lg font-semibold text-stone-900">
            Delivery {shortId(deliveryId)}
          </h2>
          {detail ? (
            <p className="mt-0.5 font-mono text-xs text-stone-500">{detail.id}</p>
          ) : null}
        </div>
        <button
          type="button"
          onClick={onClose}
          className="rounded border border-stone-300 px-2 py-1 text-sm text-stone-700 hover:bg-stone-50"
        >
          Close
        </button>
      </div>

      <div className="flex-1 overflow-y-auto px-4 py-4">
        {detailQuery.isPending && !detail ? (
          <div className="h-40 animate-pulse rounded bg-stone-100" />
        ) : null}

        {detailQuery.isError && !detail ? (
          <div role="alert" className="text-sm text-red-700">
            {detailQuery.error instanceof Error
              ? detailQuery.error.message
              : 'Failed to load delivery'}
          </div>
        ) : null}

        {detail ? (
          <div className="space-y-6">
            <dl className="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2">
              <div>
                <dt className="text-xs uppercase tracking-wide text-stone-500">Status</dt>
                <dd className="mt-1">
                  <StatusBadge status={detail.status} />
                </dd>
              </div>
              <div>
                <dt className="text-xs uppercase tracking-wide text-stone-500">Event type</dt>
                <dd className="mt-1 font-mono text-stone-900">{detail.event_type}</dd>
              </div>
              <div className="sm:col-span-2">
                <dt className="text-xs uppercase tracking-wide text-stone-500">Endpoint</dt>
                <dd className="mt-1 break-all font-mono text-xs text-stone-900">
                  {detail.endpoint_url}
                </dd>
              </div>
              <div>
                <dt className="text-xs uppercase tracking-wide text-stone-500">Event</dt>
                <dd className="mt-1">
                  <Link
                    to={`/events/${detail.event_id}`}
                    className="font-mono text-xs text-stone-800 underline-offset-2 hover:underline"
                  >
                    {shortId(detail.event_id)}
                  </Link>
                </dd>
              </div>
              <div>
                <dt className="text-xs uppercase tracking-wide text-stone-500">Attempts</dt>
                <dd className="mt-1 tabular-nums text-stone-900">{detail.attempt_count}</dd>
              </div>
              {detail.status === 'pending' ? (
                <div>
                  <dt className="text-xs uppercase tracking-wide text-stone-500">Next attempt</dt>
                  <dd className="mt-1 text-stone-900">
                    {formatRelative(detail.next_attempt_at)}
                  </dd>
                </div>
              ) : null}
              <div>
                <dt className="text-xs uppercase tracking-wide text-stone-500">Completed</dt>
                <dd className="mt-1 text-stone-900">
                  {formatAbsolute(detail.completed_at)}
                </dd>
              </div>
            </dl>

            {actionError ? (
              <p role="alert" className="text-sm text-red-700">
                {actionError}
              </p>
            ) : null}

            <div className="flex flex-wrap gap-2">
              {detail.status === 'pending' ? (
                <button
                  type="button"
                  onClick={() => setConfirm('cancel')}
                  className="rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-800 hover:bg-red-50"
                >
                  Cancel
                </button>
              ) : null}
              {isFinishedStatus(detail.status) ? (
                <div className="flex flex-col items-start gap-1">
                  <button
                    type="button"
                    disabled={replayDisabledReason !== null}
                    title={replayDisabledReason ?? undefined}
                    onClick={() => setConfirm('replay')}
                    className="rounded border border-stone-300 bg-white px-3 py-1.5 text-sm text-stone-800 hover:bg-stone-50 disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    Replay
                  </button>
                  {replayDisabledReason ? (
                    <p className="text-xs text-stone-500">{replayDisabledReason}</p>
                  ) : null}
                </div>
              ) : null}
            </div>

            <section>
              <h3 className="text-sm font-semibold text-stone-900">Attempts</h3>
              {detail.attempts.length === 0 ? (
                <p className="mt-2 text-sm text-stone-500">No attempts yet.</p>
              ) : (
                <ol className="mt-3 space-y-3">
                  {[...detail.attempts]
                    .sort((a, b) => a.attempt_number - b.attempt_number)
                    .map((attempt) => (
                      <li
                        key={attempt.attempt_number}
                        className="rounded border border-stone-200 bg-stone-50 p-3 text-sm"
                      >
                        <div className="flex flex-wrap items-baseline justify-between gap-2">
                          <span className="font-medium text-stone-900">
                            Attempt #{attempt.attempt_number}
                          </span>
                          <span className="text-xs text-stone-500">
                            {formatAbsolute(attempt.created_at)}
                          </span>
                        </div>
                        <dl className="mt-2 grid gap-1 text-xs text-stone-700 sm:grid-cols-2">
                          <div>
                            <dt className="inline text-stone-500">Status code: </dt>
                            <dd className="inline tabular-nums">
                              {attempt.status_code ?? '—'}
                            </dd>
                          </div>
                          <div>
                            <dt className="inline text-stone-500">Latency: </dt>
                            <dd className="inline tabular-nums">{attempt.latency_ms} ms</dd>
                          </div>
                          <div className="sm:col-span-2">
                            <dt className="inline text-stone-500">Failure: </dt>
                            <dd className="inline">
                              {failureKindLabel(attempt.failure_kind)}
                              <span className="ml-1 font-mono text-stone-500">
                                ({attempt.failure_kind})
                              </span>
                            </dd>
                          </div>
                        </dl>
                        {attempt.error_text ? (
                          <p className="mt-2 text-xs text-stone-800">{attempt.error_text}</p>
                        ) : null}
                        {attempt.response_excerpt ? (
                          <pre className="mt-2 max-h-40 overflow-auto whitespace-pre-wrap break-all rounded border border-stone-200 bg-white p-2 font-mono text-xs text-stone-800">
                            {attempt.response_excerpt}
                          </pre>
                        ) : null}
                      </li>
                    ))}
                </ol>
              )}
            </section>
          </div>
        ) : null}
      </div>

      <ConfirmDialog
        open={confirm === 'cancel'}
        title="Cancel delivery?"
        message="This pending delivery will be marked cancelled and will not be attempted again."
        confirmLabel="Cancel delivery"
        danger
        busy={busy}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void runConfirm()}
      />
      <ConfirmDialog
        open={confirm === 'replay'}
        title="Replay delivery?"
        message="This queues the delivery again using the endpoint's current URL."
        confirmLabel="Replay"
        busy={busy}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void runConfirm()}
      />
    </div>
  )
}
