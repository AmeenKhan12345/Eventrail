import { NavLink, Outlet } from 'react-router-dom'

import { useAuth } from '../auth'

const navItems = [
  { to: '/overview', label: 'Overview' },
  { to: '/endpoints', label: 'Endpoints' },
  { to: '/deliveries', label: 'Deliveries' },
  { to: '/events', label: 'Events' },
  { to: '/api-keys', label: 'API Keys' },
] as const

const operatorNavItems = [
  { to: '/operator/queue', label: 'Queue Health' },
  { to: '/operator/summary', label: 'Platform Summary' },
  { to: '/operator/tenants', label: 'Tenants' },
] as const

export function AppLayout() {
  const { state, logout } = useAuth()

  if (state.status !== 'authenticated') {
    return null
  }

  const { user, tenant } = state
  const showOperator = user.is_operator

  return (
    <div className="flex min-h-screen">
      <aside className="flex w-56 shrink-0 flex-col border-r border-stone-200 bg-stone-50 px-4 py-6">
        <div className="mb-8 px-2 text-lg font-semibold tracking-tight text-stone-900">
          Eventrail
        </div>
        <nav className="flex flex-col gap-1">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              className={({ isActive }) =>
                [
                  'rounded px-2 py-1.5 text-sm',
                  isActive
                    ? 'bg-stone-200 font-medium text-stone-900'
                    : 'text-stone-600 hover:bg-stone-100 hover:text-stone-900',
                ].join(' ')
              }
            >
              {item.label}
            </NavLink>
          ))}
          {showOperator ? (
            <div className="mt-4">
              <div className="px-2 pb-1 text-xs font-semibold uppercase tracking-wide text-stone-500">
                Operator
              </div>
              <div className="flex flex-col gap-1">
                {operatorNavItems.map((item) => (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    className={({ isActive }) =>
                      [
                        'rounded px-2 py-1.5 text-sm',
                        isActive
                          ? 'bg-stone-200 font-medium text-stone-900'
                          : 'text-stone-600 hover:bg-stone-100 hover:text-stone-900',
                      ].join(' ')
                    }
                  >
                    {item.label}
                  </NavLink>
                ))}
              </div>
            </div>
          ) : null}
        </nav>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex items-center justify-between border-b border-stone-200 bg-white px-6 py-3">
          <div className="text-sm font-medium text-stone-900">{tenant.name}</div>
          <div className="flex items-center gap-4">
            <span className="text-sm text-stone-600">{user.email}</span>
            <button
              type="button"
              onClick={() => {
                void logout()
              }}
              className="rounded border border-stone-300 bg-white px-3 py-1 text-sm text-stone-800 hover:bg-stone-50"
            >
              Log out
            </button>
          </div>
        </header>
        <main className="flex-1 p-6">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
