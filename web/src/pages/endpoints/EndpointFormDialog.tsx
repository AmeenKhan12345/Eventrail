import { useEffect, useId, useState, type FormEvent } from 'react'

import { ApiError } from '../../api/client'
import type { Endpoint } from '../../api/types'
import { EventTypesInput } from '../../components/EventTypesInput'

export type EndpointFormValues = {
  url: string
  description: string
  event_types: string[]
}

type EndpointFormDialogProps = {
  open: boolean
  mode: 'create' | 'edit'
  initial?: Endpoint | null
  busy?: boolean
  onSubmit: (values: EndpointFormValues) => Promise<void>
  onCancel: () => void
}

export function EndpointFormDialog({
  open,
  mode,
  initial,
  busy = false,
  onSubmit,
  onCancel,
}: EndpointFormDialogProps) {
  const titleId = useId()
  const [url, setUrl] = useState('')
  const [description, setDescription] = useState('')
  const [eventTypes, setEventTypes] = useState<string[]>([])
  const [formError, setFormError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) {
      return
    }
    setUrl(initial?.url ?? '')
    setDescription(initial?.description ?? '')
    setEventTypes(initial?.event_types ?? [])
    setFormError(null)
  }, [open, initial])

  useEffect(() => {
    if (!open) {
      return
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.preventDefault()
        onCancel()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open, onCancel])

  if (!open) {
    return null
  }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setFormError(null)
    try {
      await onSubmit({
        url: url.trim(),
        description,
        event_types: eventTypes,
      })
    } catch (err) {
      if (err instanceof ApiError) {
        setFormError(err.message)
      } else {
        setFormError('Something went wrong. Please try again.')
      }
    }
  }

  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center p-4">
      <button
        type="button"
        className="absolute inset-0 bg-stone-900/40"
        aria-label="Dismiss"
        onClick={onCancel}
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className="relative z-10 w-full max-w-lg rounded border border-stone-200 bg-white p-5 shadow-lg"
      >
        <h2 id={titleId} className="text-lg font-semibold text-stone-900">
          {mode === 'create' ? 'Create endpoint' : 'Edit endpoint'}
        </h2>

        <form method="post" noValidate onSubmit={(e) => void handleSubmit(e)} className="mt-4 space-y-4">
          <label className="flex flex-col gap-1 text-sm">
            <span className="font-medium text-stone-800">URL</span>
            <input
              type="url"
              name="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              required
              className="rounded border border-stone-300 bg-white px-3 py-2 text-stone-900"
            />
          </label>

          <label className="flex flex-col gap-1 text-sm">
            <span className="font-medium text-stone-800">Description</span>
            <input
              type="text"
              name="description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="rounded border border-stone-300 bg-white px-3 py-2 text-stone-900"
            />
          </label>

          <EventTypesInput value={eventTypes} onChange={setEventTypes} />

          {formError ? (
            <p role="alert" className="text-sm text-red-700">
              {formError}
            </p>
          ) : null}

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onCancel}
              disabled={busy}
              className="rounded border border-stone-300 bg-white px-3 py-1.5 text-sm text-stone-800 hover:bg-stone-50 disabled:opacity-60"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={busy}
              className="rounded bg-stone-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-stone-800 disabled:opacity-60"
            >
              {busy ? 'Saving…' : mode === 'create' ? 'Create' : 'Save'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}
