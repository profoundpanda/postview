import { Archive, ArrowLeft, Check, ExternalLink, History, Undo2, Upload } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { DataPanel } from '../components/DataPanel'
import { EditableText, TagEditor } from '../components/Editable'
import { KindIcon, kindLabels } from '../components/KindIcon'
import { PasswordReveal } from '../components/PasswordReveal'
import { PublishDialog } from '../components/PublishDialog'
import { SharedWith } from '../components/SharedWith'
import { Avatar, Badge, Button, Card, ErrorBanner, Input, LinkButton, Select, Spinner } from '../components/ui'
import { useSession } from '../context/session'
import { api } from '../lib/api'
import { accessLevels } from '../lib/access'
import { relativeTime } from '../lib/format'
import { useTags } from '../lib/tags'
import type { AccessLevel, Artifact, Grant, User, Version } from '../lib/types'
import { AccessIcon } from './ArtifactsPage'
import { CopyLine } from './SetupPage'

type Patch = Partial<{ title: string; description: string; tags: string[]; slug: string; access: AccessLevel; password: string; ownerId: string }>

export function ArtifactPage() {
  const { slug = '' } = useParams()
  const navigate = useNavigate()
  const [artifact, setArtifact] = useState<Artifact | null>(null)
  const [versions, setVersions] = useState<Version[]>([])
  const [error, setError] = useState<unknown>(null)
  const [publishing, setPublishing] = useState(false)
  const [saved, setSaved] = useState(0)
  const { tags, create: createTag } = useTags()

  const load = useCallback(async () => {
    try {
      const a = await api.get<Artifact>(`/api/v1/artifacts/${slug}`)
      setArtifact(a)
      setVersions(a.deletedAt ? [] : (await api.get<{ versions: Version[] }>(`/api/v1/artifacts/${a.id}/versions`)).versions)
    } catch (e) {
      setError(e)
    }
  }, [slug])

  useEffect(() => {
    load()
  }, [load])

  useEffect(() => {
    if (!saved) return
    const t = setTimeout(() => setSaved(0), 1800)
    return () => clearTimeout(t)
  }, [saved])

  async function run(fn: () => Promise<unknown>) {
    setError(null)
    try {
      await fn()
      await load()
    } catch (e) {
      setError(e)
    }
  }

  if (!artifact) return error ? <ErrorBanner error={error} /> : <Spinner />
  const a = artifact
  const canManage = a.permissions.canManage && !a.deletedAt

  // patch saves one change straight away; callers keep their field open if it fails.
  async function patch(body: Patch) {
    setError(null)
    try {
      const updated = await api.patch<Artifact>(`/api/v1/artifacts/${a.id}`, body)
      setArtifact(updated)
      setSaved(Date.now())
      if (updated.slug !== slug) navigate(`/a/${updated.slug}`, { replace: true })
    } catch (e) {
      setError(e)
      throw e
    }
  }

  async function share(grants: Grant[]) {
    setError(null)
    try {
      setArtifact(await api.put<Artifact>(`/api/v1/artifacts/${a.id}/grants`, { grants }))
      setSaved(Date.now())
    } catch (e) {
      setError(e)
      throw e
    }
  }

  return (
    <div className="space-y-6">
      <Link to="/" className="inline-flex items-center gap-1 text-sm text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200">
        <ArrowLeft size={14} /> Artifacts
      </Link>

      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex min-w-0 flex-1 items-start gap-4">
          <span className="rounded-xl bg-white p-3 text-zinc-600 shadow-sm ring-1 ring-zinc-200 dark:bg-zinc-900 dark:text-zinc-300 dark:ring-zinc-800">
            <KindIcon kind={a.kind} size={24} />
          </span>
          <div className="min-w-0 max-w-2xl flex-1 space-y-2">
            <h1 className="text-2xl font-semibold tracking-tight">
              <EditableText value={a.title} editable={canManage} placeholder="Title" onSave={(title) => patch({ title })} />
            </h1>
            <EditableText
              value={a.description}
              editable={canManage}
              multiline
              maxLength={300}
              placeholder="Add a one-sentence description, so people can find this"
              hint="What it is and who it's for. Used in search."
              className="text-zinc-600 dark:text-zinc-400"
              onSave={(description) => patch({ description })}
            />
            <TagEditor
              value={a.tags}
              available={tags?.map((t) => t.name) ?? null}
              editable={canManage}
              onSave={(t) => patch({ tags: t })}
              onCreate={createTag}
            />
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2 sm:shrink-0">
          <span className="text-sm text-accent empty:hidden" aria-live="polite">
            {saved > 0 && (
              <span className="flex items-center gap-1">
                <Check size={15} /> Saved
              </span>
            )}
          </span>
          {a.deletedAt ? (
            a.permissions.canManage && (
              <Button variant="secondary" onClick={() => run(() => api.post(`/api/v1/artifacts/${a.id}/untrash`))}>
                <Undo2 size={16} /> Restore
              </Button>
            )
          ) : (
            <>
              {a.permissions.canWrite && (
                <Button variant="secondary" onClick={() => setPublishing(true)}>
                  <Upload size={16} /> Update
                </Button>
              )}
              <LinkButton href={a.url} variant="primary">
                <ExternalLink size={16} /> Open
              </LinkButton>
            </>
          )}
        </div>
      </div>

      <ErrorBanner error={error} />
      {a.deletedAt && (
        <div className="rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-200">
          This artifact is archived. Its link doesn't work until it is restored.
        </div>
      )}

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_300px]">
        <div className="min-w-0 space-y-6">
          {!a.deletedAt && <ShareCard artifact={a} canManage={canManage} onPatch={patch} onShare={share} />}
          <Versions artifact={a} versions={versions} run={run} />
          {canManage && <DataPanel artifactId={a.id} />}
        </div>
        <aside className="space-y-3">
          <Details artifact={a} canManage={canManage} onPatch={patch} />
          {canManage && (
            <Button
              variant="ghost"
              className="w-full justify-start text-zinc-500 hover:text-red-600"
              onClick={() => {
                if (confirm(`Archive "${a.title}"? Its link stops working until someone restores it. Nothing is deleted.`))
                  run(() => api.del(`/api/v1/artifacts/${a.id}`)).then(() => navigate('/'))
              }}
            >
              <Archive size={16} /> Archive this artifact
            </Button>
          )}
        </aside>
      </div>

      {publishing && (
        <PublishDialog
          artifact={a}
          onClose={() => setPublishing(false)}
          onPublished={() => {
            setPublishing(false)
            load()
          }}
        />
      )}
    </div>
  )
}

