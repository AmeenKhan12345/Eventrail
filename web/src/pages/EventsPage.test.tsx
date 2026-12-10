import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { jsonResponse, meAuthenticated, renderWithProviders } from '../test/helpers'
import { EventsPage } from './EventsPage'
import { validateJsonObjectPayload } from './events/SendTestEventDialog'

function mockEventsApi(options?: { createStatus?: number; createMessage?: string }) {
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const url = String(input)
    const method = (init?.method ?? 'GET').toUpperCase()

    if (url.includes('/v1/me')) {
      return jsonResponse(200, meAuthenticated)
    }
    if (url.includes('/v1/events') && method === 'POST') {
      const status = options?.createStatus ?? 201
      if (status >= 400) {
        return jsonResponse(status, {
          error: {
            code: 'invalid_input',
            message: options?.createMessage ?? 'payload must be a json object',
          },
        })
      }
      return jsonResponse(201, {
        id: 'eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee',
        type: 'order.created',
        created_at: '2024-06-15T12:00:00Z',
        deliveries_created: 2,
      })
    }
    if (url.includes('/v1/events') && method === 'GET') {
      return jsonResponse(200, {
        data: [
          {
            id: 'eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee',
            type: 'order.created',
            created_at: '2024-06-15T12:00:00Z',
            data: { hello: 'world' },
          },
        ],
      })
    }
    return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
  })
}

function renderEvents(path = '/events') {
  return renderWithProviders(
    <Routes>
      <Route path="/events" element={<EventsPage />} />
      <Route path="/events/:eventId" element={<div>event detail</div>} />
    </Routes>,
    { initialEntries: [path] },
  )
}

describe('EventsPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('round-trips the type filter through the URL', async () => {
    const user = userEvent.setup()
    mockEventsApi()
    renderEvents('/events')

    await screen.findByText('order.created')
    const input = screen.getByLabelText('Type filter')
    await user.clear(input)
    await user.type(input, 'invoice.paid')

    await waitFor(() => {
      expect(input).toHaveValue('invoice.paid')
    })
    await waitFor(() => {
      const urls = vi.mocked(fetch).mock.calls.map(([u]) => String(u))
      expect(urls.some((u) => u.includes('type=invoice.paid'))).toBe(true)
    })
  })

  it('validates test event payload on the client', async () => {
    const user = userEvent.setup()
    mockEventsApi()
    renderEvents()

    await user.click(await screen.findByRole('button', { name: 'Send test event' }))
    const payload = screen.getByLabelText('Payload (JSON object)')
    fireEvent.change(payload, { target: { value: '[1,2,3]' } })
    await user.click(screen.getByRole('button', { name: 'Send' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'payload must be a json object',
    )
    const posts = vi.mocked(fetch).mock.calls.filter(([, init]) => init?.method === 'POST')
    expect(posts).toHaveLength(0)
  })

  it('shows event id and deliveries created after a successful send', async () => {
    const user = userEvent.setup()
    mockEventsApi()
    renderEvents()

    await user.click(await screen.findByRole('button', { name: 'Send test event' }))
    await user.click(screen.getByRole('button', { name: 'Send' }))

    expect(await screen.findByText(/Created event/)).toBeInTheDocument()
    expect(screen.getByText(/2 deliveries/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Open event' })).toHaveAttribute(
      'href',
      '/events/eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee',
    )
  })

  it('surfaces 400 messages from the API', async () => {
    const user = userEvent.setup()
    mockEventsApi({ createStatus: 400, createMessage: 'event type is invalid' })
    renderEvents()

    await user.click(await screen.findByRole('button', { name: 'Send test event' }))
    await user.clear(screen.getByLabelText('Event type'))
    await user.type(screen.getByLabelText('Event type'), 'order.created')
    await user.click(screen.getByRole('button', { name: 'Send' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('event type is invalid')
  })
})

describe('validateJsonObjectPayload', () => {
  it('rejects arrays, invalid json, and oversized bodies', () => {
    expect(validateJsonObjectPayload('[1]').error).toBe('payload must be a json object')
    expect(validateJsonObjectPayload('{').error).toBe('invalid json')
    expect(validateJsonObjectPayload('{"a":1}').value).toEqual({ a: 1 })
    const big = `{"x":"${'a'.repeat(300_000)}"}`
    expect(validateJsonObjectPayload(big).error).toBe('body too large')
  })
})
