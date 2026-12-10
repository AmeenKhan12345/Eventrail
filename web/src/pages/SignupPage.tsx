import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'

import { ApiError } from '../api/client'
import { useAuth, validateSignupFields } from '../auth'

export function SignupPage() {
  const { signup } = useAuth()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [tenantName, setTenantName] = useState('')
  const [fieldErrors, setFieldErrors] = useState<{
    email?: string
    password?: string
    tenantName?: string
  }>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setFormError(null)

    const errors = validateSignupFields(email, password, tenantName)
    setFieldErrors(errors)
    if (Object.keys(errors).length > 0) {
      return
    }

    setSubmitting(true)
    try {
      await signup(email, password, tenantName.trim())
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setFormError('email already registered')
        } else if (err.status === 429) {
          const seconds = err.retryAfter ?? 60
          setFormError(`Too many attempts. Try again in ${seconds} seconds.`)
        } else {
          setFormError('Something went wrong. Please try again.')
        }
      } else {
        setFormError('Something went wrong. Please try again.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center px-4">
      <div className="w-full max-w-sm">
        <h1 className="text-2xl font-semibold text-stone-900">Sign up</h1>
        <p className="mt-1 text-sm text-stone-600">
          Create a tenant and owner account.
        </p>

        <form
          method="post"
          noValidate
          onSubmit={onSubmit}
          className="mt-6 flex flex-col gap-4"
        >
          <label className="flex flex-col gap-1 text-sm">
            <span className="font-medium text-stone-800">Tenant name</span>
            <input
              type="text"
              name="tenant_name"
              autoComplete="organization"
              value={tenantName}
              onChange={(e) => setTenantName(e.target.value)}
              className="rounded border border-stone-300 bg-white px-3 py-2 text-stone-900"
            />
            {fieldErrors.tenantName ? (
              <span role="alert" className="text-red-700">
                {fieldErrors.tenantName}
              </span>
            ) : null}
          </label>

          <label className="flex flex-col gap-1 text-sm">
            <span className="font-medium text-stone-800">Email</span>
            <input
              type="email"
              name="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="rounded border border-stone-300 bg-white px-3 py-2 text-stone-900"
            />
            {fieldErrors.email ? (
              <span role="alert" className="text-red-700">
                {fieldErrors.email}
              </span>
            ) : null}
          </label>

          <label className="flex flex-col gap-1 text-sm">
            <span className="font-medium text-stone-800">Password</span>
            <input
              type="password"
              name="password"
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="rounded border border-stone-300 bg-white px-3 py-2 text-stone-900"
            />
            {fieldErrors.password ? (
              <span role="alert" className="text-red-700">
                {fieldErrors.password}
              </span>
            ) : null}
          </label>

          {formError ? (
            <p role="alert" className="text-sm text-red-700">
              {formError}
            </p>
          ) : null}

          <button
            type="submit"
            disabled={submitting}
            className="rounded bg-stone-900 px-3 py-2 text-sm font-medium text-white hover:bg-stone-800 disabled:opacity-60"
          >
            {submitting ? 'Creating account…' : 'Sign up'}
          </button>
        </form>

        <p className="mt-4 text-sm text-stone-600">
          Already have an account?{' '}
          <Link to="/login" className="font-medium text-stone-900 underline">
            Log in
          </Link>
        </p>
      </div>
    </div>
  )
}
