import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { jsonResponse, renderWithProviders } from '../test/helpers'
import { SignupPage } from './SignupPage'

describe('SignupPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('validates fields on the client before calling the API', async () => {
    const user = userEvent.setup()
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse(401, { error: { code: 'unauthorized', message: 'unauthorized' } }),
    )

    renderWithProviders(
      <Routes>
        <Route path="/signup" element={<SignupPage />} />
      </Routes>,
      { initialEntries: ['/signup'] },
    )

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Sign up' })).toBeInTheDocument()
    })

    await user.type(screen.getByLabelText('Email'), 'not-an-email')
    await user.type(screen.getByLabelText('Password'), 'short')
    await user.click(screen.getByRole('button', { name: 'Sign up' }))

    expect(await screen.findByText('email is invalid')).toBeInTheDocument()
    expect(screen.getByText('password must be at least 10 characters')).toBeInTheDocument()
    expect(screen.getByText('tenant_name is required')).toBeInTheDocument()

    const postCalls = vi.mocked(fetch).mock.calls.filter(([, init]) => init?.method === 'POST')
    expect(postCalls).toHaveLength(0)
  })

  it('maps 409 to email already registered and 429 to Retry-After', async () => {
    const user = userEvent.setup()
    let signupCalls = 0
    vi.mocked(fetch).mockImplementation(async (input, init) => {
      const url = String(input)
      if (url.includes('/v1/me')) {
        return jsonResponse(401, { error: { code: 'unauthorized', message: 'unauthorized' } })
      }
      if (url.includes('/v1/auth/signup') && init?.method === 'POST') {
        signupCalls += 1
        if (signupCalls === 1) {
          return jsonResponse(409, { error: { code: 'conflict', message: 'email already registered' } })
        }
        return jsonResponse(
          429,
          { error: { code: 'rate_limited', message: 'too many attempts' } },
          { 'Retry-After': '42' },
        )
      }
      return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
    })

    renderWithProviders(
      <Routes>
        <Route path="/signup" element={<SignupPage />} />
      </Routes>,
      { initialEntries: ['/signup'] },
    )

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Sign up' })).toBeInTheDocument()
    })

    await user.type(screen.getByLabelText('Tenant name'), 'Acme')
    await user.type(screen.getByLabelText('Email'), 'owner@example.com')
    await user.type(screen.getByLabelText('Password'), 'password123')
    await user.click(screen.getByRole('button', { name: 'Sign up' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('email already registered')

    await user.click(screen.getByRole('button', { name: 'Sign up' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Too many attempts. Try again in 42 seconds.',
    )
  })

  it('uses new-password autocomplete for the password field', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse(401, { error: { code: 'unauthorized', message: 'unauthorized' } }),
    )

    renderWithProviders(
      <Routes>
        <Route path="/signup" element={<SignupPage />} />
      </Routes>,
      { initialEntries: ['/signup'] },
    )

    await waitFor(() => {
      expect(screen.getByLabelText('Password')).toHaveAttribute('autocomplete', 'new-password')
    })
  })
})
