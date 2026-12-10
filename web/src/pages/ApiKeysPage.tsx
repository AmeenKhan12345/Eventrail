import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState, type FormEvent } from 'react'

import { apiDelete, apiGet, apiPost } from '../api/client'
import type { ApiKey, ApiKeyListResponse, CreateApiKeyResponse } from '../api/types'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { SecretModal } from '../components/SecretModal'
import { formatTimestamp } from './endpoints/status'

export const API_KEYS_QUERY_KEY = ['api-keys'] as const

export function ApiKeysPage() {
  const queryClient = useQueryClient()
  const titleId = useId()
  const [createOpen, setCreateOpen] = useState(false)
  const [name, setName] = useState('')
  const [formError, setFormError] = useState<string | null>(null)
  const [plaintext, setPlaintext] = useState<{
    value: string
    warning: string
  } | null>(null)
  const [revokeTarget, setRevokeTarget] = useState<ApiKey | null>(null)

  const keysQuery = useQuery({
    queryKey: API_KEYS_QUERY_KEY,
    queryFn: () => apiGet<ApiKeyListResponse>('/v1/api-keys'),
  })

  const createMutation = useMutation({
    mutationFn: (keyName: string) =>
      apiPost<CreateApiKeyResponse>('/v1/api-keys', { name: keyName }),
    onSuccess: async (created) => {
      setCreateOpen(false)
      setName('')
      setPlaintext({ value: created.api_key, warning: created.warning })
      await queryClient.invalidateQueries({ queryKey: API_KEYS_QUERY_KEY })
    },
  })

  const revokeMutation = useMutation({
    mutationFn: (id: string) => apiDelete(`/v1/api-keys/${id}`),
    onSuccess: async () => {
      setRevokeTarget(null)
      await queryClient.invalidateQueries({ queryKey: API_KEYS_QUERY_KEY })
    },
  })

  async function onCreate(event: FormEvent) {
    event.preventDefault()
    setFormError(null)
    try {
      await createMutation.mutateAsync(name.trim())
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Failed to create API key')
    }
  }

  const keys = keysQuery.data?.data ?? []
  const isFirstLoad = keysQuery.isPending && !keysQuery.data
  const isError = keysQuery.isError && !keysQuery.data

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-stone-900">API Keys</h1>
          <p className="mt-1 text-sm text-stone-600">
            Session-only management of tenant API keys.
          </p>
        </div>
        <button
          type="button"
          onClick={() => {
            setFormError(null)
            setName('')
            setCreateOpen(true)
          }}
          className="rounded bg-stone-900 px-3 py-2 text-sm font-medium text-white hover:bg-stone-800"
        >
          Create API key
        </button>
      </div>

      <div className="rounded border border-stone-200 bg-stone-50 px-4 py-3 text-sm text-stone-700">
        Send the key as{' '}
        <code className="rounded bg-white px-1.5 py-0.5 font-mono text-xs text-stone-900">
          Authorization: Bearer &lt;your-key&gt;
        </code>
        . The full key is shown only once at creation.
      </div>

      {isFirstLoad ? (
        <div className="h-32 animate-pulse rounded border border-stone-200 bg-stone-100" />
      ) : null}

      {isError ? (
        <div role="alert" className="rounded border border-red-200 bg-red-50 px-4 py-6 text-center">
          <p className="text-sm text-red-800">
            {keysQuery.error instanceof Error
              ? keysQuery.error.message
              : 'Failed to load API keys'}
          </p>
          <button
            type="button"
            onClick={() => void keysQuery.refetch()}
            className="mt-3 rounded border border-red-300 bg-white px-3 py-1.5 text-sm text-red-900 hover:bg-red-50"
          >
            Retry
          </button>
        </div>
      ) : null}

      {!isFirstLoad && !isError && keys.length === 0 ? (
        <div className="rounded border border-dashed border-stone-300 bg-white px-6 py-12 text-center text-stone-600">
          No API keys yet.
        </div>
      ) : null}

      {!isFirstLoad && !isError && keys.length > 0 ? (
        <div className="overflow-x-auto rounded border border-stone-200 bg-white">
          <table className="min-w-full text-left text-sm">
            <thead className="border-b border-stone-200 bg-stone-50 text-xs uppercase tracking-wide text-stone-500">
              <tr>
                <th className="px-3 py-2 font-medium">Name</th>
                <th className="px-3 py-2 font-medium">Key prefix</th>
                <th className="px-3 py-2 font-medium">Created</th>
                <th className="px-3 py-2 font-medium">Status</th>
                <th className="px-3 py-2 font-medium">Actions</th>
              </tr>
            </thead>
            <tbody>
              {keys.map((key) => {
                const revoked = key.revoked_at !== null
                return (
                  <tr key={key.id} className="border-b border-stone-100">
                    <td className="px-3 py-3 text-stone-900">{key.name || '—'}</td>
                    <td className="px-3 py-3 font-mono text-xs text-stone-800">
                      {key.key_prefix}
                    </td>
                    <td className="px-3 py-3 text-stone-700">
                      {formatTimestamp(key.created_at)}
                    </td>
                    <td className="px-3 py-3">
                      <span
                        className={[
                          'inline-flex rounded border px-2 py-0.5 text-xs font-medium',
                          revoked
                            ? 'border-stone-200 bg-stone-100 text-stone-600'
                            : 'border-emerald-200 bg-emerald-50 text-emerald-800',
                        ].join(' ')}
                      >
                        {revoked ? 'Revoked' : 'Active'}
                      </span>
                    </td>
                    <td className="px-3 py-3">
                      {!revoked ? (
                        <button
                          type="button"
                          className="text-red-700 underline-offset-2 hover:underline"
                          onClick={() => setRevokeTarget(key)}
                        >
                          Revoke
                        </button>
                      ) : (
                        <span className="text-stone-400">—</span>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      ) : null}

      {createOpen ? (
        <div className="fixed inset-0 z-40 flex items-center justify-center p-4">
          <button
            type="button"
            className="absolute inset-0 bg-stone-900/40"
            aria-label="Dismiss"
            onClick={() => setCreateOpen(false)}
          />
          <div
            role="dialog"
            aria-modal="true"
            aria-labelledby={titleId}
            className="relative z-10 w-full max-w-md rounded border border-stone-200 bg-white p-5 shadow-lg"
          >
            <h2 id={titleId} className="text-lg font-semibold text-stone-900">
              Create API key
            </h2>
            <form method="post" noValidate onSubmit={(e) => void onCreate(e)} className="mt-4 space-y-4">
              <label className="flex flex-col gap-1 text-sm">
                <span className="font-medium text-stone-800">Name</span>
                <input
                  type="text"
                  name="name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  maxLength={100}
                  className="rounded border border-stone-300 bg-white px-3 py-2 text-stone-900"
                />
              </label>
              {formError ? (
                <p role="alert" className="text-sm text-red-700">
                  {formError}
                </p>
              ) : null}
              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setCreateOpen(false)}
                  className="rounded border border-stone-300 bg-white px-3 py-1.5 text-sm text-stone-800 hover:bg-stone-50"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={createMutation.isPending}
                  className="rounded bg-stone-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-stone-800 disabled:opacity-60"
                >
                  {createMutation.isPending ? 'Creating…' : 'Create'}
                </button>
              </div>
            </form>
          </div>
        </div>
      ) : null}

      <SecretModal
        open={plaintext !== null}
        title="API key created"
        label="API key"
        secret={plaintext?.value ?? ''}
        warning={plaintext?.warning}
        onClose={() => setPlaintext(null)}
      />

      <ConfirmDialog
        open={revokeTarget !== null}
        title="Revoke API key?"
        message="Anything using this key will stop working immediately."
        confirmLabel="Revoke"
        danger
        busy={revokeMutation.isPending}
        onCancel={() => setRevokeTarget(null)}
        onConfirm={() => {
          if (!revokeTarget) {
            return
          }
          void revokeMutation.mutateAsync(revokeTarget.id)
        }}
      />
    </div>
  )
}
