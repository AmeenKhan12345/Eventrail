import { screen, waitFor } from '@testing-library/react'
import { Navigate, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { AppLayout } from './components/AppLayout'
import { GuestRoute } from './components/GuestRoute'
import { ProtectedRoute } from './components/ProtectedRoute'
import { LoginPage } from './pages/LoginPage'
import { OverviewPage } from './pages/OverviewPage'
import { jsonResponse, meAuthenticated, renderWithProviders } from './test/helpers'

const emptyStats = {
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

function mockFetch(meBody: unknown = meAuthenticated) {
  vi.mocked(fetch).mockImplementation(async (input) => {
    const url = String(input)
    if (url.includes('/v1/me')) {
      return jsonResponse(
        meBody === null ? 401 : 200,
        meBody === null
          ? { error: { code: 'unauthorized', message: 'unauthorized' } }
          : meBody,
      )
    }
    if (url.includes('/v1/stats/summary')) {
      return jsonResponse(200, emptyStats.summary)
    }
    if (url.includes('/v1/stats/deliveries')) {
      return jsonResponse(200, emptyStats.deliveries)
    }
    return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
  })
}

function TestApp() {
  return (
    <Routes>
      <Route element={<GuestRoute />}>
        <Route path="/login" element={<LoginPage />} />
      </Route>
      <Route element={<ProtectedRoute />}>
        <Route element={<AppLayout />}>
          <Route path="/overview" element={<OverviewPage />} />
        </Route>
      </Route>
      <Route path="/" element={<Navigate to="/overview" replace />} />
    </Routes>
  )
}

describe('protected routing', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('redirects anonymous users from protected routes to /login', async () => {
    mockFetch(null)

    renderWithProviders(<TestApp />, { initialEntries: ['/overview'] })

    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('redirects authenticated users from /login to Overview', async () => {
    mockFetch()

    renderWithProviders(<TestApp />, { initialEntries: ['/login'] })

    expect(await screen.findByRole('heading', { name: 'Overview' })).toBeInTheDocument()
  })

  it('shows a neutral loading state instead of the login form while auth is pending', async () => {
    let resolveMe: ((value: Response) => void) | undefined
    vi.mocked(fetch).mockImplementation(
      () =>
        new Promise<Response>((resolve) => {
          resolveMe = resolve
        }),
    )

    renderWithProviders(<TestApp />, { initialEntries: ['/login'] })

    expect(screen.getByText('Loading…')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Log in' })).not.toBeInTheDocument()

    resolveMe?.(jsonResponse(401, { error: { code: 'unauthorized', message: 'unauthorized' } }))

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    })
  })
})