const accessExplanations: Record<AccessLevel, string> = {
  private: 'Only the owner and admins can open it.',
  internal_view: 'Anyone who signs in to this instance can open it.',
  internal_write: 'Anyone who signs in can open it and publish new versions.',
  public_password: 'Anyone with the link and the password can open it.',
  public: 'Anyone with the link can open it, without signing in.',
}

function ShareCard({
  artifact: a,
  canManage,
  onPatch,
  onShare,
}: {
  artifact: Artifact
  canManage: boolean
  onPatch: (p: Patch) => Promise<void>
  onShare: (grants: Grant[]) => Promise<void>
}) {
  const [pending, setPending] = useState<AccessLevel | null>(null)
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const shown = pending ?? a.access

  async function choose(level: AccessLevel) {
    if (level === a.access) {
      setPending(null)
      return
    }
    if (level === 'public_password' && !a.hasPassword) {
      setPending(level)
      return
    }
    if (level === 'public' && !confirm('Anyone with the link will be able to open it, without signing in. Continue?')) return
    setBusy(true)
    await onPatch({ access: level }).catch(() => {})
    setBusy(false)
    setPending(null)
  }

  async function savePassword() {
    setBusy(true)
    try {
      await onPatch({ access: 'public_password', password })
      setPending(null)
      setPassword('')
    } catch {
      // the error is shown above
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card className="divide-y divide-zinc-100 dark:divide-zinc-800">
      <div className="space-y-2 p-4">
        <h2 className="text-sm font-semibold">Link</h2>
        <CopyLine value={a.url} />
      </div>
      <div className="space-y-3 p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-sm font-semibold">Who can open it</h2>
          {canManage ? (
            <Select
              aria-label="Who can open it"
              value={shown}
              disabled={busy}
              onChange={(e) => choose(e.target.value as AccessLevel)}
              className="w-auto min-w-52"
            >
              {accessLevels.map((l) => (
                <option key={l.value} value={l.value}>
                  {l.label}
                </option>
              ))}
            </Select>
          ) : (
            <span className="flex items-center gap-1.5 text-sm text-zinc-700 dark:text-zinc-300">
              <AccessIcon level={a.access} size={14} /> {accessLevels.find((l) => l.value === a.access)?.label}
            </span>
          )}
        </div>
        <p className={`flex items-start gap-2 text-sm ${shown.startsWith('public') ? 'text-amber-700 dark:text-amber-400' : 'text-zinc-500'}`}>
          <span className="mt-0.5">
            <AccessIcon level={shown} size={14} />
          </span>
          {shown === 'private' && (a.sharedWith?.length ?? 0) > 0
            ? 'Only the owner, admins and the people and groups below can open it.'
            : accessExplanations[shown]}
        </p>
        {a.access === 'public_password' && a.hasPassword && !pending && <PasswordReveal artifactId={a.id} />}
        {canManage && shown === 'public_password' && (pending || a.hasPassword) && (
          <form
            className="flex max-w-md gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              savePassword()
            }}
          >
            <Input
              type="password"
              aria-label="Password"
              autoComplete="new-password"
              placeholder={a.hasPassword && !pending ? 'New password' : 'Password (at least 6 characters)'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <Button type="submit" variant="secondary" disabled={busy || password.length === 0}>
              {pending ? 'Save' : 'Change'}
            </Button>
            {pending && (
              <Button type="button" variant="ghost" onClick={() => setPending(null)}>
                Cancel
              </Button>
            )}
          </form>
        )}
      </div>
      {canManage && (
        <div className="p-4">
          <SharedWith shares={a.sharedWith ?? []} ownerId={a.ownerId} onSave={onShare} />
        </div>
      )}
    </Card>
  )
}

