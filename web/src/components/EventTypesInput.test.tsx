import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'

import { EventTypesInput, validateEventType } from './EventTypesInput'

function Harness() {
  const [value, setValue] = useState<string[]>([])
  return <EventTypesInput value={value} onChange={setValue} />
}

describe('EventTypesInput', () => {
  it('validates the event type pattern', () => {
    expect(validateEventType('order.created')).toBeNull()
    expect(validateEventType('BAD')).toBe('event type is invalid')
    expect(validateEventType('has space')).toBe('event type is invalid')
  })

  it('rejects invalid tags in the UI', async () => {
    const user = userEvent.setup()
    render(<Harness />)

    await user.type(screen.getByPlaceholderText('All events if empty'), 'Nope!{Enter}')
    expect(await screen.findByText('event type is invalid')).toBeInTheDocument()
  })
})
