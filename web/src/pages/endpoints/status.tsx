import type { Endpoint, EndpointDisabledReason } from '../../api/types'

export type EndpointStatusKind =
  | 'active'
  | 'manual'
  | 'auto_disabled'
  | 'endpoint_gone'
  | 'disabled'

export function endpointStatusKind(endpoint: Endpoint): EndpointStatusKind {
  if (endpoint.is_active) {
    return 'active'
  }
  switch (endpoint.disabled_reason as EndpointDisabledReason | null) {
    case 'manual':
      return 'manual'
    case 'auto_disabled':
      return 'auto_disabled'
    case 'endpoint_gone':
      return 'endpoint_gone'
    default:
      return 'disabled'
  }
}

export function endpointStatusLabel(kind: EndpointStatusKind): string {
  switch (kind) {
    case 'active':
      return 'Active'
    case 'manual':
      return 'Disabled manually'
    case 'auto_disabled':
      return 'Auto-disabled'
    case 'endpoint_gone':
      return 'Endpoint gone'
    default:
      return 'Disabled'
  }
}

export function formatTimestamp(iso: string | null | undefined): string {
  if (!iso) {
    return '—'
  }
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) {
    return '—'
  }
  return d.toLocaleString()
}

export function EndpointStatusBadge({ endpoint }: { endpoint: Endpoint }) {
  const kind = endpointStatusKind(endpoint)
  const label = endpointStatusLabel(kind)
  const title =
    !endpoint.is_active && endpoint.disabled_at
      ? `Disabled at ${formatTimestamp(endpoint.disabled_at)}`
      : undefined

  const color =
    kind === 'active'
      ? 'bg-emerald-50 text-emerald-800 border-emerald-200'
      : kind === 'auto_disabled' || kind === 'endpoint_gone'
        ? 'bg-amber-50 text-amber-900 border-amber-200'
        : 'bg-stone-100 text-stone-700 border-stone-200'

  return (
    <span
      title={title}
      className={`inline-flex rounded border px-2 py-0.5 text-xs font-medium ${color}`}
    >
      {label}
    </span>
  )
}