function Versions({ artifact: a, versions, run }: { artifact: Artifact; versions: Version[]; run: (fn: () => Promise<unknown>) => Promise<void> }) {
  if (versions.length === 0) return null
  return (
    <section>
      <h2 className="mb-2 flex items-center gap-2 text-sm font-semibold">
        <History size={16} /> Versions
      </h2>
      <Card className="divide-y divide-zinc-100 dark:divide-zinc-800">
        {versions.map((v) => (
          <div key={v.id} className="px-4 py-3">
            <div className="flex flex-wrap items-center gap-3">
              <span className="w-10 font-mono text-sm font-medium">v{v.number}</span>
              {v.number === a.currentVersion && <Badge tone="accent">current</Badge>}
              <div className="flex min-w-0 flex-1 items-center gap-2 text-sm">
                {v.author && <Avatar name={v.author.name || v.author.email} src={v.author.avatarUrl} size={20} />}
                <span className="truncate text-zinc-600 dark:text-zinc-400">
                  {v.message || 'Published'} · {relativeTime(v.updatedAt)}
                </span>
              </div>
              <a href={v.url} className="text-sm text-accent hover:underline" target="_blank" rel="noreferrer">
                View
              </a>
              {a.permissions.canWrite && v.number !== a.currentVersion && (
                <button
                  type="button"
                  className="text-sm text-zinc-600 hover:underline dark:text-zinc-400"
                  onClick={() => run(() => api.post(`/api/v1/artifacts/${a.id}/restore`, { version: v.number }))}
                >
                  Restore
                </button>
              )}
            </div>
            {v.number === a.currentVersion &&
              v.revisions?.map((r) => (
                <div key={r.id} className="ml-[52px] mt-2 flex flex-wrap items-center gap-2 text-xs text-zinc-500">
                  <span>Overwritten {relativeTime(r.replacedAt)}</span>
                  <button
                    type="button"
                    className="text-accent hover:underline"
                    onClick={() => run(() => api.post(`/api/v1/artifacts/${a.id}/revisions/${r.id}/restore`))}
                  >
                    Undo this overwrite
                  </button>
                </div>
              ))}
          </div>
        ))}
      </Card>
    </section>
  )
}

