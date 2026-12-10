import type { StatsWindow } from '../../api/types'
import { STATS_WINDOWS } from './window'

type WindowSelectorProps = {
  value: StatsWindow
  onChange: (window: StatsWindow) => void
}

export function WindowSelector({ value, onChange }: WindowSelectorProps) {
  return (
    <div className="inline-flex rounded border border-stone-300 bg-white p-0.5" role="group" aria-label="Time window">
      {STATS_WINDOWS.map((w) => {
        const active = w === value
        return (
          <button
            key={w}
            type="button"
            onClick={() => onChange(w)}
            aria-pressed={active}
            className={[
              'rounded px-2.5 py-1 text-sm',
              active
                ? 'bg-stone-900 font-medium text-white'
                : 'text-stone-600 hover:bg-stone-100 hover:text-stone-900',
            ].join(' ')}
          >
            {w}
          </button>
        )
      })}
    </div>
  )
}
