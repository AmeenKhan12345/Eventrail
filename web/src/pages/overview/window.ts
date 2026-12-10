import type { StatsWindow } from '../../api/types'

export const STATS_WINDOWS: readonly StatsWindow[] = ['1h', '24h', '7d', '30d']

export const DEFAULT_STATS_WINDOW: StatsWindow = '24h'

export function parseStatsWindow(raw: string | null): StatsWindow {
  if (raw && (STATS_WINDOWS as readonly string[]).includes(raw)) {
    return raw as StatsWindow
  }
  return DEFAULT_STATS_WINDOW
}
