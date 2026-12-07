import { Navigate, useSearchParams } from 'react-router-dom'
import { CenteredPage } from '../components/Layout'
import { Card, ErrorBanner, LinkButton } from '../components/ui'
import { useSession } from '../context/session'

// Only same-site paths, so a link can't send a signed-in person elsewhere. Parsing the
// way the browser will catches tricks a string check misses, such as /<tab>/evil.com.
function safeNext(next: string | null) {
  try {
    const url = new URL(next || '/', window.location.origin)
    return url.origin === window.location.origin && !url.pathname.startsWith('//') ? url.pathname + url.search + url.hash : '/'
  } catch {
    return '/'
  }
}

export function LoginPage() {
  const { session } = useSession()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))
  const error = params.get('error')

  if (session?.user) return <Navigate to={next} replace />

  return (
    <CenteredPage>
      <Card className="space-y-5 p-6">
        <div>
          <h1 className="text-lg font-semibold">Sign in</h1>
          <p className="mt-1 text-sm text-zinc-500">
            {session?.signInDomains?.length
              ? `Use your ${session.signInDomains.map((d) => `@${d}`).join(' or ')} account to see and publish your team's artifacts.`
              : "Use your work account to see and publish your team's artifacts."}
          </p>
        </div>
        <ErrorBanner error={error} />
        {session?.setupNeeded ? (
          <p className="text-sm text-zinc-600 dark:text-zinc-400">This instance hasn't been set up yet. Open the setup link printed in the server logs.</p>
        ) : session?.providers.length ? (
          <div className="space-y-2">
            {session.providers.map((p) => (
              <LinkButton
                key={p.id}
                href={`${p.startUrl}?next=${encodeURIComponent(next)}`}
                variant={p.id === 'google' ? 'primary' : 'secondary'}
                className="w-full"
              >
                Continue with {p.name}
              </LinkButton>
            ))}
          </div>
        ) : (
          <p className="text-sm text-zinc-600 dark:text-zinc-400">No sign-in method is configured. Ask your administrator to set up Google sign-in.</p>
        )}
      </Card>
    </CenteredPage>
  )
}
