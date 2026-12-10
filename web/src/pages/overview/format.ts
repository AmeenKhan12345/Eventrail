import type { DeliveryBucket, StatsBucket } from '../../api/types'

/** Null rate → em dash; never coerce null to 0%. */
export function formatSuccessRate(rate: number | null): string {
  if (rate === null) {
    return '—'
  }
  return `${(rate * 100).toFixed(1)}%`
}

export function formatCount(n: number): string {
  return n.toLocaleString()
}

export function formatBucketLabel(iso: string, bucket: StatsBucket): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) {
    return iso
  }
  if (bucket === 'hour') {
    return d.toLocaleString(undefined, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    })
  }
  return d.toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
  })
}

export function formatLatencyMs(ms: number): string {
  if (ms < 1000) {
    return `${Math.round(ms)} ms`
  }
  return `${(ms / 1000).toFixed(2)} s`
}

export type FailureKindCount = {
  kind: string
  count: number
}

/** Sum failure_kinds across buckets; skip the success sentinel "none". */
export function aggregateFailureKinds(buckets: DeliveryBucket[]): FailureKindCount[] {
  const totals = new Map<string, number>()
  for (const b of buckets) {
    for (const [kind, count] of Object.entries(b.failure_kinds)) {
      if (kind === 'none' || count <= 0) {
        continue
      }
      totals.set(kind, (totals.get(kind) ?? 0) + count)
    }
  }
  return [...totals.entries()]
    .map(([kind, count]) => ({ kind, count }))
    .sort((a, b) => b.count - a.count || a.kind.localeCompare(b.kind))
}

export function totalAttempts(buckets: DeliveryBucket[]): number {
  return buckets.reduce((sum, b) => sum + b.attempts, 0)
}
