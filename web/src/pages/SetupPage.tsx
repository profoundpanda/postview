import { useEffect, useState } from 'react'
import { Navigate, useSearchParams } from 'react-router-dom'
import { CheckCircle2, CircleAlert, Copy } from 'lucide-react'
import { CenteredPage } from '../components/Layout'
import { Button, Card, ErrorBanner, Field, Input, LinkButton, Spinner } from '../components/ui'
import { api } from '../lib/api'
import type { SetupStatus } from '../lib/types'
import { useAppName, useSession } from '../context/session'

export function SetupPage() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const { session } = useSession()
  const app = useAppName()
  const [status, setStatus] = useState<SetupStatus | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [domains, setDomains] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    api
      .get<SetupStatus>(`/api/v1/setup?token=${encodeURIComponent(token)}`)
      .then((s) => {
        setStatus(s)
        setDomains((s.allowedDomains ?? []).join(', '))
      })
      .catch(setError)
  }, [token])

  if (session && !session.setupNeeded) return <Navigate to="/" replace />

  async function save() {
    setSaving(true)
    setError(null)
    try {
      const s = await api.post<SetupStatus>('/api/v1/setup', {
        token,
        allowedDomains: domains.split(/[,\s]+/).filter(Boolean),
      })
      setStatus(s)
    } catch (e) {
      setError(e)
    } finally {
      setSaving(false)
    }
  }

  const blocked = status?.checks.some((c) => c.blocker && !c.ok)

  return (
    <CenteredPage>
      <Card className="space-y-6 p-6">
        <div>
          <h1 className="text-lg font-semibold">Set up {app.name}</h1>
          <p className="mt-1 text-sm text-zinc-500">A few checks, then sign in to become the administrator.</p>
        </div>
        <ErrorBanner error={error} />
        {!status && !error && <Spinner />}
        {status && (
          <>
            <section className="space-y-2">
              <h2 className="text-sm font-semibold">1. Environment</h2>
              <ul className="space-y-2">
                {status.checks.map((c) => (
                  <li key={c.id} className="flex gap-2 text-sm">
                    {c.ok ? (
                      <CheckCircle2 size={18} className="shrink-0 text-accent" />
                    ) : (
                      <CircleAlert size={18} className={`shrink-0 ${c.blocker ? 'text-red-600' : 'text-amber-500'}`} />
                    )}
                    <div className="min-w-0">
                      <div>{c.label}</div>
                      {c.detail && <div className="break-all text-xs text-zinc-500">{c.detail}</div>}
                    </div>
                  </li>
                ))}
              </ul>
              <p className="text-xs text-zinc-500">Address checks are advisory: some networks can't reach their own public address from inside.</p>
            </section>

            <section className="space-y-3">
              <h2 className="text-sm font-semibold">2. Google sign-in</h2>
              {status.googleConfigured ? (
                <p className="text-sm text-zinc-600 dark:text-zinc-400">Configured through environment variables.</p>
              ) : (
                <>
                  <p className="text-sm text-zinc-600 dark:text-zinc-400">
                    In Google Cloud Console → APIs &amp; Services → Credentials, create an OAuth client ID of type <em>Web application</em> with this authorised
                    redirect URI:
                  </p>
                  <CopyLine value={status.redirectUri} />
                  <p className="text-sm text-zinc-600 dark:text-zinc-400">
                    Put its ID and secret in the server's environment as <code className="font-mono text-xs">POSTVIEW_GOOGLE_CLIENT_ID</code> and{' '}
                    <code className="font-mono text-xs">POSTVIEW_GOOGLE_CLIENT_SECRET</code>, then restart {app.name} and reload this page.
                  </p>
                </>
              )}
            </section>

            <section className="space-y-3">
              <h2 className="text-sm font-semibold">3. Who can sign in</h2>
              {status.domainsPinned ? (
                <Field
                  label="Email domains that can sign in"
                  hint="Set by POSTVIEW_ALLOWED_DOMAINS. Only these addresses can sign in, and they join without an invite."
                  htmlFor="domains"
                >
                  <Input id="domains" value={domains} disabled />
                </Field>
              ) : (
                <>
                  <Field
                    label="Email domains that can join without an invite"
                    hint="Comma-separated, for example acme.com. Leave empty to admit invited people only."
                    htmlFor="domains"
                  >
                    <Input id="domains" value={domains} onChange={(e) => setDomains(e.target.value)} placeholder="acme.com" />
                  </Field>
                  <Button variant="secondary" onClick={save} disabled={saving}>
                    {saving ? 'Saving…' : 'Save'}
                  </Button>
                </>
              )}
            </section>

            <section className="space-y-3">
              <h2 className="text-sm font-semibold">4. Become the administrator</h2>
              {blocked && <p className="text-sm text-red-700">Fix the items marked in red first.</p>}
              <div className="space-y-2">
                {session?.providers.map((p) => (
                  <LinkButton
                    key={p.id}
                    href={`${p.startUrl}?setup=${encodeURIComponent(token)}&next=/admin`}
                    variant={p.id === 'google' ? 'primary' : 'secondary'}
                    className="w-full"
                  >
                    Sign in with {p.name}
                  </LinkButton>
                ))}
                {!session?.providers.length && <p className="text-sm text-zinc-500">Configure Google sign-in to continue.</p>}
              </div>
            </section>
          </>
        )}
      </Card>
    </CenteredPage>
  )
}

export function CopyLine({ value, wrap = false }: { value: string; wrap?: boolean }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="flex items-center gap-2 rounded-md border border-zinc-200 bg-zinc-50 px-3 py-2 dark:border-zinc-800 dark:bg-zinc-950">
      <code className={`min-w-0 flex-1 font-mono text-xs ${wrap ? 'whitespace-normal break-words' : 'truncate'}`}>{value}</code>
      <button
        type="button"
        className="shrink-0 rounded p-1 text-zinc-500 hover:bg-zinc-200 dark:hover:bg-zinc-800"
        aria-label="Copy"
        onClick={() => {
          navigator.clipboard.writeText(value).then(() => {
            setCopied(true)
            setTimeout(() => setCopied(false), 1500)
          })
        }}
      >
        {copied ? <CheckCircle2 size={16} className="text-accent" /> : <Copy size={16} />}
      </button>
    </div>
  )
}
