import { describe, expect, it } from 'vitest'

import {
  OLDEST_DUE_AMBER_MAX_SECONDS,
  OLDEST_DUE_GREEN_MAX_SECONDS,
  formatOldestDueAge,
  oldestDueLevel,
} from './queueAge'

describe('oldestDueLevel', () => {
  it('returns none for null age', () => {
    expect(oldestDueLevel(null)).toBe('none')
  })

  it('is green strictly under the green threshold', () => {
    expect(oldestDueLevel(0)).toBe('green')
    expect(oldestDueLevel(OLDEST_DUE_GREEN_MAX_SECONDS - 0.001)).toBe('green')
  })

  it('turns amber at the green boundary', () => {
    expect(oldestDueLevel(OLDEST_DUE_GREEN_MAX_SECONDS)).toBe('amber')
    expect(oldestDueLevel(OLDEST_DUE_AMBER_MAX_SECONDS - 0.001)).toBe('amber')
  })

  it('turns red at the amber boundary', () => {
    expect(oldestDueLevel(OLDEST_DUE_AMBER_MAX_SECONDS)).toBe('red')
    expect(oldestDueLevel(OLDEST_DUE_AMBER_MAX_SECONDS + 1)).toBe('red')
  })
})

describe('formatOldestDueAge', () => {
  it('shows the empty-queue message for null', () => {
    expect(formatOldestDueAge(null)).toBe('No deliveries waiting')
  })

  it('formats seconds and minutes', () => {
    expect(formatOldestDueAge(12)).toBe('12s')
    expect(formatOldestDueAge(60)).toBe('1m')
    expect(formatOldestDueAge(65)).toBe('1m 5s')
  })
})
