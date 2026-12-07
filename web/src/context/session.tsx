import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import { api } from '../lib/api'
import type { SessionView } from '../lib/types'

interface SessionContextValue {
  session: SessionView | null
  loading: boolean
  refresh: () => Promise<void>
  signOut: () => Promise<void>
}

const SessionContext = createContext<SessionContextValue | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<SessionView | null>(null)
  const [loading, setLoading] = useState(true)

  const refresh = useCallback(async () => {
    try {
      setSession(await api.get<SessionView>('/api/v1/session'))
    } finally {
      setLoading(false)
    }
  }, [])

  const signOut = useCallback(async () => {
    await api.post('/auth/logout')
    await refresh()
  }, [refresh])

  useEffect(() => {
    refresh()
  }, [refresh])

  useEffect(() => {
    if (session?.appName) document.title = session.appName
  }, [session?.appName])

  return <SessionContext.Provider value={{ session, loading, refresh, signOut }}>{children}</SessionContext.Provider>
}

export interface AppName {
  name: string
  slug: string
}

export function useAppName(): AppName {
  const { session } = useSession()
  return { name: session?.appName || 'Postview', slug: session?.appSlug || 'postview' }
}

export function useSession() {
  const ctx = useContext(SessionContext)
  if (!ctx) throw new Error('useSession must be used inside SessionProvider')
  return ctx
}
