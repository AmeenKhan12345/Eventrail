import type { DeliveryStatus } from '../../api/types'

export function shortId(id: string): string {
  return id.slice(0, 8)
}

export function formatAbsolute(iso: string | null | undefined): string {
  if (!iso) {
    return '—'
  }
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) {
    return '—'
  }
  return d.toLocaleString()
}

/** Relative time like "in 2m" / "3h ago". */
export function formatRelative(iso: string, nowMs = Date.now()): string {
  const t = new Date(iso).getTime()
  if (Number.isNaN(t)) {
    return '—'
  }
  const deltaSec = Math.round((t - nowMs) / 1000)
  const abs = Math.abs(deltaSec)
  const suffix = deltaSec >= 0 ? 'in ' : ''
  const ago = deltaSec < 0 ? ' ago' : ''
  if (abs < 60) {
    return `${suffix}${abs}s${ago}`
  }
  if (abs < 3600) {
    return `${suffix}${Math.round(abs / 60)}m${ago}`
  }
  if (abs < 86400) {
    return `${suffix}${Math.round(abs / 3600)}h${ago}`
  }
  return `${suffix}${Math.round(abs / 86400)}d${ago}`
}

export function failureKindLabel(kind: string): string {
  switch (kind) {
    case 'none':
      return 'Success'
    case 'timeout':
      return 'Timeout'
    case 'network':
      return 'Network error'
    case 'blocked_destination':
      return 'Blocked destination'
    case 'non_2xx':
      return 'Non-2xx response'
    case 'invalid_url':
      return 'Invalid URL'
    case 'attempts_exhausted':
      return 'Attempts exhausted'
    case 'endpoint_unavailable':
      return 'Endpoint unavailable'
    case 'decrypt_failed':
      return 'Decrypt failed'
    default:
      return kind || '—'
  }
}

export function isFinishedStatus(status: DeliveryStatus): boolean {
  return status === 'succeeded' || status === 'failed' || status === 'cancelled'
}

export function statusBadgeClass(status: DeliveryStatus): string {
  switch (status) {
    case 'pending':
      return 'border-amber-200 bg-amber-50 text-amber-900'
    case 'succeeded':
      return 'border-emerald-200 bg-emerald-50 text-emerald-800'
    case 'failed':
      return 'border-red-200 bg-red-50 text-red-800'
    case 'cancelled':
      return 'border-stone-200 bg-stone-100 text-stone-600'
    default:
      return 'border-stone-200 bg-stone-100 text-stone-700'
  }
}
