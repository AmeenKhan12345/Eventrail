import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Navigate, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { AppLayout } from '../../components/AppLayout'
import { OperatorRoute } from '../../components/OperatorRoute'
import { ProtectedRoute } from '../../components/ProtectedRoute'
import {
  jsonResponse,
  meAuthenticated,
  renderWithProviders,
} from '../../test/helpers'
import { OverviewPage } from '../OverviewPage'
import { OperatorTenantsPage } from './OperatorTenantsPage'
import { PlatformSummaryPage } from './PlatformSummaryPage'
import { QueueHealthPage } from './QueueHealthPage'

const meOperator = {
  ...meAuthenticated,
  is_operator: true,
  user: {
    ...meAuthenticated.user,
    is_operator: true,
  },
}

const emptyOverview = {
  summary: {
    window: '24h',
    events_received: 0,
    deliveries_by_status: {
      pending: 0,
      succeeded: 0,
      failed: 0,
      cancelled: 0,
    },
    delivery_success_rate: null,
    endpoints_active: 0,
    endpoints_disabled: 0,
    pending_backlog: 0,
  },
  deliveries: {
    window: '24h',
    bucket: 'hour',
    buckets: [],
  },
}

const queueFixture = {
  pending_due: 3,
  in_flight: 1,
  pending_scheduled: 8,
  oldest_due_age_seconds: 12,
  failed_last_24h: 2,
  attempts_last_5m: 40,
  top_tenants_by_due: [
    { tenant_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', due_count: 3 },
  ],
}

const summaryFixture = {
  window: '7d',
  tenant_count: 4,
  events_received: 100,
  deliveries_by_status: {
    pending: 1,
    succeeded: 80,
    failed: 10,
    cancelled: 9,
  },
  delivery_success_rate: null,
}

const tenantsPage1 = {
  data: Array.from({ length: 20 }, (_, i) => ({
    id: `00000000-0000-0000-0000-0000000000${String(i).padStart(2, '0')}`,
    name: `Tenant ${i}`,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  })),
}

const tenantsPage2 = {
  data: [
    {
      id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
      name: 'Last Tenant',
      created_at: '2024-02-01T00:00:00Z',
      updated_at: '2024-02-01T00:00:00Z',
    },
  ],
}

function mockApi(options?: {
  me?: unknown
  queue?: unknown
  summary?: unknown
  tenants?: (url: string) => unknown
}) {
  vi.mocked(fetch).mockImplementation(async (input) => {
    const url = String(input)
    if (url.includes('/v1/me')) {
      const me = options?.me ?? meOperator
      return jsonResponse(
        me === null ? 401 : 200,
        me === null
          ? { error: { code: 'unauthorized', message: 'unauthorized' } }
          : me,
      )
    }
    if (url.includes('/v1/operator/stats/queue')) {
      return jsonResponse(200, options?.queue ?? queueFixture)
    }
    if (url.includes('/v1/operator/stats/summary')) {
      return jsonResponse(200, options?.summary ?? summaryFixture)
    }
    if (url.includes('/v1/tenants')) {
      const body = options?.tenants?.(url) ?? { data: [] }
      return jsonResponse(200, body)
    }
    if (url.includes('/v1/stats/summary')) {
      return jsonResponse(200, emptyOverview.summary)
    }
    if (url.includes('/v1/stats/deliveries')) {
      return jsonResponse(200, emptyOverview.deliveries)
    }
    return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
  })
}

function OperatorApp() {
  return (
    <Routes>
      <Route element={<ProtectedRoute />}>
        <Route element={<AppLayout />}>
          <Route path="/overview" element={<OverviewPage />} />
          <Route element={<OperatorRoute />}>
            <Route path="/operator" element={<Navigate to="/operator/queue" replace />} />
            <Route path="/operator/queue" element={<QueueHealthPage />} />
            <Route path="/operator/summary" element={<PlatformSummaryPage />} />
            <Route path="/operator/tenants" element={<OperatorTenantsPage />} />
          </Route>
        </Route>
      </Route>
    </Routes>
  )
}

describe('operator sidebar and redirect', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('hides Operator nav when is_operator is false', async () => {
    mockApi({ me: meAuthenticated })
    renderWithProviders(<OperatorApp />, { initialEntries: ['/overview'] })
    expect(await screen.findByRole('heading', { name: 'Overview' })).toBeInTheDocument()
    expect(screen.queryByText('Operator')).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Queue Health' })).not.toBeInTheDocument()
  })

  it('shows Operator nav when is_operator is true', async () => {
    mockApi()
    renderWithProviders(<OperatorApp />, { initialEntries: ['/overview'] })
    expect(await screen.findByText('Operator')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Queue Health' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Platform Summary' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Tenants' })).toBeInTheDocument()
  })

  it('redirects non-operators from /operator routes to Overview', async () => {
    mockApi({ me: meAuthenticated })
    renderWithProviders(<OperatorApp />, { initialEntries: ['/operator/queue'] })
    expect(await screen.findByRole('heading', { name: 'Overview' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Queue Health' })).not.toBeInTheDocument()
  })
})

describe('Queue Health', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('renders queue cards and oldest-due indicator', async () => {
    mockApi()
    renderWithProviders(<OperatorApp />, { initialEntries: ['/operator/queue'] })
    expect(await screen.findByRole('heading', { name: 'Queue Health' })).toBeInTheDocument()
    expect(await screen.findByText('Due now')).toBeInTheDocument()
    expect(screen.getByText('In flight')).toBeInTheDocument()
    expect(screen.getByText('Scheduled')).toBeInTheDocument()
    expect(screen.getByText('Failed (24h)')).toBeInTheDocument()
    expect(screen.getByText('Attempts (5m)')).toBeInTheDocument()
    const indicator = screen.getByTestId('oldest-due-indicator')
    expect(indicator).toHaveAttribute('data-level', 'green')
    expect(within(indicator).getByText('12s')).toBeInTheDocument()
    expect(screen.getByText('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa')).toBeInTheDocument()
  })

  it('shows empty message when oldest due age is null', async () => {
    mockApi({
      queue: { ...queueFixture, oldest_due_age_seconds: null, top_tenants_by_due: [] },
    })
    renderWithProviders(<OperatorApp />, { initialEntries: ['/operator/queue'] })
    const indicator = await screen.findByTestId('oldest-due-indicator')
    expect(indicator).toHaveAttribute('data-level', 'none')
    expect(within(indicator).getByText('No deliveries waiting')).toBeInTheDocument()
  })
})

describe('Platform Summary', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('keeps the summary window in the URL', async () => {
    mockApi({
      summary: { ...summaryFixture, window: '24h', delivery_success_rate: 0.9 },
    })
    const user = userEvent.setup()
    renderWithProviders(<OperatorApp />, {
      initialEntries: ['/operator/summary?window=24h'],
    })
    expect(await screen.findByRole('heading', { name: 'Platform Summary' })).toBeInTheDocument()
    expect(await screen.findByText('90.0%')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '7d' }))
    await waitFor(() => {
      const calls = vi.mocked(fetch).mock.calls.map((c) => String(c[0]))
      expect(calls.some((u) => u.includes('/v1/operator/stats/summary?window=7d'))).toBe(
        true,
      )
    })
    expect(screen.getByRole('button', { name: '7d' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
  })

  it('shows an em dash when success rate is null', async () => {
    mockApi({ summary: { ...summaryFixture, delivery_success_rate: null } })
    renderWithProviders(<OperatorApp />, { initialEntries: ['/operator/summary'] })
    expect(await screen.findByText('Success rate')).toBeInTheDocument()
    expect(screen.getByText('—')).toBeInTheDocument()
  })
})

describe('Operator Tenants paging', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('pages with limit/offset in the request URL', async () => {
    mockApi({
      tenants: (url) => {
        if (url.includes('offset=20')) {
          return tenantsPage2
        }
        return tenantsPage1
      },
    })
    const user = userEvent.setup()
    renderWithProviders(<OperatorApp />, { initialEntries: ['/operator/tenants'] })

    expect(await screen.findByText('Tenant 0')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled()

    await user.click(screen.getByRole('button', { name: 'Next' }))
    expect(await screen.findByText('Last Tenant')).toBeInTheDocument()
    await waitFor(() => {
      const calls = vi.mocked(fetch).mock.calls.map((c) => String(c[0]))
      expect(
        calls.some(
          (u) =>
            u.includes('/v1/tenants?') &&
            u.includes('limit=20') &&
            u.includes('offset=20'),
        ),
      ).toBe(true)
    })

    await user.click(screen.getByRole('button', { name: 'Previous' }))
    expect(await screen.findByText('Tenant 0')).toBeInTheDocument()
  })
})
