import { useState, type KeyboardEvent } from 'react'

export const EVENT_TYPE_PATTERN = /^[a-z0-9_.-]{1,100}$/
export const MAX_EVENT_TYPES = 50

type EventTypesInputProps = {
  value: string[]
  onChange: (next: string[]) => void
  error?: string | null
}

export function validateEventType(raw: string): string | null {
  const trimmed = raw.trim()
  if (!trimmed) {
    return 'event type is required'
  }
  if (!EVENT_TYPE_PATTERN.test(trimmed)) {
    return 'event type is invalid'
  }
  return null
}

export function EventTypesInput({ value, onChange, error }: EventTypesInputProps) {
  const [draft, setDraft] = useState('')
  const [localError, setLocalError] = useState<string | null>(null)

  function addTag(raw: string) {
    const trimmed = raw.trim()
    if (!trimmed) {
      setLocalError(null)
      return
    }
    const validation = validateEventType(trimmed)
    if (validation) {
      setLocalError(validation)
      return
    }
    if (value.includes(trimmed)) {
      setLocalError('event type already added')
      return
    }
    if (value.length >= MAX_EVENT_TYPES) {
      setLocalError('at most 50 event types')
      return
    }
    onChange([...value, trimmed])
    setDraft('')
    setLocalError(null)
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault()
      addTag(draft)
    }
    if (event.key === 'Backspace' && draft === '' && value.length > 0) {
      onChange(value.slice(0, -1))
    }
  }

  const shownError = localError ?? error

  return (
    <div className="flex flex-col gap-1 text-sm">
      <span className="font-medium text-stone-800">Event types</span>
      <div className="rounded border border-stone-300 bg-white px-2 py-1.5">
        <div className="flex flex-wrap gap-1.5">
          {value.map((tag) => (
            <span
              key={tag}
              className="inline-flex items-center gap-1 rounded bg-stone-100 px-2 py-0.5 font-mono text-xs text-stone-800"
            >
              {tag}
              <button
                type="button"
                aria-label={`Remove ${tag}`}
                onClick={() => onChange(value.filter((t) => t !== tag))}
                className="text-stone-500 hover:text-stone-900"
              >
                ×
              </button>
            </span>
          ))}
          <input
            type="text"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={onKeyDown}
            onBlur={() => addTag(draft)}
            placeholder={value.length === 0 ? 'All events if empty' : 'Add type'}
            className="min-w-[8rem] flex-1 border-0 bg-transparent px-1 py-0.5 text-sm text-stone-900 outline-none"
          />
        </div>
      </div>
      <p className="text-xs text-stone-500">
        Lowercase letters, digits, `_`, `.`, `-` · max 50 · empty means all events
      </p>
      {shownError ? (
        <span role="alert" className="text-red-700">
          {shownError}
        </span>
      ) : null}
    </div>
  )
}
