import { useEffect, useState } from 'react'

type RefreshControlsProps = {
  dataUpdatedAt: number
  isFetching: boolean
  onRefresh: () => void
}

export function RefreshControls({
  dataUpdatedAt,
  isFetching,
  onRefresh,
}: RefreshControlsProps) {
  const [now, setNow] = useState(() => Date.now())

  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [])

  const secondsAgo =
    dataUpdatedAt > 0 ? Math.max(0, Math.floor((now - dataUpdatedAt) / 1000)) : null

  return (
    <div className="flex items-center gap-3 text-sm text-stone-500">
      {secondsAgo !== null ? (
        <span aria-live="polite">
          updated {secondsAgo}s ago
          {isFetching ? ' · refreshing…' : ''}
        </span>
      ) : null}
      <button
        type="button"
        onClick={onRefresh}
        disabled={isFetching}
        className="rounded border border-stone-300 bg-white px-2.5 py-1 text-stone-800 hover:bg-stone-50 disabled:opacity-60"
      >
        Refresh
      </button>
    </div>
  )
}
