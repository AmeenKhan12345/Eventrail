import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Endpoint, EndpointStat } from '../api/types'
import { jsonResponse, meAuthenticated, renderWithProviders } from '../test/helpers'
import { EndpointsPage } from './EndpointsPage'

const endpointFixture: Endpoint = {
  id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
  tenant_id: '11111111-1111-1111-1111-111111111111',
  url: 'https://hooks.example/a',
  description: 'Orders',
  is_active: true,
  disabled_reason: null,
  disabled_at: null,
  failing_since: null,
  consecutive_failures: 0,
  event_types: ['order.created'],
  created_at: '2024-01-01T00:00:00Z',
  updated_at: '2024-01-01T00:00:00Z',
}

const failingStat: EndpointStat = {
  endpoint_id: endpointFixture.id,
  url: endpointFixture.url,
  is_active: true,
  disabled_reason: null,
  failing_since: null,
  consecutive_failures: 2,
  attempts: 10,
  successes: 7,
  success_rate: 0.7,
  last_success_at: '2024-06-01T12:00:00Z',
  last_failure_at: '2024-06-01T13:00:00Z',
  p95_latency_ms: 120,
}

function mockEndpointsApi(options?: {
  list?: Endpoint[]
  stats?: EndpointStat[]
  create?: (body: unknown) => Response
  patch?: (id: string, body: unknown) => Response
  replay?: Response
}) {
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const url = String(input)
    const method = (init?.method ?? 'GET').toUpperCase()

    if (url.includes('/v1/me')) {
      return jsonResponse(200, meAuthenticated)
    }
    if (url.includes('/v1/stats/endpoints')) {
      return jsonResponse(200, {
        window: '24h',
        endpoints: options?.stats ?? [failingStat],
      })
    }
    if (url.match(/\/v1\/endpoints\/[^/]+\/replay-failed/) && method === 'POST') {
      return (
        options?.replay ??
        jsonResponse(200, { replayed: 12, has_more: true })
      )
    }
    if (url.match(/\/v1\/endpoints\/[^/]+\/rotate-secret/) && method === 'POST') {
      return jsonResponse(200, {
        ...endpointFixture,
        secret: 'new-secret',
        warning: 'This secret will not be shown again.',
      })
    }
    if (url.includes('/v1/endpoints/') && method === 'PATCH') {
      const id = url.split('/v1/endpoints/')[1]!.split('?')[0]!
      const body = init?.body ? JSON.parse(String(init.body)) : {}
      if (options?.patch) {
        return options.patch(id, body)
      }
      return jsonResponse(200, {
        ...endpointFixture,
        ...body,
        id,
        is_active: body.is_active ?? endpointFixture.is_active,
        disabled_reason: body.is_active === false ? 'manual' : null,
      })
    }
    if (url.includes('/v1/endpoints/') && method === 'DELETE') {
      return new Response(null, { status: 204 })
    }
    if (url.includes('/v1/endpoints') && method === 'POST') {
      const body = init?.body ? JSON.parse(String(init.body)) : {}
      if (options?.create) {
        return options.create(body)
      }
      return jsonResponse(201, {
        ...endpointFixture,
        url: body.url,
        description: body.description,
        event_types: body.event_types,
        secret: 'one-time-secret',
        warning: 'This secret will not be shown again.',
      })
    }
    if (url.includes('/v1/endpoints') && method === 'GET') {
      return jsonResponse(200, { data: options?.list ?? [endpointFixture] })
    }
    return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
  })
}

function renderPage() {
  return renderWithProviders(
    <Routes>
      <Route path="/endpoints" element={<EndpointsPage />} />
    </Routes>,
    { initialEntries: ['/endpoints'] },
  )
}

describe('EndpointsPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('opens SecretModal after creating an endpoint', async () => {
    const user = userEvent.setup()
    mockEndpointsApi({ list: [] })
    renderPage()

    await user.click(
      await screen.findByRole('button', { name: 'Create your first endpoint' }),
    )
    await user.type(screen.getByLabelText('URL'), 'https://hooks.example/new')
    await user.click(screen.getByRole('button', { name: 'Create' }))

    expect(await screen.findByRole('dialog', { name: 'Signing secret' })).toBeInTheDocument()
    expect(screen.getByDisplayValue('one-time-secret')).toBeInTheDocument()
  })

  it('validates event type tags on the client', async () => {
    const user = userEvent.setup()
    mockEndpointsApi({ list: [] })
    renderPage()

    await user.click(
      await screen.findByRole('button', { name: 'Create your first endpoint' }),
    )
    const tagInput = screen.getByPlaceholderText('All events if empty')
    await user.type(tagInput, 'BAD TYPE{Enter}')

    expect(await screen.findByText('event type is invalid')).toBeInTheDocument()
  })

  it('shows 409 and 400 errors inline on create', async () => {
    const user = userEvent.setup()
    let calls = 0
    mockEndpointsApi({
      list: [],
      create: () => {
        calls += 1
        if (calls === 1) {
          return jsonResponse(409, {
            error: { code: 'conflict', message: 'url already exists' },
          })
        }
        return jsonResponse(400, {
          error: { code: 'invalid_input', message: 'url scheme must be https' },
        })
      },
    })
    renderPage()

    await user.click(
      await screen.findByRole('button', { name: 'Create your first endpoint' }),
    )
    await user.type(screen.getByLabelText('URL'), 'https://hooks.example/dup')
    await user.click(screen.getByRole('button', { name: 'Create' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('url already exists')

    await user.click(screen.getByRole('button', { name: 'Create' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('url scheme must be https')
  })

  it('asks for confirmation before disabling', async () => {
    const user = userEvent.setup()
    mockEndpointsApi()
    renderPage()

    await screen.findByText('https://hooks.example/a')
    await user.click(screen.getByRole('button', { name: 'Disable' }))

    const dialog = await screen.findByRole('dialog', { name: 'Disable endpoint?' })
    expect(dialog).toBeInTheDocument()

    const patchBefore = vi.mocked(fetch).mock.calls.filter(
      ([, init]) => (init?.method ?? '').toUpperCase() === 'PATCH',
    ).length
    expect(patchBefore).toBe(0)

    await user.click(within(dialog).getByRole('button', { name: 'Disable' }))
    await waitFor(() => {
      const patches = vi.mocked(fetch).mock.calls.filter(
        ([, init]) => (init?.method ?? '').toUpperCase() === 'PATCH',
      )
      expect(patches.length).toBeGreaterThan(0)
    })
  })

  it('reports replayed count and has_more', async () => {
    const user = userEvent.setup()
    mockEndpointsApi()
    renderPage()

    await screen.findByText('https://hooks.example/a')
    await user.click(screen.getByRole('button', { name: 'Replay failed deliveries' }))

    expect(await screen.findByRole('status')).toHaveTextContent('Replayed 12')
    expect(screen.getByRole('status')).toHaveTextContent('run this again')
  })
})
