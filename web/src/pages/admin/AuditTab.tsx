import { useEffect, useState } from 'react'
import { Card, Empty, ErrorBanner, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import type { AuditEntry } from '../../lib/types'

export function AuditTab() {
  const [entries, setEntries] = useState<AuditEntry[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [hasMore, setHasMore] = useState(false)

  async function load(before?: number) {
    try {
      const res = await api.get<{ entries: AuditEntry[] }>(`/api/v1/audit?limit=100${before ? `&before=${before}` : ''}`)
      setEntries((prev) => (before && prev ? [...prev, ...res.entries] : res.entries))
      setHasMore(res.entries.length === 100)
    } catch (e) {
      setError(e)
    }
  }

  // biome-ignore lint/correctness/useExhaustiveDependencies: loads the first page once; later pages come from "Load more"
  useEffect(() => {
    load()
  }, [])

  if (error) return <ErrorBanner error={error} />
  if (!entries) return <Spinner />
  if (!entries.length) return <Empty title="Nothing recorded yet" />

  const exportJson = () => {
    const blob = new Blob([JSON.stringify(entries, null, 2)], { type: 'application/json' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = 'audit-log.json'
    a.click()
  }

  return (
    <div className="space-y-3">
      <div className="flex justify-end">
        <button type="button" className="text-sm text-accent hover:underline" onClick={exportJson}>
          Export JSON
        </button>
      </div>
      <Card className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-zinc-200 text-xs uppercase tracking-wide text-zinc-500 dark:border-zinc-800">
            <tr>
              <th className="px-4 py-2 font-medium">When</th>
              <th className="px-4 py-2 font-medium">Who</th>
              <th className="px-4 py-2 font-medium">Action</th>
              <th className="px-4 py-2 font-medium">Target</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-zinc-100 dark:divide-zinc-800">
            {entries.map((e) => (
              <tr key={e.id}>
                <td className="whitespace-nowrap px-4 py-2 tabular-nums text-zinc-500">{new Date(e.at).toLocaleString()}</td>
                <td className="px-4 py-2">{e.actorEmail ?? 'system'}</td>
                <td className="px-4 py-2 font-mono text-xs">{e.action}</td>
                <td className="max-w-64 truncate px-4 py-2 text-zinc-500">{e.targetId}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      {hasMore && (
        <button type="button" className="text-sm text-accent hover:underline" onClick={() => load(entries[entries.length - 1].id)}>
          Load more
        </button>
      )}
    </div>
  )
}
