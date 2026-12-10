import {
  QueryClient,
  QueryClientProvider,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'

import { ApiError, apiGet, apiPost, setUnauthorizedHandler } from '../api/client'
import type { LoginRequest, MeResponse, MeTenant, MeUser, SignupRequest } from '../api/types'

export const ME_QUERY_KEY = ['me'] as const

export type AuthState =
  | { status: 'loading' }
  | { status: 'anonymous' }
  | { status: 'authenticated'; user: MeUser; tenant: MeTenant }

type AuthContextValue = {
  state: AuthState
  login: (email: string, password: string) => Promise<void>
  signup: (email: string, password: string, tenantName: string) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

async function fetchMe(): Promise<MeResponse | null> {
  try {
    return await apiGet<MeResponse>('/v1/me')
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) {
      return null
    }
    throw err
  }
}

function AuthStateProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()

  const meQuery = useQuery({
    queryKey: ME_QUERY_KEY,
    queryFn: fetchMe,
    retry: false,
    staleTime: 30_000,
  })

  useEffect(() => {
    setUnauthorizedHandler(() => {
      queryClient.setQueryData(ME_QUERY_KEY, null)
    })
    return () => setUnauthorizedHandler(null)
  }, [queryClient])

  const state: AuthState = useMemo(() => {
    if (meQuery.isPending) {
      return { status: 'loading' }
    }
    const me = meQuery.data
    if (me?.user) {
      return { status: 'authenticated', user: me.user, tenant: me.tenant }
    }
    return { status: 'anonymous' }
  }, [meQuery.data, meQuery.isPending])

  const login = useCallback(
    async (email: string, password: string) => {
      const body: LoginRequest = { email, password }
      await apiPost('/v1/auth/login', body, { skipUnauthorizedHandler: true })
      await queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY })
    },
    [queryClient],
  )

  const signup = useCallback(
    async (email: string, password: string, tenantName: string) => {
      const body: SignupRequest = {
        email,
        password,
        tenant_name: tenantName,
      }
      await apiPost('/v1/auth/signup', body, { skipUnauthorizedHandler: true })
      await queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY })
    },
    [queryClient],
  )

  const logout = useCallback(async () => {
    try {
      await apiPost('/v1/auth/logout')
    } finally {
      await queryClient.cancelQueries()
      // Pin anonymous first. queryClient.clear() destroys the active me
      // observer and can remount it as pending/authenticated until refresh;
      // keeping me=null and dropping every other query clears tenant data
      // without losing the redirect signal.
      queryClient.setQueryData(ME_QUERY_KEY, null)
      queryClient.removeQueries({
        predicate: (query) => query.queryKey[0] !== 'me',
      })
    }
  }, [queryClient])

  const value = useMemo(
    () => ({ state, login, signup, logout }),
    [state, login, signup, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

function createAuthQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        refetchOnWindowFocus: false,
        retry: false,
      },
    },
  })
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [queryClient] = useState(createAuthQueryClient)

  return (
    <QueryClientProvider client={queryClient}>
      <AuthStateProvider>{children}</AuthStateProvider>
    </QueryClientProvider>
  )
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth must be used within AuthProvider')
  }
  return ctx
}
