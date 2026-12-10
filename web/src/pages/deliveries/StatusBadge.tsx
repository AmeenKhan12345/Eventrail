import type { DeliveryStatus } from '../../api/types'
import { statusBadgeClass } from './format'

export function StatusBadge({ status }: { status: DeliveryStatus }) {
  return (
    <span
      className={`inline-flex rounded border px-2 py-0.5 text-xs font-medium capitalize ${statusBadgeClass(status)}`}
    >
      {status}
    </span>
  )
}
