import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { SecretModal } from './SecretModal'

describe('SecretModal', () => {
  it('cannot be dismissed by backdrop click or Escape', async () => {
    const user = userEvent.setup()
    const onClose = vi.fn()

    const { container } = render(
      <SecretModal
        open
        title="Signing secret"
        secret="sekrit-value"
        onClose={onClose}
      />,
    )

    expect(screen.getByDisplayValue('sekrit-value')).toBeInTheDocument()

    const backdrop = container.querySelector('[aria-hidden="true"]')
    expect(backdrop).not.toBeNull()
    await user.click(backdrop!)
    expect(onClose).not.toHaveBeenCalled()

    await user.keyboard('{Escape}')
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByDisplayValue('sekrit-value')).toBeInTheDocument()
  })

  it('clears the secret when the user acknowledges', async () => {
    const user = userEvent.setup()
    const onClose = vi.fn()

    const { rerender } = render(
      <SecretModal
        open
        title="Signing secret"
        secret="sekrit-value"
        onClose={onClose}
      />,
    )

    await user.click(screen.getByRole('button', { name: 'I have stored it' }))
    expect(onClose).toHaveBeenCalledTimes(1)

    rerender(
      <SecretModal
        open={false}
        title="Signing secret"
        secret="sekrit-value"
        onClose={onClose}
      />,
    )
    expect(screen.queryByDisplayValue('sekrit-value')).not.toBeInTheDocument()
  })
})
