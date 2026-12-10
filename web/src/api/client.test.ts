import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { apiGet, apiRequest, setUnauthorizedHandler } from './client'

describe('api client', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    setUnauthorizedHandler(null)
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('sends credentials and X-Requested-With on every request', async () => {
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    )

    await apiGet('/v1/me')

    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [, init] = fetchMock.mock.calls[0]!
    expect(init?.credentials).toBe('same-origin')
    expect(new Headers(init?.headers).get('X-Requested-With')).toBe('eventrail')
  })

  it('calls the unauthorized handler on 401', async () => {
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)

    vi.mocked(fetch).mockResolvedValue(
      new Response(JSON.stringify({ error: { code: 'unauthorized', message: 'unauthorized' } }), {
        status: 401,
        headers: { 'Content-Type': 'application/json' },
      }),
    )

    await expect(apiRequest('/v1/endpoints')).rejects.toMatchObject({ status: 401 })
    expect(onUnauthorized).toHaveBeenCalledTimes(1)
  })
})
