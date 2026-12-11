import { Navigate, Outlet } from 'react-router-dom'

import { useAuth } from '../auth'
import { AuthLoading } from './AuthLoading'

/** Operator pages: only when /v1/me reports is_operator; otherwise Overview. */
export function OperatorRoute() {
  const { state } = useAuth()

  if (state.status === 'loading') {
    return <AuthLoading />
  }
  if (state.status !== 'authenticated' || !state.user.is_operator) {
    return <Navigate to="/overview" replace />
  }
  return <Outlet />
}
