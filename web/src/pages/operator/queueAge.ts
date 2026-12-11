/** Oldest due age is "healthy" below this many seconds. */
export const OLDEST_DUE_GREEN_MAX_SECONDS = 30

/** Oldest due age is "warn" below this many seconds (and at/above green max). */
export const OLDEST_DUE_AMBER_MAX_SECONDS = 5 * 60

export type OldestDueLevel = 'none' | 'green' | 'amber' | 'red'

export function oldestDueLevel(ageSeconds: number | null): OldestDueLevel {
  if (ageSeconds === null) {
    return 'none'
  }
  if (ageSeconds < OLDEST_DUE_GREEN_MAX_SECONDS) {
    return 'green'
  }
  if (ageSeconds < OLDEST_DUE_AMBER_MAX_SECONDS) {
    return 'amber'
  }
  return 'red'
}

export function formatOldestDueAge(ageSeconds: number | null): string {
  if (ageSeconds === null) {
    return 'No deliveries waiting'
  }
  const sec = Math.max(0, Math.floor(ageSeconds))
  if (sec < 60) {
    return `${sec}s`
  }
  const minutes = Math.floor(sec / 60)
  const rem = sec % 60
  if (minutes < 60) {
    return rem === 0 ? `${minutes}m` : `${minutes}m ${rem}s`
  }
  const hours = Math.floor(minutes / 60)
  const minRem = minutes % 60
  return minRem === 0 ? `${hours}h` : `${hours}h ${minRem}m`
}

export function oldestDueLevelClass(level: OldestDueLevel): string {
  switch (level) {
    case 'green':
      return 'bg-emerald-100 text-emerald-900 border-emerald-300'
    case 'amber':
      return 'bg-amber-100 text-amber-950 border-amber-300'
    case 'red':
      return 'bg-red-100 text-red-900 border-red-300'
    case 'none':
    default:
      return 'bg-stone-100 text-stone-700 border-stone-200'
  }
}
