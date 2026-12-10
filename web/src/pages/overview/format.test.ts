import { describe, expect, it } from 'vitest'

import {
  aggregateFailureKinds,
  formatBucketLabel,
  formatSuccessRate,
  totalAttempts,
} from './format'

describe('overview formatters', () => {
  it('shows an em dash for a null success rate', () => {
    expect(formatSuccessRate(null)).toBe('—')
    expect(formatSuccessRate(0.5)).toBe('50.0%')
    expect(formatSuccessRate(0)).toBe('0.0%')
  })

  it('formats hourly and daily bucket labels', () => {
    const iso = '2024-06-15T14:00:00.000Z'
    const hour = formatBucketLabel(iso, 'hour')
    const day = formatBucketLabel(iso, 'day')
    expect(hour).toMatch(/\d{1,2}:\d{2}/)
    expect(day.length).toBeGreaterThan(0)
    expect(day).not.toEqual(hour)
  })

  it('aggregates failure kinds and skips none', () => {
    const kinds = aggregateFailureKinds([
      {
        bucket: '2024-01-01T00:00:00Z',
        attempts: 3,
        successes: 1,
        p50_latency_ms: 10,
        p95_latency_ms: 20,
        failure_kinds: { none: 1, timeout: 2 },
      },
      {
        bucket: '2024-01-01T01:00:00Z',
        attempts: 1,
        successes: 0,
        p50_latency_ms: 0,
        p95_latency_ms: 0,
        failure_kinds: { timeout: 1, http_4xx: 1 },
      },
    ])
    expect(kinds).toEqual([
      { kind: 'timeout', count: 3 },
      { kind: 'http_4xx', count: 1 },
    ])
  })

  it('sums attempts across buckets', () => {
    expect(
      totalAttempts([
        {
          bucket: 'a',
          attempts: 0,
          successes: 0,
          p50_latency_ms: 0,
          p95_latency_ms: 0,
          failure_kinds: {},
        },
        {
          bucket: 'b',
          attempts: 4,
          successes: 2,
          p50_latency_ms: 0,
          p95_latency_ms: 0,
          failure_kinds: {},
        },
      ]),
    ).toBe(4)
  })
})
