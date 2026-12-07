import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { PasswordReveal } from '../../components/PasswordReveal'
import { Card, ErrorBanner, Select, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import { accessLabel } from '../../lib/access'
import { bytes, relativeTime } from '../../lib/format'
import type { Artifact, User } from '../../lib/types'

type Row = Artifact & { fileBytes: number; dataBytes: number }

export function ArtifactsTab() {
  const [rows, setRows] = useState<Row[] | null>(null)
  const [users, setUsers] = useState<User[]>([])
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(async () => {
    try {
      const [a, p] = await Promise.all([api.get<{ artifacts: Row[] }>('/api/v1/admin/artifacts'), api.get<{ users: User[] }>('/api/v1/people')])
      setRows(a.artifacts)
      setUsers(p.users)
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => {
    load()
  }, [load])

  if (!rows) return error ? <ErrorBanner error={error} /> : <Spinner />
  const total = rows.reduce((n, r) => n + r.fileBytes + r.dataBytes, 0)
  return (
    <div className="space-y-3">
      <ErrorBanner error={error} />
      <p className="text-sm text-zinc-500">
        {rows.length} artifacts using {bytes(total)}. Archived artifacts are on the{' '}
        <Link to="/" className="underline">
          Artifacts
        </Link>{' '}
        page under Archived.
      </p>
      <Card className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-zinc-200 text-xs uppercase tracking-wide text-zinc-500 dark:border-zinc-800">
            <tr>
              <th className="px-4 py-2 font-medium">Artifact</th>
              <th className="px-4 py-2 font-medium">Access</th>
              <th className="px-4 py-2 font-medium">Files</th>
              <th className="px-4 py-2 font-medium">Data</th>
              <th className="px-4 py-2 font-medium">Updated</th>
              <th className="px-4 py-2 font-medium">Owner</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-zinc-100 dark:divide-zinc-800">
            {rows.map((r) => (
              <tr key={r.id}>
                <td className="max-w-64 truncate px-4 py-2">
                  <Link to={`/a/${r.slug}`} className="font-medium hover:underline">
                    {r.title}
                  </Link>
                </td>
                <td className="whitespace-nowrap px-4 py-2">
                  {accessLabel(r.access)}
                  {r.access === 'public_password' && <PasswordReveal artifactId={r.id} className="mt-1" />}
                </td>
                <td className="whitespace-nowrap px-4 py-2 tabular-nums">{bytes(r.fileBytes)}</td>
                <td className="whitespace-nowrap px-4 py-2 tabular-nums">{r.dataBytes ? bytes(r.dataBytes) : '–'}</td>
                <td className="whitespace-nowrap px-4 py-2 text-zinc-500">{relativeTime(r.updatedAt)}</td>
                <td className="px-4 py-2">
                  <Select
                    aria-label={`Owner of ${r.title}`}
                    value={r.ownerId}
                    className="min-w-44"
                    onChange={(e) => api.patch(`/api/v1/artifacts/${r.id}`, { ownerId: e.target.value }).then(load).catch(setError)}
                  >
                    {users.map((u) => (
                      <option key={u.id} value={u.id}>
                        {u.email}
                      </option>
                    ))}
                  </Select>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
    </div>
  )
}
