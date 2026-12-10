import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useMemo, useState } from 'react'

import { apiDelete, apiGet, apiPatch, apiPost } from '../api/client'
import type {
  Endpoint,
  EndpointListResponse,
  EndpointSecretResponse,
  EndpointStat,
  EndpointStatsResponse,
  ReplayFailedResponse,
  UpdateEndpointRequest,
} from '../api/types'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { SecretModal } from '../components/SecretModal'
import { formatSuccessRate } from './overview/format'
import {
  EndpointFormDialog,
  type EndpointFormValues,
} from './endpoints/EndpointFormDialog'
import {
  EndpointStatusBadge,
  endpointStatusKind,
  formatTimestamp,
} from './endpoints/status'

export const ENDPOINTS_QUERY_KEY = ['endpoints'] as const
export const ENDPOINT_STATS_QUERY_KEY = ['stats', 'endpoints', '24h'] as const

function hasFailures(stat: EndpointStat | undefined): boolean {
  if (!stat) {
    return false
  }
  if (stat.last_failure_at) {
    return true
  }
  return stat.attempts > stat.successes
}

export function EndpointsPage() {
  const queryClient = useQueryClient()
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Endpoint | null>(null)
  const [secret, setSecret] = useState<{ value: string; warning: string } | null>(null)
  const [confirm, setConfirm] = useState<
    | { type: 'disable'; endpoint: Endpoint }
    | { type: 'enable'; endpoint: Endpoint }
    | { type: 'delete'; endpoint: Endpoint }
    | { type: 'rotate'; endpoint: Endpoint }
    | null
  >(null)
  const [replayNotice, setReplayNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)

  const endpointsQuery = useQuery({
    queryKey: ENDPOINTS_QUERY_KEY,
    queryFn: () => apiGet<EndpointListResponse>('/v1/endpoints?limit=100&offset=0'),
  })

  const statsQuery = useQuery({
    queryKey: ENDPOINT_STATS_QUERY_KEY,
    queryFn: () => apiGet<EndpointStatsResponse>('/v1/stats/endpoints?window=24h'),
  })

  const statsById = useMemo(() => {
    const map = new Map<string, EndpointStat>()
    for (const row of statsQuery.data?.endpoints ?? []) {
      map.set(row.endpoint_id, row)
    }
    return map
  }, [statsQuery.data])

  const invalidateEndpoints = useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ENDPOINTS_QUERY_KEY }),
      queryClient.invalidateQueries({ queryKey: ENDPOINT_STATS_QUERY_KEY }),
    ])
  }, [queryClient])

  const createMutation = useMutation({
    mutationFn: (values: EndpointFormValues) =>
      apiPost<EndpointSecretResponse>('/v1/endpoints', {
        url: values.url,
        description: values.description,
        event_types: values.event_types,
      }),
    onSuccess: async (created) => {
      setFormOpen(false)
      setSecret({ value: created.secret, warning: created.warning })
      await invalidateEndpoints()
    },
  })

  const updateMutation = useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateEndpointRequest }) =>
      apiPatch<Endpoint>(`/v1/endpoints/${id}`, body),
    onSuccess: async () => {
      setEditing(null)
      setConfirm(null)
      await invalidateEndpoints()
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => apiDelete(`/v1/endpoints/${id}`),
    onSuccess: async () => {
      setConfirm(null)
      await invalidateEndpoints()
    },
  })

  const rotateMutation = useMutation({
    mutationFn: (id: string) =>
      apiPost<EndpointSecretResponse>(`/v1/endpoints/${id}/rotate-secret`),
    onSuccess: async (rotated) => {
      setConfirm(null)
      setSecret({ value: rotated.secret, warning: rotated.warning })
      await invalidateEndpoints()
    },
  })

  const replayMutation = useMutation({
    mutationFn: (id: string) =>
      apiPost<ReplayFailedResponse>(`/v1/endpoints/${id}/replay-failed`),
    onSuccess: async (result) => {
      const parts = [`Replayed ${result.replayed}`]
      if (result.has_more) {
        parts.push('More failed deliveries remain — you can run this again.')
      }
      setReplayNotice(parts.join('. '))
      await invalidateEndpoints()
    },
  })

  const busy =
    createMutation.isPending ||
    updateMutation.isPending ||
    deleteMutation.isPending ||
    rotateMutation.isPending

  async function submitCreate(values: EndpointFormValues) {
    await createMutation.mutateAsync(values)
  }

  async function submitEdit(values: EndpointFormValues) {
    if (!editing) {
      return
    }
    await updateMutation.mutateAsync({
      id: editing.id,
      body: {
        url: values.url,
        description: values.description,
        event_types: values.event_types,
      },
    })
  }

  function requestToggle(endpoint: Endpoint) {
    setActionError(null)
    if (endpoint.is_active) {
      setConfirm({ type: 'disable', endpoint })
      return
    }
    setConfirm({ type: 'enable', endpoint })
  }

  async function runConfirm() {
    if (!confirm) {
      return
    }
    setActionError(null)
    try {
      if (confirm.type === 'disable') {
        await updateMutation.mutateAsync({
          id: confirm.endpoint.id,
          body: { is_active: false },
        })
      } else if (confirm.type === 'enable') {
        await updateMutation.mutateAsync({
          id: confirm.endpoint.id,
          body: { is_active: true },
        })
      } else if (confirm.type === 'delete') {
        await deleteMutation.mutateAsync(confirm.endpoint.id)
      } else if (confirm.type === 'rotate') {
        await rotateMutation.mutateAsync(confirm.endpoint.id)
      }
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'Action failed')
    }
  }

  const endpoints = endpointsQuery.data?.data ?? []
  const isFirstLoad = endpointsQuery.isPending && !endpointsQuery.data
  const isError = endpointsQuery.isError && !endpointsQuery.data

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-stone-900">Endpoints</h1>
          <p className="mt-1 text-sm text-stone-600">
            Webhook destinations for this tenant.
          </p>
        </div>
        {endpoints.length > 0 ? (
          <button
            type="button"
            onClick={() => {
              setEditing(null)
              setFormOpen(true)
            }}
            className="rounded bg-stone-900 px-3 py-2 text-sm font-medium text-white hover:bg-stone-800"
          >
            Create endpoint
          </button>
        ) : null}
      </div>

      {replayNotice ? (
        <p
          role="status"
          className="rounded border border-stone-200 bg-stone-50 px-3 py-2 text-sm text-stone-800"
        >
          {replayNotice}
        </p>
      ) : null}
      {actionError ? (
        <p role="alert" className="text-sm text-red-700">
          {actionError}
        </p>
      ) : null}

      {isFirstLoad ? (
        <div className="h-40 animate-pulse rounded border border-stone-200 bg-stone-100" />
      ) : null}

      {isError ? (
        <div role="alert" className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center">
          <p className="text-sm text-red-800">
            {endpointsQuery.error instanceof Error
              ? endpointsQuery.error.message
              : 'Failed to load endpoints'}
          </p>
          <button
            type="button"
            onClick={() => void endpointsQuery.refetch()}
            className="mt-3 rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-900 hover:bg-red-50"
          >
            Retry
          </button>
        </div>
      ) : null}

      {!isFirstLoad && !isError && endpoints.length === 0 ? (
        <div className="rounded border border-dashed border-stone-300 bg-white px-6 py-12 text-center">
          <p className="text-stone-600">No endpoints yet.</p>
          <button
            type="button"
            onClick={() => {
              setEditing(null)
              setFormOpen(true)
            }}
            className="mt-4 rounded bg-stone-900 px-4 py-2 text-sm font-medium text-white hover:bg-stone-800"
          >
            Create your first endpoint
          </button>
        </div>
      ) : null}

      {!isFirstLoad && !isError && endpoints.length > 0 ? (
        <div className="overflow-x-auto rounded border border-stone-200 bg-white">
          <table className="min-w-full text-left text-sm">
            <thead className="border-b border-stone-200 bg-stone-50 text-xs uppercase tracking-wide text-stone-500">
              <tr>
                <th className="px-3 py-2 font-medium">URL</th>
                <th className="px-3 py-2 font-medium">Description</th>
                <th className="px-3 py-2 font-medium">Event types</th>
                <th className="px-3 py-2 font-medium">Status</th>
                <th className="px-3 py-2 font-medium">Health (24h)</th>
                <th className="px-3 py-2 font-medium">Actions</th>
              </tr>
            </thead>
            <tbody>
              {endpoints.map((endpoint) => {
                const stat = statsById.get(endpoint.id)
                const showReplay = endpoint.is_active && hasFailures(stat)
                return (
                  <tr key={endpoint.id} className="border-b border-stone-100 align-top">
                    <td className="max-w-xs break-all px-3 py-3 font-mono text-xs text-stone-900">
                      {endpoint.url}
                    </td>
                    <td className="px-3 py-3 text-stone-700">
                      {endpoint.description || '—'}
                    </td>
                    <td className="px-3 py-3">
                      {endpoint.event_types.length === 0 ? (
                        <span className="text-stone-500">All events</span>
                      ) : (
                        <div className="flex flex-wrap gap-1">
                          {endpoint.event_types.map((t) => (
                            <span
                              key={t}
                              className="rounded bg-stone-100 px-1.5 py-0.5 font-mono text-xs text-stone-800"
                            >
                              {t}
                            </span>
                          ))}
                        </div>
                      )}
                    </td>
                    <td className="px-3 py-3">
                      <EndpointStatusBadge endpoint={endpoint} />
                    </td>
                    <td className="px-3 py-3 text-xs text-stone-700">
                      <div>Success: {formatSuccessRate(stat?.success_rate ?? null)}</div>
                      <div>Last success: {formatTimestamp(stat?.last_success_at)}</div>
                      <div>Last failure: {formatTimestamp(stat?.last_failure_at)}</div>
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-col items-start gap-1">
                        <button
                          type="button"
                          className="text-stone-800 underline-offset-2 hover:underline"
                          onClick={() => requestToggle(endpoint)}
                        >
                          {endpoint.is_active ? 'Disable' : 'Enable'}
                        </button>
                        <button
                          type="button"
                          className="text-stone-800 underline-offset-2 hover:underline"
                          onClick={() => {
                            setFormOpen(false)
                            setEditing(endpoint)
                          }}
                        >
                          Edit
                        </button>
                        <button
                          type="button"
                          className="text-stone-800 underline-offset-2 hover:underline"
                          onClick={() => setConfirm({ type: 'rotate', endpoint })}
                        >
                          Rotate secret
                        </button>
                        {showReplay ? (
                          <button
                            type="button"
                            className="text-stone-800 underline-offset-2 hover:underline"
                            disabled={replayMutation.isPending}
                            onClick={() => {
                              setReplayNotice(null)
                              void replayMutation.mutateAsync(endpoint.id).catch((err: unknown) => {
                                setActionError(
                                  err instanceof Error ? err.message : 'Replay failed',
                                )
                              })
                            }}
                          >
                            Replay failed deliveries
                          </button>
                        ) : null}
                        <button
                          type="button"
                          className="text-red-700 underline-offset-2 hover:underline"
                          onClick={() => setConfirm({ type: 'delete', endpoint })}
                        >
                          Delete
                        </button>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      ) : null}

      <EndpointFormDialog
        open={formOpen}
        mode="create"
        busy={createMutation.isPending}
        onCancel={() => setFormOpen(false)}
        onSubmit={submitCreate}
      />

      <EndpointFormDialog
        open={editing !== null}
        mode="edit"
        initial={editing}
        busy={updateMutation.isPending}
        onCancel={() => setEditing(null)}
        onSubmit={submitEdit}
      />

      <SecretModal
        open={secret !== null}
        title="Signing secret"
        label="Secret"
        secret={secret?.value ?? ''}
        warning={secret?.warning}
        onClose={() => setSecret(null)}
      />

      <ConfirmDialog
        open={confirm?.type === 'disable'}
        title="Disable endpoint?"
        message="This endpoint will stop receiving deliveries until you enable it again."
        confirmLabel="Disable"
        danger
        busy={busy}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void runConfirm()}
      />

      <ConfirmDialog
        open={confirm?.type === 'enable'}
        title="Enable endpoint?"
        message={
          confirm &&
          endpointStatusKind(confirm.endpoint) === 'auto_disabled'
            ? 'Enabling an auto-disabled endpoint resets its failure counters and failing-since timestamp.'
            : 'This endpoint will start receiving deliveries again.'
        }
        confirmLabel="Enable"
        busy={busy}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void runConfirm()}
      />

      <ConfirmDialog
        open={confirm?.type === 'rotate'}
        title="Rotate signing secret?"
        message="The old signing secret stops working immediately. Update your receiver before acknowledging the new secret."
        confirmLabel="Rotate"
        danger
        busy={busy}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void runConfirm()}
      />

      <ConfirmDialog
        open={confirm?.type === 'delete'}
        title="Delete endpoint?"
        message="This removes the endpoint. Existing delivery history is kept."
        confirmLabel="Delete"
        danger
        busy={busy}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void runConfirm()}
      />
    </div>
  )
}
