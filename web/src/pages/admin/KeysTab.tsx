import { useCallback, useEffect, useState } from 'react'
import { Button, Card, Empty, ErrorBanner, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import { relativeTime } from '../../lib/format'
import type { User } from '../../lib/types'

interface Key {
  id: string
  userId: string
  label: string
  prefix: string
  createdAt: string
  lastUsedAt?: string
}

export function KeysTab() {
  const [keys, setKeys] = useState<Key[] | null>(null)
  const [users, setUsers] = useState<Record<string, User>>({})
  const [error, setError] = useState<unknown>(null)
  const load = useCallback(async () => {
    try {
      const [k, p] = await Promise.all([api.get<{ keys: Key[] }>('/api/v1/keys?all=1'), api.get<{ users: User[] }>('/api/v1/people')])
      setKeys(k.keys)
      setUsers(Object.fromEntries(p.users.map((u) => [u.id, u])))
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => {
    load()
  }, [load])

  if (error) return <ErrorBanner error={error} />
  if (!keys) return <Spinner />
  if (!keys.length) return <Empty title="No API keys" />
  return (
    <Card className="divide-y divide-zinc-200 dark:divide-zinc-800">
      {keys.map((k) => (
        <div key={k.id} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
          <div className="min-w-0 flex-1">
            <div className="truncate font-medium">{k.label}</div>
            <div className="truncate text-xs text-zinc-500">{users[k.userId]?.email ?? k.userId}</div>
          </div>
          <code className="font-mono text-xs text-zinc-500">{k.prefix}…</code>
          <span className="text-xs text-zinc-500">{k.lastUsedAt ? `used ${relativeTime(k.lastUsedAt)}` : 'never used'}</span>
          <Button variant="ghost" onClick={() => api.del(`/api/v1/keys/${k.id}`).then(load).catch(setError)}>
            Revoke
          </Button>
        </div>
      ))}
    </Card>
  )
}
