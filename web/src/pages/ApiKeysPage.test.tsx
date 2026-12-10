import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { ApiKey } from '../api/types'
import { jsonResponse, meAuthenticated, renderWithProviders } from '../test/helpers'
import { ApiKeysPage } from './ApiKeysPage'

const activeKey: ApiKey = {
  id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
  name: 'CI',
  key_prefix: 'erk_live_abcd',
  created_at: '2024-01-01T00:00:00Z',
  revoked_at: null,
}

const revokedKey: ApiKey = {
  id: 'cccccccc-cccc-cccc-cccc-cccccccccccc',
  name: 'Old',
  key_prefix: 'erk_live_old1',
  created_at: '2023-01-01T00:00:00Z',
  revoked_at: '2023-06-01T00:00:00Z',
}

const FULL_KEY = 'erk_live_abcdFULLSECRETNEVERINLIST'

function mockKeysApi(list: ApiKey[] = [activeKey, revokedKey]) {
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const url = String(input)
    const method = (init?.method ?? 'GET').toUpperCase()

    if (url.includes('/v1/me')) {
      return jsonResponse(200, meAuthenticated)
    }
    if (url.includes('/v1/api-keys') && method === 'POST') {
      const body = init?.body ? JSON.parse(String(init.body)) : {}
      return jsonResponse(201, {
        id: 'dddddddd-dddd-dddd-dddd-dddddddddddd',
        name: body.name ?? '',
        key_prefix: 'erk_live_abcd',
        created_at: '2024-06-01T00:00:00Z',
        revoked_at: null,
        api_key: FULL_KEY,
        warning: 'This key will not be shown again.',
      })
    }
    if (url.includes('/v1/api-keys/') && method === 'DELETE') {
      return new Response(null, { status: 204 })
    }
    if (url.includes('/v1/api-keys') && method === 'GET') {
      return jsonResponse(200, { data: list })
    }
    return jsonResponse(404, { error: { code: 'not_found', message: 'missing' } })
  })
}

function renderPage() {
  return renderWithProviders(
    <Routes>
      <Route path="/api-keys" element={<ApiKeysPage />} />
    </Routes>,
    { initialEntries: ['/api-keys'] },
  )
}

describe('ApiKeysPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('shows plaintext only in the create modal, never in the list', async () => {
    const user = userEvent.setup()
    mockKeysApi()
    renderPage()

    expect(await screen.findByText('CI')).toBeInTheDocument()
    expect(screen.getByText('erk_live_abcd')).toBeInTheDocument()
    expect(screen.queryByDisplayValue(FULL_KEY)).not.toBeInTheDocument()
    expect(screen.queryByText(FULL_KEY)).not.toBeInTheDocument()
    expect(screen.getByText(/Authorization: Bearer/)).toBeInTheDocument()
    expect(screen.getByText(/<your-key>/)).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Create API key' }))
    await user.type(screen.getByLabelText('Name'), 'Deploy')
    await user.click(screen.getByRole('button', { name: 'Create' }))

    expect(await screen.findByDisplayValue(FULL_KEY)).toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: 'API key created' })).toBeInTheDocument()
  })

  it('displays revoked keys as Revoked', async () => {
    mockKeysApi()
    renderPage()

    expect(await screen.findByText('Old')).toBeInTheDocument()
    expect(screen.getByText('Revoked')).toBeInTheDocument()
    expect(screen.getByText('Active')).toBeInTheDocument()
  })

  it('asks for confirmation before revoking', async () => {
    const user = userEvent.setup()
    mockKeysApi([activeKey])
    renderPage()

    await user.click(await screen.findByRole('button', { name: 'Revoke' }))
    const dialog = await screen.findByRole('dialog', { name: 'Revoke API key?' })
    expect(dialog).toHaveTextContent(/Anything using this key will stop working/i)

    await user.click(within(dialog).getByRole('button', { name: 'Revoke' }))
    await waitFor(() => {
      const deletes = vi.mocked(fetch).mock.calls.filter(
        ([, init]) => (init?.method ?? '').toUpperCase() === 'DELETE',
      )
      expect(deletes.length).toBeGreaterThan(0)
    })
  })
})
