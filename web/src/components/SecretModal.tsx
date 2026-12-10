import { useEffect, useId, useRef, useState } from 'react'

type SecretModalProps = {
  open: boolean
  title: string
  secret: string
  warning?: string
  label?: string
  onClose: () => void
}

/**
 * One-time secret viewer. Backdrop click and Escape do nothing — the user
 * must explicitly acknowledge so the secret is not lost by accident.
 */
export function SecretModal({
  open,
  title,
  secret,
  warning = 'This secret will not be shown again.',
  label = 'Secret',
  onClose,
}: SecretModalProps) {
  const titleId = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const [value, setValue] = useState(secret)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (open) {
      setValue(secret)
      setCopied(false)
    }
  }, [open, secret])

  useEffect(() => {
    if (!open) {
      return
    }
    inputRef.current?.focus()
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.preventDefault()
        event.stopPropagation()
      }
    }
    window.addEventListener('keydown', onKeyDown, true)
    return () => window.removeEventListener('keydown', onKeyDown, true)
  }, [open])

  if (!open) {
    return null
  }

  async function copySecret() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
    } catch {
      inputRef.current?.select()
    }
  }

  function acknowledge() {
    setValue('')
    setCopied(false)
    onClose()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-stone-900/40" aria-hidden />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className="relative z-10 w-full max-w-lg rounded border border-stone-200 bg-white p-5 shadow-lg"
      >
        <h2 id={titleId} className="text-lg font-semibold text-stone-900">
          {title}
        </h2>
        <p className="mt-2 rounded border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-950">
          {warning}
        </p>

        <label className="mt-4 flex flex-col gap-1 text-sm">
          <span className="font-medium text-stone-800">{label}</span>
          <div className="flex gap-2">
            <input
              ref={inputRef}
              type="text"
              readOnly
              value={value}
              className="min-w-0 flex-1 rounded border border-stone-300 bg-stone-50 px-3 py-2 font-mono text-sm text-stone-900"
            />
            <button
              type="button"
              onClick={() => {
                void copySecret()
              }}
              className="shrink-0 rounded border border-stone-300 bg-white px-3 py-2 text-sm text-stone-800 hover:bg-stone-50"
            >
              {copied ? 'Copied' : 'Copy'}
            </button>
          </div>
        </label>

        <div className="mt-5 flex justify-end">
          <button
            type="button"
            onClick={acknowledge}
            className="rounded bg-stone-900 px-3 py-2 text-sm font-medium text-white hover:bg-stone-800"
          >
            I have stored it
          </button>
        </div>
      </div>
    </div>
  )
}
