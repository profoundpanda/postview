import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { EyeOff, Globe, Lock, Plus, Search, Users, X } from 'lucide-react'
import { Avatar, Button, Card, Empty, ErrorBanner, PageHeader, Spinner } from '../components/ui'
import { KindIcon, kindLabels } from '../components/KindIcon'
import { PublishDialog } from '../components/PublishDialog'
import { TagChip, ToggleChip } from '../components/Tags'
import { useSession } from '../context/session'
import { api } from '../lib/api'
import { accessLabel } from '../lib/access'
import { relativeTime } from '../lib/format'
import { buildIndex } from '../lib/search'
import type { Artifact } from '../lib/types'

type Scope = 'all' | 'mine' | 'archived'

const scopes: { value: Scope; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'mine', label: 'Mine' },
  { value: 'archived', label: 'Archived' },
]

export function ArtifactsPage() {
  const { session } = useSession()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const scope = (params.get('scope') as Scope) || 'all'
  const urlQuery = params.get('q') ?? ''
  const [query, setQueryState] = useState(urlQuery)
  const selectedTags = params.getAll('tag')
  const kind = params.get('kind') ?? ''

  const [artifacts, setArtifacts] = useState<Artifact[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [publishing, setPublishing] = useState(false)
  const searchRef = useRef<HTMLInputElement>(null)

  const archived = scope === 'archived'
  useEffect(() => {
    setArtifacts(null)
    api
      .get<{ artifacts: Artifact[] }>(`/api/v1/artifacts${archived ? '?trash=1' : ''}`)
      .then((r) => setArtifacts(r.artifacts))
      .catch(setError)
  }, [archived])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const typing = e.target instanceof HTMLElement && e.target.closest('input, textarea, select, [contenteditable]') !== null
      if (e.key === '/' && !typing) {
        e.preventDefault()
        searchRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const update = (fn: (p: URLSearchParams) => void) => {
    const next = new URLSearchParams(params)
    fn(next)
    setParams(next, { replace: true })
  }
  const setQuery = setQueryState
  useEffect(() => {
    if (query === urlQuery) return
    const t = setTimeout(() => {
      setParams(
        (p) => {
          const next = new URLSearchParams(p)
          if (query) next.set('q', query)
          else next.delete('q')
          return next
        },
        { replace: true },
      )
    }, 300)
    return () => clearTimeout(t)
  }, [query, urlQuery, setParams])
  const toggleTag = (t: string) =>
    update((p) => {
      const tags = p.getAll('tag')
      p.delete('tag')
      for (const x of tags.includes(t) ? tags.filter((x) => x !== t) : [...tags, t]) p.append('tag', x)
    })
  const setKind = (k: string) => update((p) => (k && k !== kind ? p.set('kind', k) : p.delete('kind')))
  const setScope = (s: Scope) => update((p) => (s === 'all' ? p.delete('scope') : p.set('scope', s)))
  const clearFilters = () =>
    update((p) => {
      setQueryState('')
      for (const k of ['q', 'tag', 'kind']) p.delete(k)
    })

  const inScope = useMemo(() => (artifacts ?? []).filter((a) => scope !== 'mine' || a.ownerId === session?.user?.id), [artifacts, scope, session?.user?.id])
  const index = useMemo(() => buildIndex(inScope), [inScope])

  const results = useMemo(() => {
    let list = inScope
    if (query.trim()) {
      const byId = new Map(inScope.map((a) => [a.id, a]))
      list = index.search(query).flatMap((r) => byId.get(r.id as string) ?? [])
    }
    return list.filter((a) => selectedTags.every((t) => a.tags.includes(t)) && (!kind || a.kind === kind))
  }, [inScope, index, query, selectedTags, kind])

  const tagCounts = useMemo(() => countBy(inScope.flatMap((a) => a.tags)), [inScope])
  const kindCounts = useMemo(() => countBy(inScope.map((a) => a.kind)), [inScope])
  const filtering = query.trim() !== '' || selectedTags.length > 0 || kind !== ''

  return (
    <>
      <PageHeader
        title="Artifacts"
        description="Everything your team has published. Ask your assistant to publish, or upload here."
        actions={
          <Button onClick={() => setPublishing(true)}>
            <Plus size={16} /> Publish
          </Button>
        }
      />

      <div className="space-y-3">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
          <div className="relative flex-1">
            <Search size={16} className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-zinc-400" />
            <input
              ref={searchRef}
              aria-label="Search artifacts"
              placeholder="Search by title, description, tag or person"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => e.key === 'Escape' && setQuery('')}
              className="w-full rounded-lg border border-zinc-300 bg-white py-2.5 pl-10 pr-16 text-sm shadow-sm placeholder:text-zinc-400 focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/15 dark:border-zinc-700 dark:bg-zinc-900"
            />
            {query ? (
              <button
                type="button"
                onClick={() => setQuery('')}
                aria-label="Clear search"
                className="absolute right-3 top-1/2 -translate-y-1/2 rounded p-0.5 text-zinc-400 hover:text-zinc-700 dark:hover:text-zinc-200"
              >
                <X size={16} />
              </button>
            ) : (
              <kbd className="pointer-events-none absolute right-3 top-1/2 hidden -translate-y-1/2 rounded border border-zinc-200 px-1.5 font-mono text-[11px] text-zinc-400 sm:block dark:border-zinc-700">
                /
              </kbd>
            )}
          </div>
          <div className="flex shrink-0 rounded-lg border border-zinc-200 bg-white p-0.5 text-sm dark:border-zinc-800 dark:bg-zinc-900">
            {scopes.map((s) => (
              <button
                type="button"
                key={s.value}
                onClick={() => setScope(s.value)}
                className={`rounded-md px-3 py-1.5 ${scope === s.value ? 'bg-zinc-100 font-medium text-zinc-900 dark:bg-zinc-800 dark:text-white' : 'text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200'}`}
              >
                {s.label}
              </button>
            ))}
          </div>
        </div>

        {(tagCounts.size > 0 || kindCounts.size > 1) && (
          <div className="flex flex-wrap items-center gap-1.5">
            {[...tagCounts].map(([t, n]) => (
              <ToggleChip key={t} label={`#${t}`} count={n} selected={selectedTags.includes(t)} onClick={() => toggleTag(t)} />
            ))}
            {selectedTags
              .filter((t) => !tagCounts.has(t))
              .map((t) => (
                <ToggleChip key={t} label={`#${t}`} count={0} selected onClick={() => toggleTag(t)} />
              ))}
            {tagCounts.size > 0 && kindCounts.size > 1 && <span className="mx-1 h-4 w-px bg-zinc-200 dark:bg-zinc-800" aria-hidden />}
            {kindCounts.size > 1 &&
              [...kindCounts].map(([k, n]) => <ToggleChip key={k} label={kindLabels[k] ?? k} count={n} selected={kind === k} onClick={() => setKind(k)} />)}
          </div>
        )}
      </div>

      <div className="mt-5">
        <ErrorBanner error={error} />
        {!artifacts ? (
          <Spinner />
        ) : inScope.length === 0 ? (
          <Empty title={archived ? 'Nothing is archived' : scope === 'mine' ? "You haven't published anything yet" : 'Nothing published yet'}>
            {!archived && (
              <>
                Ask your assistant to publish something, or{' '}
                <button type="button" className="text-accent hover:underline" onClick={() => setPublishing(true)}>
                  upload a file
                </button>
                .
                <br />
                <Link to="/connect" className="text-accent hover:underline">
                  Connect your assistant
                </Link>{' '}
                first if you haven't.
              </>
            )}
          </Empty>
        ) : (
          <>
            <div className="mb-2 flex items-center justify-between text-xs text-zinc-500">
              <span>
                {filtering ? `${results.length} of ${inScope.length}` : inScope.length} {inScope.length === 1 ? 'artifact' : 'artifacts'}
              </span>
              {filtering && (
                <button type="button" onClick={clearFilters} className="hover:text-zinc-800 dark:hover:text-zinc-200">
                  Clear filters
                </button>
              )}
            </div>
            {results.length === 0 ? (
              <Empty title="No matches">Try fewer words, or clear the filters.</Empty>
            ) : (
              <Card className="divide-y divide-zinc-100 overflow-hidden dark:divide-zinc-800">
                {results.map((a) => (
                  <ArtifactRow key={a.id} artifact={a} onTag={toggleTag} />
                ))}
              </Card>
            )}
          </>
        )}
      </div>
      {publishing && <PublishDialog onClose={() => setPublishing(false)} onPublished={(r) => navigate(`/a/${r.artifact.slug}`)} />}
    </>
  )
}

function countBy(values: string[]): Map<string, number> {
  const m = new Map<string, number>()
  for (const v of values) m.set(v, (m.get(v) ?? 0) + 1)
  return new Map([...m].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])))
}

