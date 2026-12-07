import { useEffect, useState } from 'react'
import { useLocation } from 'react-router-dom'
import { ShieldCheck } from 'lucide-react'
import { CenteredPage } from '../components/Layout'
import { Button, Card, ErrorBanner, Spinner } from '../components/ui'
import { api } from '../lib/api'
import { useSession } from '../context/session'

interface ConsentInfo {
  client?: { name: string; redirectHost: string }
  redirect?: string
}

export function ConsentPage() {
  const { search } = useLocation()
  const { session } = useSession()
  const [info, setInfo] = useState<ConsentInfo | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api
      .get<ConsentInfo>(`/api/v1/oauth/consent${search}`)
      .then((i) => (i.redirect ? window.location.assign(i.redirect) : setInfo(i)))
      .catch(setError)
  }, [search])

  async function decide(approve: boolean) {
    setBusy(true)
    try {
      const { redirect } = await api.post<{ redirect: string }>('/api/v1/oauth/consent', { query: search.slice(1), approve })
      window.location.assign(redirect)
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }

  return (
    <CenteredPage>
      <Card className="space-y-5 p-6">
        <ErrorBanner error={error} />
        {!info && !error && <Spinner />}
        {info?.client && (
          <>
            <ShieldCheck className="text-accent" size={28} />
            <div>
              <h1 className="text-lg font-semibold">Connect {info.client.name}?</h1>
              <p className="mt-2 text-sm text-zinc-600 dark:text-zinc-400">
                <strong>{info.client.name}</strong> ({info.client.redirectHost}) will be able to publish, update and share artifacts as{' '}
                <strong>{session?.user?.email}</strong>, and see the artifacts you can see.
              </p>
            </div>
            <div className="flex gap-2">
              <Button variant="secondary" className="flex-1" onClick={() => decide(false)} disabled={busy}>
                Cancel
              </Button>
              <Button className="flex-1" onClick={() => decide(true)} disabled={busy}>
                Allow
              </Button>
            </div>
            <p className="text-xs text-zinc-500">You can disconnect it at any time from the Connect page.</p>
          </>
        )}
      </Card>
    </CenteredPage>
  )
}
