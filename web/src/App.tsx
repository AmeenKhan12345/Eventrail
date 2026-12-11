import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'

import { AuthProvider } from './auth'
import { AppLayout } from './components/AppLayout'
import { GuestRoute } from './components/GuestRoute'
import { OperatorRoute } from './components/OperatorRoute'
import { ProtectedRoute } from './components/ProtectedRoute'
import { ApiKeysPage } from './pages/ApiKeysPage'
import { DeliveriesPage } from './pages/DeliveriesPage'
import { EndpointsPage } from './pages/EndpointsPage'
import { EventDetailPage } from './pages/EventDetailPage'
import { EventsPage } from './pages/EventsPage'
import { LoginPage } from './pages/LoginPage'
import { OperatorTenantsPage } from './pages/operator/OperatorTenantsPage'
import { PlatformSummaryPage } from './pages/operator/PlatformSummaryPage'
import { QueueHealthPage } from './pages/operator/QueueHealthPage'
import { OverviewPage } from './pages/OverviewPage'
import { SignupPage } from './pages/SignupPage'

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route element={<GuestRoute />}>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/signup" element={<SignupPage />} />
          </Route>

          <Route element={<ProtectedRoute />}>
            <Route element={<AppLayout />}>
              <Route path="/overview" element={<OverviewPage />} />
              <Route path="/endpoints" element={<EndpointsPage />} />
              <Route path="/deliveries" element={<DeliveriesPage />} />
              <Route path="/deliveries/:deliveryId" element={<DeliveriesPage />} />
              <Route path="/events" element={<EventsPage />} />
              <Route path="/events/:eventId" element={<EventDetailPage />} />
              <Route path="/api-keys" element={<ApiKeysPage />} />
              <Route element={<OperatorRoute />}>
                <Route path="/operator" element={<Navigate to="/operator/queue" replace />} />
                <Route path="/operator/queue" element={<QueueHealthPage />} />
                <Route path="/operator/summary" element={<PlatformSummaryPage />} />
                <Route path="/operator/tenants" element={<OperatorTenantsPage />} />
              </Route>
            </Route>
          </Route>

          <Route path="/" element={<Navigate to="/overview" replace />} />
          <Route path="*" element={<Navigate to="/overview" replace />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  )
}
