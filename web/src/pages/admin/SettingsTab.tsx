import { useEffect, useState } from 'react'
import { Button, Card, ErrorBanner, Field, Input, Select, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import type { AccessLevel } from '../../lib/types'

interface Limits {
  maxUploadMb: number
  dataMbPerArtifact: number
  docsPerCollection: number
  docKb: number
  writesPerSecond: number
}

interface Settings {
  googleConfigured: boolean
  allowedDomains: string[]
  domainsPinned: boolean
  defaultAccess: AccessLevel
  sessionDays: number
  limits: Limits
}

function Section({
  title,
  description,
  children,
  onSave,
  saving,
}: {
  title: string
  description: string
  children: React.ReactNode
  onSave: () => void
  saving: boolean
}) {
  return (
    <Card className="space-y-4 p-5">
      <div>
        <h3 className="font-semibold">{title}</h3>
        <p className="text-sm text-zinc-500">{description}</p>
      </div>
      {children}
      <Button variant="secondary" onClick={onSave} disabled={saving}>
        Save
      </Button>
    </Card>
  )
}

export function SettingsTab() {
  const [s, setS] = useState<Settings | null>(null)
  const [domains, setDomains] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState('')

  useEffect(() => {
    api
      .get<Settings>('/api/v1/admin/settings')
      .then((r) => {
        setS(r)
        setDomains(r.allowedDomains.join(', '))
      })
      .catch(setError)
  }, [])

  async function save(section: string, patch: object) {
    setSaving(true)
    setError(null)
    try {
      const r = await api.patch<Settings>('/api/v1/admin/settings', patch)
      setS(r)
      setSaved(section)
      setTimeout(() => setSaved(''), 2000)
    } catch (e) {
      setError(e)
    } finally {
      setSaving(false)
    }
  }

  if (!s) return error ? <ErrorBanner error={error} /> : <Spinner />
  const setLimit = (k: keyof Limits, v: string) => setS({ ...s, limits: { ...s.limits, [k]: Number(v) } })

  return (
    <div className="space-y-5">
      <ErrorBanner error={error} />
      {saved && <p className="text-sm text-accent">Saved {saved}.</p>}
      <Section
        title="Sign-in"
        description="Who can sign in, and how."
        saving={saving}
        onSave={() =>
          save(
            'sign-in',
            s.domainsPinned ? { sessionDays: s.sessionDays } : { allowedDomains: domains.split(/[,\s]+/).filter(Boolean), sessionDays: s.sessionDays },
          )
        }
      >
        <p className="text-sm text-zinc-500">
          {s.googleConfigured
            ? 'Google sign-in is configured through environment variables.'
            : 'Google sign-in is not configured. Set POSTVIEW_GOOGLE_CLIENT_ID and POSTVIEW_GOOGLE_CLIENT_SECRET in the server environment and restart.'}
        </p>
        {s.domainsPinned ? (
          <Field
            label="Email domains that can sign in"
            hint="Set by POSTVIEW_ALLOWED_DOMAINS. Only these addresses can sign in, and they join without an invite."
            htmlFor="domains"
          >
            <Input id="domains" value={domains} disabled />
          </Field>
        ) : (
          <Field label="Email domains that can join without an invite" hint="Comma-separated. Leave empty to admit invited people only." htmlFor="domains">
            <Input id="domains" value={domains} onChange={(e) => setDomains(e.target.value)} placeholder="acme.com" />
          </Field>
        )}
        <Field label="Stay signed in for (days)" htmlFor="days">
          <Input
            id="days"
            type="number"
            min={1}
            max={365}
            value={s.sessionDays}
            onChange={(e) => setS({ ...s, sessionDays: Number(e.target.value) })}
            className="w-32"
          />
        </Field>
      </Section>

      <Section
        title="Defaults"
        description="Applied to new artifacts when the publisher doesn't choose."
        saving={saving}
        onSave={() => save('defaults', { defaultAccess: s.defaultAccess })}
      >
        <Field label="Default access" htmlFor="access">
          <Select id="access" value={s.defaultAccess} onChange={(e) => setS({ ...s, defaultAccess: e.target.value as AccessLevel })} className="max-w-xs">
            <option value="private">Only me</option>
            <option value="internal_view">Internal · view</option>
            <option value="internal_write">Internal · edit</option>
            <option value="public">External · public link</option>
          </Select>
        </Field>
      </Section>

      <Section title="Limits" description="Keep one app or upload from filling the disk." saving={saving} onSave={() => save('limits', { limits: s.limits })}>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {(
            [
              ['maxUploadMb', 'Largest upload (MB)'],
              ['dataMbPerArtifact', 'App data per artifact (MB)'],
              ['docsPerCollection', 'Documents per collection'],
              ['docKb', 'Largest document (KB)'],
              ['writesPerSecond', 'Writes per second per person'],
            ] as [keyof Limits, string][]
          ).map(([k, label]) => (
            <Field key={k} label={label} htmlFor={k}>
              <Input id={k} type="number" min={1} value={s.limits[k]} onChange={(e) => setLimit(k, e.target.value)} />
            </Field>
          ))}
        </div>
      </Section>
    </div>
  )
}