function Details({ artifact: a, canManage, onPatch }: { artifact: Artifact; canManage: boolean; onPatch: (p: Patch) => Promise<void> }) {
  const { session } = useSession()
  const isAdmin = session?.user?.role === 'admin' && canManage
  const owner = a.owner?.name || a.owner?.email || ''
  return (
    <Card className="p-4">
      <h2 className="mb-3 text-sm font-semibold">Details</h2>
      <dl className="space-y-3 text-sm">
        <Row label="Type">{kindLabels[a.kind] ?? a.kind}</Row>
        <Row label="Owner">
          {isAdmin ? (
            <OwnerPicker artifact={a} onPatch={onPatch} />
          ) : (
            <span className="flex items-center justify-end gap-2">
              {a.owner && <Avatar name={owner} src={a.owner.avatarUrl} size={20} />}
              <span className="truncate">{owner}</span>
            </span>
          )}
        </Row>
        <Row label="Version">v{a.currentVersion}</Row>
        <Row label="Updated">{relativeTime(a.updatedAt)}</Row>
        <Row label="Created">{new Date(a.createdAt).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })}</Row>
      </dl>
      <div className="mt-4 border-t border-zinc-100 pt-3 dark:border-zinc-800">
        <div className="mb-1 text-xs font-medium text-zinc-500">Link name</div>
        <div className="font-mono text-sm">
          {canManage ? (
            <EditableText
              value={a.slug}
              editable
              placeholder="link-name"
              normalize={(v) => v.toLowerCase().replace(/[^a-z0-9-]/g, '-')}
              hint="Changing it breaks links already shared"
              className="break-all"
              onSave={(slug) => onPatch({ slug })}
            />
          ) : (
            <span className="break-all">{a.slug}</span>
          )}
        </div>
      </div>
    </Card>
  )
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-3">
      <dt className="shrink-0 text-zinc-500">{label}</dt>
      <dd className="min-w-0 text-right text-zinc-800 dark:text-zinc-200">{children}</dd>
    </div>
  )
}

function OwnerPicker({ artifact: a, onPatch }: { artifact: Artifact; onPatch: (p: Patch) => Promise<void> }) {
  const [users, setUsers] = useState<User[] | null>(null)
  useEffect(() => {
    api
      .get<{ users: User[] }>('/api/v1/people')
      .then((r) => setUsers(r.users.filter((u) => !u.disabledAt)))
      .catch(() => setUsers([]))
  }, [])
  if (!users) return <span>{a.owner?.name || a.owner?.email}</span>
  return (
    <Select
      aria-label="Owner"
      value={a.ownerId}
      className="max-w-44 py-1 text-right"
      onChange={(e) => {
        const next = users.find((u) => u.id === e.target.value)
        if (next && confirm(`Make ${next.name || next.email} the owner of "${a.title}"?`)) onPatch({ ownerId: next.id }).catch(() => {})
      }}
    >
      {users.map((u) => (
        <option key={u.id} value={u.id}>
          {u.name || u.email}
        </option>
      ))}
    </Select>
  )
}
