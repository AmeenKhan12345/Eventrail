import { describe, expect, it } from 'vitest'

import { validateEmail, validatePassword, validateSignupFields, validateTenantName } from './validation'

describe('signup validation', () => {
  it('rejects invalid email shapes', () => {
    expect(validateEmail('')).toBe('email is required')
    expect(validateEmail('not-an-email')).toBe('email is invalid')
    expect(validateEmail('a@b.com')).toBeNull()
  })

  it('enforces password length 10–128', () => {
    expect(validatePassword('short')).toBe('password must be at least 10 characters')
    expect(validatePassword('password12')).toBeNull()
    expect(validatePassword('x'.repeat(129))).toBe('password must be at most 128 characters')
  })

  it('requires a tenant name up to 100 characters', () => {
    expect(validateTenantName('  ')).toBe('tenant_name is required')
    expect(validateTenantName('Acme')).toBeNull()
    expect(validateTenantName('x'.repeat(101))).toBe('tenant_name must be at most 100 characters')
  })

  it('collects all signup field errors', () => {
    const errors = validateSignupFields('bad', 'short', '')
    expect(errors.email).toBeDefined()
    expect(errors.password).toBeDefined()
    expect(errors.tenantName).toBeDefined()
  })
})
