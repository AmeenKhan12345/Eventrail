import { Navigate, Outlet } from 'react-router-dom'

import { useAuth } from '../auth'
import { AuthLoading } from './AuthLoading'

/** Login/signup only for anonymous users; authenticated users go to Overview. */
export function GuestRoute() {
  const { state } = useAuth()

  if (state.status === 'loading') {
    return <AuthLoading />
  }
  if (state.status === 'authenticated') {
    return <Navigate to="/overview" replace />
  }
  return <Outlet />
}
