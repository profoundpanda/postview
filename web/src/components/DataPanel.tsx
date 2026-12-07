import { useCallback, useEffect, useState } from 'react'
import { Database, Download } from 'lucide-react'
import { Button, Card, ErrorBanner } from './ui'
import { api } from '../lib/api'

interface Stat {
  name: string
  count: number
}

type Doc = Record<string, unknown> & { _id: string }

// DataPanel lets an artifact's owner look at, export and reset its live data.
export function DataPanel({ artifactId }: { artifactId: string }) {
  const [stats, setStats] = useState<Stat[] | null>(null)
  const [open, setOpen] = useState<string | null>(null)
  const [docs, setDocs] = useState<Doc[]>([])
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(
    () =>
      api
        .get<{ data: Stat[] }>(`/api/v1/artifacts/${artifactId}/data`)
        .then((r) => setStats(r.data))
        .catch(setError),
    [artifactId],
  )
  useEffect(() => {
    load()
  }, [load])

  async function show(name: string) {
    setOpen(open === name ? null : name)
    if (open !== name) setDocs((await api.get<{ data: Doc[] }>(`/api/v1/artifacts/${artifactId}/data?collection=${encodeURIComponent(name)}&limit=500`)).data)
  }

  async function exportAll() {
    const out: Record<string, Doc[]> = {}
    for (const s of stats ?? [])
      out[s.name] = (await api.get<{ data: Doc[] }>(`/api/v1/artifacts/${artifactId}/data?collection=${encodeURIComponent(s.name)}&limit=500`)).data
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([JSON.stringify(out, null, 2)], { type: 'application/json' }))
    a.download = 'app-data.json'
    a.click()
  }

  if (!stats?.length) return error ? <ErrorBanner error={error} /> : null
  return (
    <section>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <h2 className="flex items-center gap-2 text-sm font-semibold">
          <Database size={16} /> App data
        </h2>
        <div className="flex gap-2">
          <Button variant="ghost" onClick={exportAll}>
            <Download size={15} /> Export
          </Button>
          <Button
            variant="ghost"
            className="text-red-600"
            onClick={() => {
              if (window.confirm('Delete all of this app’s data? This cannot be undone.'))
                api.del(`/api/v1/artifacts/${artifactId}/data`).then(load).catch(setError)
            }}
          >
            Reset
          </Button>
        </div>
      </div>
      <ErrorBanner error={error} />
      <Card className="divide-y divide-zinc-200 dark:divide-zinc-800">
        {stats.map((s) => (
          <div key={s.name}>
            <button
              type="button"
              className="flex w-full items-center justify-between px-4 py-2.5 text-left text-sm hover:bg-zinc-50 dark:hover:bg-zinc-800/50"
              onClick={() => show(s.name)}
            >
              <span className="font-mono">{s.name === '_kv' ? 'storage (key-value)' : s.name}</span>
              <span className="text-zinc-500">{s.count} documents</span>
            </button>
            {open === s.name && (
              <pre className="max-h-80 overflow-auto bg-zinc-50 px-4 py-3 font-mono text-xs dark:bg-zinc-950">{JSON.stringify(docs, null, 2)}</pre>
            )}
          </div>
        ))}
      </Card>
    </section>
  )
}