export function AccessIcon({ level, size = 14 }: { level: Artifact['access']; size?: number }) {
  if (level === 'public') return <Globe size={size} />
  if (level === 'public_password') return <Lock size={size} />
  if (level === 'private') return <EyeOff size={size} />
  return <Users size={size} />
}

function ArtifactRow({ artifact: a, onTag }: { artifact: Artifact; onTag: (t: string) => void }) {
  const owner = a.owner?.name || a.owner?.email || ''
  return (
    <Link to={`/a/${a.slug}`} className="group flex items-start gap-4 px-4 py-3.5 transition-colors hover:bg-zinc-50 dark:hover:bg-zinc-800/50">
      <span className="mt-0.5 rounded-lg bg-zinc-100 p-2 text-zinc-600 dark:bg-zinc-800 dark:text-zinc-300">
        <KindIcon kind={a.kind} size={18} />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline gap-2">
          <h2 className="truncate font-medium group-hover:text-accent-strong dark:group-hover:text-teal-300">{a.title}</h2>
          <span className="shrink-0 text-xs text-zinc-400">{kindLabels[a.kind] ?? a.kind}</span>
        </div>
        {a.description && <p className="mt-0.5 line-clamp-1 text-sm text-zinc-500">{a.description}</p>}
        {a.tags.length > 0 && (
          <div className="mt-1.5 flex flex-wrap gap-1">
            {a.tags.map((t) => (
              <button
                key={t}
                type="button"
                onClick={(e) => {
                  e.preventDefault()
                  onTag(t)
                }}
              >
                <TagChip name={t} />
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="hidden shrink-0 flex-col items-end gap-1.5 text-xs text-zinc-500 sm:flex">
        <span className="flex items-center gap-1.5">
          {a.owner && <Avatar name={owner} src={a.owner.avatarUrl} size={18} />}
          <span className="max-w-40 truncate">{owner}</span>
        </span>
        <span className="flex items-center gap-1.5" title={accessLabel(a.access)}>
          <span className={a.access.startsWith('public') ? 'text-amber-600 dark:text-amber-400' : 'text-zinc-400'}>
            <AccessIcon level={a.access} size={13} />
          </span>
          {relativeTime(a.updatedAt)}
        </span>
      </div>
    </Link>
  )
}
