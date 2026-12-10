import { useEffect, useId, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'

import { ApiError, apiPost } from '../../api/client'
import type { IngestEventResponse } from '../../api/types'
import { validateEventType } from '../../components/EventTypesInput'
import { shortId } from '../deliveries/format'

const MAX_PAYLOAD_BYTES = 256 * 1024

type SendTestEventDialogProps = {
  open: boolean
  onClose: () => void
  onCreated: () => void
}

export function validateJsonObjectPayload(raw: string): {
  error: string | null
  value: Record<string, unknown> | null
} {
  const trimmed = raw.trim()
  if (!trimmed) {
    return { error: 'payload must be a json object', value: null }
  }
  if (new TextEncoder().encode(trimmed).length > MAX_PAYLOAD_BYTES) {
    return { error: 'body too large', value: null }
  }
  let parsed: unknown
  try {
    parsed = JSON.parse(trimmed) as unknown
  } catch {
    return { error: 'invalid json', value: null }
  }
  if (
    parsed === null ||
    typeof parsed !== 'object' ||
    Array.isArray(parsed)
  ) {
    return { error: 'payload must be a json object', value: null }
  }
  return { error: null, value: parsed as Record<string, unknown> }
}

export function SendTestEventDialog({
  open,
  onClose,
  onCreated,
}: SendTestEventDialogProps) {
  const titleId = useId()
  const [eventType, setEventType] = useState('order.created')
  const [payloadText, setPayloadText] = useState('{\n  "hello": "world"\n}')
  const [fieldError, setFieldError] = useState<string | null>(null)
  const [formError, setFormError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<IngestEventResponse | null>(null)

  useEffect(() => {
    if (!open) {
      return
    }
    setFieldError(null)
    setFormError(null)
    setResult(null)
    setBusy(false)
  }, [open])

  useEffect(() => {
    if (!open) {
      return
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape' && !result) {
        event.preventDefault()
        onClose()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open, onClose, result])

  if (!open) {
    return null
  }

  async function onSubmit(event: FormEvent) {
    event.preventDefault()
    setFieldError(null)
    setFormError(null)

    const typeErr = validateEventType(eventType)
    if (typeErr) {
      setFieldError(typeErr)
      return
    }
    const payload = validateJsonObjectPayload(payloadText)
    if (payload.error || !payload.value) {
      setFieldError(payload.error ?? 'payload must be a json object')
      return
    }

    setBusy(true)
    try {
      const created = await apiPost<IngestEventResponse>('/v1/events', {
        type: eventType.trim(),
        payload: payload.value,
      })
      setResult(created)
      onCreated()
    } catch (err) {
      if (err instanceof ApiError && (err.status === 400 || err.status === 413)) {
        setFormError(err.message)
      } else {
        setFormError(err instanceof Error ? err.message : 'Failed to send event')
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center p-4">
      <button
        type="button"
        className="absolute inset-0 bg-stone-900/40"
        aria-label="Dismiss"
        onClick={() => {
          if (!busy) {
            onClose()
          }
        }}
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className="relative z-10 w-full max-w-lg rounded border border-stone-200 bg-white p-5 shadow-lg"
      >
        <h2 id={titleId} className="text-lg font-semibold text-stone-900">
          Send test event
        </h2>

        {result ? (
          <div className="mt-4 space-y-3 text-sm text-stone-800">
            <p>
              Created event{' '}
              <span className="font-mono">{shortId(result.id)}</span> with{' '}
              {result.deliveries_created}{' '}
              {result.deliveries_created === 1 ? 'delivery' : 'deliveries'}.
            </p>
            <Link
              to={`/events/${result.id}`}
              className="inline-block font-medium text-stone-900 underline"
              onClick={onClose}
            >
              Open event
            </Link>
            <div className="flex justify-end pt-2">
              <button
                type="button"
                onClick={onClose}
                className="rounded bg-stone-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-stone-800"
              >
                Done
              </button>
            </div>
          </div>
        ) : (
          <form
            method="post"
            noValidate
            onSubmit={(e) => void onSubmit(e)}
            className="mt-4 space-y-4"
          >
            <label className="flex flex-col gap-1 text-sm">
              <span className="font-medium text-stone-800">Event type</span>
              <input
                type="text"
                value={eventType}
                onChange={(e) => setEventType(e.target.value)}
                className="rounded border border-stone-300 bg-white px-3 py-2 font-mono text-stone-900"
              />
            </label>

            <label className="flex flex-col gap-1 text-sm">
              <span className="font-medium text-stone-800">Payload (JSON object)</span>
              <textarea
                value={payloadText}
                onChange={(e) => setPayloadText(e.target.value)}
                rows={8}
                className="rounded border border-stone-300 bg-white px-3 py-2 font-mono text-sm text-stone-900"
              />
            </label>

            {fieldError || formError ? (
              <p role="alert" className="text-sm text-red-700">
                {fieldError ?? formError}
              </p>
            ) : null}

            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={onClose}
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
                {busy ? 'Sending…' : 'Send'}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  )
}
