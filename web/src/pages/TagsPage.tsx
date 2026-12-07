import { useCallback, useEffect, useState } from 'react'
import { Hash, Pencil, Trash2 } from 'lucide-react'
import { Link } from 'react-router-dom'
import { Button, Card, Empty, ErrorBanner, Input, PageHeader, Spinner } from '../components/ui'
import { useSession } from '../context/session'
import { api } from '../lib/api'
import type { Tag } from '../lib/types'

export function TagsPage() {
  const { session } = useSession()
  const isAdmin = session?.user?.role === 'admin'
  const [tags, setTags] = useState<Tag[] | null>(null)
  const [name, setName] = useState('')
  const [editing, setEditing] = useState<{ from: string; to: string } | null>(null)
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(() => api.get<{ tags: Tag[] }>('/api/v1/tags').then((r) => setTags(r.tags)), [])
  useEffect(() => {
    load().catch(setError)
  }, [load])

  async function run(fn: () => Promise<unknown>) {
    setError(null)
    try {
      await fn()
      await load()
    } catch (e) {
      setError(e)
    }
  }

  const add = () => run(() => api.post('/api/v1/tags', { name }).then(() => setName('')))
  const rename = () => editing && run(() => api.patch(`/api/v1/tags/${encodeURIComponent(editing.from)}`, { name: editing.to }).then(() => setEditing(null)))
  const remove = (t: Tag) => {
    const note = t.artifacts ? ` It will be removed from ${t.artifacts} artifact${t.artifacts === 1 ? '' : 's'}.` : ''
    if (confirm(`Delete the tag "${t.name}"?${note}`)) run(() => api.del(`/api/v1/admin/tags/${encodeURIComponent(t.name)}`))
  }

  return (
    <>
      <PageHeader
        title="Tags"
        description="Labels people and assistants choose from when they publish, such as engineering, gtm or customer. Reuse an existing tag where one fits, so everyone uses the same words."
      />
      <div className="space-y-5">
        <Card className="space-y-3 p-5">
          <form
            className="flex max-w-md gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              add()
            }}
          >
            <Input aria-label="New tag" placeholder="new-tag" value={name} onChange={(e) => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))} />
            <Button type="submit" disabled={!name.trim()}>
              Add
            </Button>
          </form>
          <p className="text-xs text-zinc-500">Lowercase letters, numbers and hyphens.</p>
        </Card>
        <ErrorBanner error={error} />
        {!tags ? (
          <Spinner />
        ) : tags.length === 0 ? (
          <Empty title="No tags yet">Add the first one above.</Empty>
        ) : (
          <Card className="divide-y divide-zinc-100 dark:divide-zinc-800">
            {tags.map((t) => (
              <div key={t.name} className="flex items-center gap-3 px-4 py-2.5 text-sm">
                {editing?.from === t.name ? (
                  <form
                    className="flex flex-1 gap-2"
                    onSubmit={(e) => {
                      e.preventDefault()
                      rename()
                    }}
                  >
                    <Input
                      autoFocus
                      aria-label="Tag name"
                      value={editing.to}
                      onChange={(e) => setEditing({ ...editing, to: e.target.value.toLowerCase().replace(/\s+/g, '-') })}
                      className="max-w-xs"
                    />
                    <Button type="submit">Save</Button>
                    <Button type="button" variant="ghost" onClick={() => setEditing(null)}>
                      Cancel
                    </Button>
                  </form>
                ) : (
                  <>
                    <span className="flex flex-1 items-center gap-1 font-medium">
                      <Hash size={14} className="text-zinc-400" />
                      {t.name}
                    </span>
                    <Link to={`/?tag=${encodeURIComponent(t.name)}`} className="text-xs text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200">
                      {t.artifacts} artifact{t.artifacts === 1 ? '' : 's'}
                    </Link>
                    <Button variant="ghost" className="px-2" aria-label={`Rename ${t.name}`} onClick={() => setEditing({ from: t.name, to: t.name })}>
                      <Pencil size={15} />
                    </Button>
                    {isAdmin && (
                      <Button variant="ghost" className="px-2 text-red-600" aria-label={`Delete ${t.name}`} onClick={() => remove(t)}>
                        <Trash2 size={15} />
                      </Button>
                    )}
                  </>
                )}
              </div>
            ))}
          </Card>
        )}
      </div>
    </>
  )
}
