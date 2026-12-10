import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { DeliverySeries, StatsSummary } from '../api/types'
import { jsonResponse, meAuthenticated, renderWithProviders } from '../test/helpers'
import { OverviewPage } from './OverviewPage'

const summaryFixture: StatsSummary = {
  window: '24h',
  events_received: 42,
  deliveries_by_status: {
    pending: 3,
    succeeded: 30,
    failed: 7,
    cancelled: 2,
  },
  delivery_success_rate: 0.81,
  endpoints_active: 2,
  endpoints_disabled: 0,
  pending_backlog: 5,
}

const summaryNullRate: StatsSummary = {
  ...summaryFixture,
  delivery_success_rate: null,
  events_received: 0,
  deliveries_by_status: {
    pending: 0,
    succeeded: 0,
    failed: 0,
    cancelled: 0,
  },
  pending_backlog: 0,
}

const deliveriesFixture: DeliverySeries = {
  window: '24h',
  bucket: 'hour',
  buckets: [
    {
      bucket: '2024-06-15T10:00:00Z',
      attempts: 10,
      successes: 8,
      p50_latency_ms: 40,
      p95_latency_ms: 120,
      failure_kinds: { none: 8, timeout: 2 },
    },
    {
      bucket: '2024-06-15T11:00:00Z',
      attempts: 4,
      successes: 4,
      p50_latency_ms: 30,
      p95_latency_ms: 90,
      failure_kinds: { none: 4 },
    },
  ],
}

const emptyDeliveries: DeliverySeries = {
  window: '24h',
  bucket: 'hour',
  buckets: [
    {
      bucket: '2024-06-15T10:00:00Z',
      attempts: 0,
      successes: 0,
      p50_latency_ms: 0,
      p95_latency_ms: 0,
      failure_kinds: {},
    },
  ],
}

function mockApi(options?: {
  summary?: StatsSummary | (() => StatsSummary)
  deliveries?: DeliverySeries | (() => DeliverySeries)
  summaryError?: boolean
  deliveriesError?: boolean
}) {
  vi.mocked(fetch).mockImplementation(async (input) => {
    const url = String(input)
    if (url.includes('/v1/me')) {
      return jsonResponse(200, meAuthenticated)
    }
    if (url.includes('/v1/stats/summary')) {
      if (options?.summaryError) {
        return jsonResponse(500, { error: { code: 'internal', message: 'stats unavailable' } })
      }
      const body =
        typeof options?.summary === 'function'
          ? options.summary()
          : (options?.summary ?? summaryFixture)
      return jsonResponse(200, body)
    }
    if (url.includes('/v1/stats/deliveries')) {
      if (options?.deliveriesError) {
        return jsonResponse(500, { error: { code: 'internal', message: 'series unavailable' } })
      }
      const body =
        typeof options?.deliveries === 'function'
          ? options.deliveries()
          : (options?.deliveries ?? deliveriesFixture)
      return jsonResponse(200, body)
    }
    return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
  })
}

function renderOverview(path = '/overview?window=24h') {
  return renderWithProviders(
    <Routes>
      <Route path="/overview" element={<OverviewPage />} />
    </Routes>,
    { initialEntries: [path] },
  )
}

describe('OverviewPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('renders summary card values', async () => {
    mockApi()
    renderOverview()

    expect(await screen.findByText('Events received')).toBeInTheDocument()
    const eventsCard = screen.getByText('Events received').parentElement!
    expect(within(eventsCard).getByText('42')).toBeInTheDocument()

    const succeededCard = screen.getByText('Succeeded').parentElement!
    expect(within(succeededCard).getByText('30')).toBeInTheDocument()

    const rateCard = screen.getByText('Delivery success rate').parentElement!
    expect(within(rateCard).getByText('81.0%')).toBeInTheDocument()

    const backlogCard = screen.getByText('Pending backlog').parentElement!
    expect(within(backlogCard).getByText('5')).toBeInTheDocument()

    expect(screen.getByText('timeout')).toBeInTheDocument()
  })

  it('shows an em dash when delivery success rate is null', async () => {
    mockApi({ summary: summaryNullRate, deliveries: emptyDeliveries })
    renderOverview()

    const rateLabel = await screen.findByText('Delivery success rate')
    const card = rateLabel.parentElement
    expect(card).not.toBeNull()
    expect(within(card!).getByText('—')).toBeInTheDocument()
  })

  it('updates the URL and refetches when the window changes', async () => {
    const user = userEvent.setup()
    mockApi()
    renderOverview('/overview?window=24h')

    await screen.findByText('Events received')

    const before = vi.mocked(fetch).mock.calls.length
    await user.click(screen.getByRole('button', { name: '7d' }))

    await waitFor(() => {
      expect(screen.getByRole('button', { name: '7d' })).toHaveAttribute('aria-pressed', 'true')
    })

    await waitFor(() => {
      const urls = vi.mocked(fetch).mock.calls.map(([input]) => String(input))
      expect(urls.some((u) => u.includes('window=7d'))).toBe(true)
    })
    expect(vi.mocked(fetch).mock.calls.length).toBeGreaterThan(before)
  })

  it('shows an error state with retry', async () => {
    const user = userEvent.setup()
    mockApi({ summaryError: true })
    renderOverview()

    expect(await screen.findByRole('alert')).toHaveTextContent('stats unavailable')

    mockApi()
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    expect(await screen.findByText('Events received')).toBeInTheDocument()
    expect(screen.getByText('42')).toBeInTheDocument()
  })

  it('shows an empty chart state when there are no attempts', async () => {
    mockApi({ deliveries: emptyDeliveries })
    renderOverview()

    expect(
      await screen.findByText('No delivery attempts in this window.'),
    ).toBeInTheDocument()
  })
})
