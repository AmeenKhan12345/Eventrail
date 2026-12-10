import { Navigate, Outlet } from 'react-router-dom'

import { useAuth } from '../auth'
import { AuthLoading } from './AuthLoading'

/** Renders child routes only when authenticated; otherwise redirects to login. */
export function ProtectedRoute() {
  const { state } = useAuth()

  if (state.status === 'loading') {
    return <AuthLoading />
  }
  if (state.status === 'anonymous') {
    return <Navigate to="/login" replace />
  }
  return <Outlet />
}
