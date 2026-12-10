import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Delivery, DeliveryDetail } from '../api/types'
import { jsonResponse, meAuthenticated, renderWithProviders } from '../test/helpers'
import { DeliveriesPage } from './DeliveriesPage'

const baseDelivery: Delivery = {
  id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
  event_id: 'eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee',
  endpoint_id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
  status: 'pending',
  attempt_count: 1,
  attempts_base: 0,
  next_attempt_at: '2024-06-15T12:00:00Z',
  created_at: '2024-06-15T11:00:00Z',
  updated_at: '2024-06-15T11:00:00Z',
  completed_at: null,
  event_type: 'order.created',
  endpoint_url: 'https://hooks.example/a',
  endpoint_is_active: true,
  endpoint_deleted: false,
}

const page2Delivery: Delivery = {
  ...baseDelivery,
  id: 'cccccccc-cccc-cccc-cccc-cccccccccccc',
  event_type: 'invoice.paid',
  status: 'succeeded',
  completed_at: '2024-06-15T11:30:00Z',
}

function detailFor(delivery: Delivery, overrides: Partial<DeliveryDetail> = {}): DeliveryDetail {
  return {
    ...delivery,
    attempts: [
      {
        attempt_number: 1,
        status_code: 500,
        latency_ms: 12,
        failure_kind: 'non_2xx',
        error_text: 'status 500',
        response_excerpt: '<img src=x onerror=alert(1)><b>boom</b>',
        created_at: '2024-06-15T11:01:00Z',
      },
    ],
    ...overrides,
  }
}

function mockApi(options?: {
  listPages?: Array<{ data: Delivery[]; next_cursor?: string }>
  detail?: DeliveryDetail | (() => DeliveryDetail)
  cancelStatus?: number
  cancelMessage?: string
  replayStatus?: number
  replayMessage?: string
}) {
  let listCalls = 0
  const pages = options?.listPages ?? [
    { data: [baseDelivery], next_cursor: 'cursor-2' },
    { data: [page2Delivery] },
  ]

  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const url = String(input)
    const method = (init?.method ?? 'GET').toUpperCase()

    if (url.includes('/v1/me')) {
      return jsonResponse(200, meAuthenticated)
    }
    if (url.includes('/v1/endpoints') && method === 'GET') {
      return jsonResponse(200, {
        data: [
          {
            id: baseDelivery.endpoint_id,
            tenant_id: meAuthenticated.tenant.id,
            url: 'https://hooks.example/a',
            description: '',
            is_active: true,
            disabled_reason: null,
            disabled_at: null,
            failing_since: null,
            consecutive_failures: 0,
            event_types: [],
            created_at: '2024-01-01T00:00:00Z',
            updated_at: '2024-01-01T00:00:00Z',
          },
        ],
      })
    }
    if (url.includes('/cancel') && method === 'POST') {
      const status = options?.cancelStatus ?? 204
      if (status === 204) {
        return new Response(null, { status: 204 })
      }
      return jsonResponse(status, {
        error: { code: 'conflict', message: options?.cancelMessage ?? 'delivery is not pending' },
      })
    }
    if (url.includes('/replay') && method === 'POST') {
      const status = options?.replayStatus ?? 204
      if (status === 204) {
        return new Response(null, { status: 204 })
      }
      return jsonResponse(status, {
        error: {
          code: 'conflict',
          message: options?.replayMessage ?? 'endpoint is not active',
        },
      })
    }
    if (url.match(/\/v1\/deliveries\/[0-9a-f-]{36}/) && method === 'GET') {
      const body =
        typeof options?.detail === 'function'
          ? options.detail()
          : (options?.detail ?? detailFor(baseDelivery))
      return jsonResponse(200, body)
    }
    if (url.includes('/v1/deliveries') && method === 'GET') {
      const page = pages[Math.min(listCalls, pages.length - 1)]!
      listCalls += 1
      return jsonResponse(200, page)
    }
    return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
  })
}

function renderDeliveries(path = '/deliveries') {
  return renderWithProviders(
    <Routes>
      <Route path="/deliveries" element={<DeliveriesPage />} />
      <Route path="/deliveries/:deliveryId" element={<DeliveriesPage />} />
    </Routes>,
    { initialEntries: [path] },
  )
}

