const MAX_EMAIL_LEN = 254
const MIN_PASSWORD_LEN = 10
const MAX_PASSWORD_LEN = 128
const MAX_TENANT_NAME = 100

/** Matches account.normalizeEmail shape checks (required, length, address form). */
export function validateEmail(raw: string): string | null {
  const email = raw.trim().toLowerCase()
  if (!email) {
    return 'email is required'
  }
  if (email.length > MAX_EMAIL_LEN) {
    return 'email must be at most 254 characters'
  }
  // Same spirit as net/mail.ParseAddress: local@domain, no display name.
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email) || email.includes(' ')) {
    return 'email is invalid'
  }
  return null
}

/** Matches account.validatePassword (10–128 Unicode code points). */
export function validatePassword(password: string): string | null {
  const n = Array.from(password).length
  if (n < MIN_PASSWORD_LEN) {
    return 'password must be at least 10 characters'
  }
  if (n > MAX_PASSWORD_LEN) {
    return 'password must be at most 128 characters'
  }
  return null
}

/** Matches account.normalizeTenantName (trimmed, 1–100 code points). */
export function validateTenantName(raw: string): string | null {
  const name = raw.trim()
  if (!name) {
    return 'tenant_name is required'
  }
  if (Array.from(name).length > MAX_TENANT_NAME) {
    return 'tenant_name must be at most 100 characters'
  }
  return null
}

export type SignupFieldErrors = {
  email?: string
  password?: string
  tenantName?: string
}

export function validateSignupFields(
  email: string,
  password: string,
  tenantName: string,
): SignupFieldErrors {
  const errors: SignupFieldErrors = {}
  const emailErr = validateEmail(email)
  if (emailErr) {
    errors.email = emailErr
  }
  const passwordErr = validatePassword(password)
  if (passwordErr) {
    errors.password = passwordErr
  }
  const tenantErr = validateTenantName(tenantName)
  if (tenantErr) {
    errors.tenantName = tenantErr
  }
  return errors
}
