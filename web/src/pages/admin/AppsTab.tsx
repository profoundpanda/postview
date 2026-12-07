import { useCallback, useEffect, useState } from 'react'
import { Button, Card, Empty, ErrorBanner, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import { relativeTime } from '../../lib/format'

interface Client {
  clientId: string
  name: string
  redirectUris: string[]
  createdAt: string
}

export function AppsTab() {
  const [clients, setClients] = useState<Client[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const load = useCallback(
    () =>
      api
        .get<{ clients: Client[] }>('/api/v1/oauth/clients')
        .then((r) => setClients(r.clients ?? []))
        .catch(setError),
    [],
  )
  useEffect(() => {
    load()
  }, [load])

  if (error) return <ErrorBanner error={error} />
  if (!clients) return <Spinner />
  if (!clients.length) return <Empty title="No assistants connected yet">Assistants appear here after someone connects one from the Connect page.</Empty>
  return (
    <div className="space-y-3">
      <p className="text-sm text-zinc-500">Assistant apps registered with this server. Disconnecting one signs it out for everyone who uses it.</p>
      <Card className="divide-y divide-zinc-200 dark:divide-zinc-800">
        {clients.map((c) => (
          <div key={c.clientId} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
            <div className="min-w-0 flex-1">
              <div className="font-medium">{c.name}</div>
              <div className="truncate text-xs text-zinc-500">{c.redirectUris.join(', ')}</div>
            </div>
            <span className="text-xs text-zinc-500">registered {relativeTime(c.createdAt)}</span>
            <Button variant="ghost" onClick={() => api.del(`/api/v1/oauth/clients/${c.clientId}`).then(load).catch(setError)}>
              Disconnect
            </Button>
          </div>
        ))}
      </Card>
    </div>
  )
}
