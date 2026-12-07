import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Terminal, CheckCircle2 } from 'lucide-react'
import { CenteredPage } from '../components/Layout'
import { Button, Card, ErrorBanner } from '../components/ui'
import { api } from '../lib/api'
import { useSession } from '../context/session'

export function CLILoginPage() {
  const [params] = useSearchParams()
  const code = params.get('code') ?? ''
  const device = params.get('device') ?? ''
  const { session } = useSession()
  const [done, setDone] = useState(false)
  const [error, setError] = useState<unknown>(null)

  return (
    <CenteredPage>
      <Card className="space-y-5 p-6">
        <ErrorBanner error={error} />
        {done ? (
          <>
            <CheckCircle2 className="text-accent" size={28} />
            <h1 className="text-lg font-semibold">You're signed in</h1>
            <p className="text-sm text-zinc-600 dark:text-zinc-400">Return to your terminal. You can close this tab.</p>
          </>
        ) : (
          <>
            <Terminal size={28} className="text-zinc-500" />
            <div>
              <h1 className="text-lg font-semibold">Sign in the command line?</h1>
              <p className="mt-2 text-sm text-zinc-600 dark:text-zinc-400">
                The <code className="font-mono">postview</code> command{device ? ` on ${device}` : ''} will publish as <strong>{session?.user?.email}</strong>.
                Only continue if you just ran <code className="font-mono">postview login</code>.
              </p>
              <p className="mt-3 font-mono text-sm tracking-wider">
                {code.slice(0, 4).toUpperCase()}-{code.slice(4, 8).toUpperCase()}
              </p>
            </div>
            <Button
              className="w-full"
              onClick={() =>
                api
                  .post('/api/v1/cli/approve', { code, device })
                  .then(() => setDone(true))
                  .catch(setError)
              }
            >
              Sign in
            </Button>
          </>
        )}
      </Card>
    </CenteredPage>
  )
}
