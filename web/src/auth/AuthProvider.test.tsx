import { useQueryClient } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useEffect, useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { apiRequest, setUnauthorizedHandler } from '../api/client'
import { jsonResponse, meAuthenticated } from '../test/helpers'
import { AuthProvider, useAuth } from './AuthProvider'

function AuthProbe() {
  const { state, logout } = useAuth()
  return (
    <div>
      <div data-testid="status">{state.status}</div>
      {state.status === 'authenticated' ? (
        <div data-testid="email">{state.user.email}</div>
      ) : null}
      <button type="button" onClick={() => void logout()}>
        logout
      </button>
    </div>
  )
}

function LogoutCacheProbe() {
  const { state, logout } = useAuth()
  const queryClient = useQueryClient()
  const [seed, setSeed] = useState<'empty' | 'present' | 'cleared'>('empty')

  useEffect(() => {
    if (state.status === 'authenticated' && seed === 'empty') {
      queryClient.setQueryData(['extra'], { secret: 'tenant-data' })
      setSeed('present')
    }
  }, [state.status, queryClient, seed])

  return (
    <div>
      <div data-testid="status">{state.status}</div>
      <div data-testid="seed">{seed}</div>
      <button
        type="button"
        onClick={() => {
          void logout().then(() => {
            setSeed(queryClient.getQueryData(['extra']) === undefined ? 'cleared' : 'present')
          })
        }}
      >
        logout
      </button>
    </div>
  )
}

describe('AuthProvider', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    setUnauthorizedHandler(null)
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('treats a successful /v1/me as authenticated', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(200, meAuthenticated))

    render(
      <AuthProvider>
        <AuthProbe />
      </AuthProvider>,
    )

    expect(screen.getByTestId('status')).toHaveTextContent('loading')
    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('authenticated')
    })
    expect(screen.getByTestId('email')).toHaveTextContent('owner@example.com')
  })

  it('resets to anonymous when a later request returns 401', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(200, meAuthenticated))

    render(
      <AuthProvider>
        <AuthProbe />
      </AuthProvider>,
    )

    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('authenticated')
    })

    vi.mocked(fetch).mockResolvedValue(
      jsonResponse(401, { error: { code: 'unauthorized', message: 'unauthorized' } }),
    )
    await expect(apiRequest('/v1/endpoints')).rejects.toMatchObject({ status: 401 })

    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('anonymous')
    })
  })

  it('clears the query cache on logout and becomes anonymous', async () => {
    const user = userEvent.setup()
    let meCalls = 0
    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input)
      if (url.includes('/v1/me')) {
        meCalls += 1
        if (meCalls === 1) {
          return jsonResponse(200, meAuthenticated)
        }
        return jsonResponse(401, { error: { code: 'unauthorized', message: 'unauthorized' } })
      }
      if (url.includes('/v1/auth/logout')) {
        return new Response(null, { status: 204 })
      }
      return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
    })

    render(
      <AuthProvider>
        <LogoutCacheProbe />
      </AuthProvider>,
    )

    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('authenticated')
    })
    await waitFor(() => {
      expect(screen.getByTestId('seed')).toHaveTextContent('present')
    })

    await user.click(screen.getByRole('button', { name: 'logout' }))

    await waitFor(() => {
      expect(screen.getByTestId('seed')).toHaveTextContent('cleared')
    })
    await waitFor(() => {
      expect(screen.getByTestId('status')).toHaveTextContent('anonymous')
    })
  })
})
