import type { StatsSummary } from '../../api/types'
import { formatCount, formatSuccessRate } from './format'

type SummaryCardsProps = {
  summary: StatsSummary
}

function statusCount(summary: StatsSummary, status: string): number {
  return summary.deliveries_by_status[status] ?? 0
}

export function SummaryCards({ summary }: SummaryCardsProps) {
  const cards = [
    { label: 'Events received', value: formatCount(summary.events_received) },
    { label: 'Pending', value: formatCount(statusCount(summary, 'pending')) },
    { label: 'Succeeded', value: formatCount(statusCount(summary, 'succeeded')) },
    { label: 'Failed', value: formatCount(statusCount(summary, 'failed')) },
    { label: 'Cancelled', value: formatCount(statusCount(summary, 'cancelled')) },
    {
      label: 'Delivery success rate',
      value: formatSuccessRate(summary.delivery_success_rate),
    },
    { label: 'Pending backlog', value: formatCount(summary.pending_backlog) },
  ]

  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-7">
      {cards.map((card) => (
        <div
          key={card.label}
          className="rounded border border-stone-200 bg-white px-3 py-3"
        >
          <div className="text-xs font-medium uppercase tracking-wide text-stone-500">
            {card.label}
          </div>
          <div className="mt-1 text-2xl font-semibold tabular-nums text-stone-900">
            {card.value}
          </div>
        </div>
      ))}
    </div>
  )
}

export function SummaryCardsSkeleton() {
  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-7" aria-hidden>
      {Array.from({ length: 7 }).map((_, i) => (
        <div
          key={i}
          className="h-[72px] animate-pulse rounded border border-stone-200 bg-stone-100"
        />
      ))}
    </div>
  )
}