describe('DeliveriesPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('round-trips filters through the URL and refetches', async () => {
    const user = userEvent.setup()
    mockApi()
    renderDeliveries('/deliveries')

    await screen.findByText('order.created')

    await user.selectOptions(screen.getByLabelText('Status'), 'failed')
    await waitFor(() => {
      expect(screen.getByLabelText('Status')).toHaveValue('failed')
    })
    await waitFor(() => {
      const urls = vi.mocked(fetch).mock.calls.map(([input]) => String(input))
      expect(urls.some((u) => u.includes('status=failed'))).toBe(true)
    })

    await user.selectOptions(screen.getByLabelText('Endpoint'), baseDelivery.endpoint_id)
    await waitFor(() => {
      const urls = vi.mocked(fetch).mock.calls.map(([input]) => String(input))
      expect(urls.some((u) => u.includes(`endpoint_id=${baseDelivery.endpoint_id}`))).toBe(
        true,
      )
    })
  })

  it('appends rows when Load more is clicked', async () => {
    const user = userEvent.setup()
    mockApi()
    renderDeliveries()

    expect(await screen.findByText('order.created')).toBeInTheDocument()
    expect(screen.queryByText('invoice.paid')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Load more' }))
    expect(await screen.findByText('invoice.paid')).toBeInTheDocument()
    expect(screen.getByText('order.created')).toBeInTheDocument()
  })

  it('shows cancel only for pending deliveries', async () => {
    mockApi({ detail: detailFor(baseDelivery) })
    renderDeliveries(`/deliveries/${baseDelivery.id}`)

    expect(await screen.findByRole('button', { name: 'Cancel' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Replay' })).not.toBeInTheDocument()
  })

  it('shows replay only for finished deliveries', async () => {
    mockApi({
      detail: detailFor({
        ...baseDelivery,
        status: 'failed',
        completed_at: '2024-06-15T12:00:00Z',
      }),
    })
    renderDeliveries(`/deliveries/${baseDelivery.id}`)

    expect(await screen.findByRole('button', { name: 'Replay' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument()
  })

  it('displays 409 messages from cancel/replay', async () => {
    const user = userEvent.setup()
    mockApi({
      detail: detailFor(baseDelivery),
      cancelStatus: 409,
      cancelMessage: 'delivery is not pending',
    })
    renderDeliveries(`/deliveries/${baseDelivery.id}`)

    await user.click(await screen.findByRole('button', { name: 'Cancel' }))
    const dialog = await screen.findByRole('dialog', { name: 'Cancel delivery?' })
    await user.click(within(dialog).getByRole('button', { name: 'Cancel delivery' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('delivery is not pending')
  })

  it('renders response excerpts containing HTML as literal text', async () => {
    mockApi({ detail: detailFor(baseDelivery) })
    const { container } = renderDeliveries(`/deliveries/${baseDelivery.id}`)

    const pre = await screen.findByText(/onerror=alert\(1\)/)
    expect(pre.tagName).toBe('PRE')
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('b')).toBeNull()
  })
})

describe('DeliveryDetailPanel polling', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
    vi.useFakeTimers({ shouldAdvanceTime: true })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('polls pending detail and stops after status changes', async () => {
    let detailCalls = 0
    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input)
      if (url.includes('/v1/me')) {
        return jsonResponse(200, meAuthenticated)
      }
      if (url.includes('/v1/endpoints')) {
        return jsonResponse(200, { data: [] })
      }
      if (url.includes('/v1/deliveries?')) {
        return jsonResponse(200, { data: [baseDelivery] })
      }
      if (url.includes(`/v1/deliveries/${baseDelivery.id}`)) {
        detailCalls += 1
        if (detailCalls >= 3) {
          return jsonResponse(
            200,
            detailFor({
              ...baseDelivery,
              status: 'succeeded',
              completed_at: '2024-06-15T12:05:00Z',
            }),
          )
        }
        return jsonResponse(200, detailFor(baseDelivery))
      }
      return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
    })

    renderDeliveries(`/deliveries/${baseDelivery.id}`)

    expect(await screen.findByRole('button', { name: 'Cancel' })).toBeInTheDocument()
    const afterFirst = detailCalls

    await vi.advanceTimersByTimeAsync(5_000)
    await waitFor(() => {
      expect(detailCalls).toBeGreaterThan(afterFirst)
    })

    await vi.advanceTimersByTimeAsync(5_000)
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Replay' })).toBeInTheDocument()
    })

    const afterSuccess = detailCalls
    await vi.advanceTimersByTimeAsync(10_000)
    expect(detailCalls).toBe(afterSuccess)
  })
})
