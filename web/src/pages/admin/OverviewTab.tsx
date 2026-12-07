import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { AlertTriangle } from 'lucide-react'
import { Card, ErrorBanner, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import { bytes, relativeTime } from '../../lib/format'

interface Overview {
  version: string
  devLogin: boolean
  deckPreviews: boolean
  dataDir: string
  users: number
  artifacts: number
  trashed: number
  disk: { total: number; free: number; low: boolean }
  backup: { lastRun?: string; ok: boolean; error?: string; running: boolean }
  backupsEnabled: boolean
}

function Stat({ label, value, hint }: { label: string; value: string | number; hint?: string }) {
  return (
    <Card className="p-4">
      <div className="text-xs font-medium uppercase tracking-wide text-zinc-500">{label}</div>
      <div className="mt-1 text-2xl font-semibold tabular-nums">{value}</div>
      {hint && <div className="mt-1 text-xs text-zinc-500">{hint}</div>}
    </Card>
  )
}

export function OverviewTab() {
  const [o, setO] = useState<Overview | null>(null)
  const [error, setError] = useState<unknown>(null)
  useEffect(() => {
    api.get<Overview>('/api/v1/admin/overview').then(setO).catch(setError)
  }, [])
  if (error) return <ErrorBanner error={error} />
  if (!o) return <Spinner />

  const usedPct = o.disk.total ? Math.round(((o.disk.total - o.disk.free) / o.disk.total) * 100) : 0
  const warnings: React.ReactNode[] = []
  if (o.disk.low)
    warnings.push(<>The data disk is almost full ({bytes(o.disk.free)} free). Uploads and data writes are paused until you free space or grow the disk.</>)
  if (!o.backupsEnabled)
    warnings.push(
      <>
        Scheduled backups are off.{' '}
        <Link to="/admin/backups" className="underline">
          Turn them on
        </Link>{' '}
        so a lost disk doesn't mean lost work.
      </>,
    )
  else if (o.backup.lastRun && !o.backup.ok) warnings.push(<>The last backup failed: {o.backup.error}</>)
  if (o.devLogin) warnings.push(<>Development sign-in is enabled. Anyone who can reach this server can sign in as anyone.</>)

  return (
    <div className="space-y-6">
      {warnings.map((w, i) => (
        <div
          // biome-ignore lint/suspicious/noArrayIndexKey: the warnings are rebuilt on each render and never reordered
          key={i}
          className="flex gap-2 rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-200"
        >
          <AlertTriangle size={16} className="mt-0.5 shrink-0" /> <span>{w}</span>
        </div>
      ))}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Members" value={o.users} />
        <Stat label="Artifacts" value={o.artifacts} hint={o.trashed ? `${o.trashed} archived` : undefined} />
        <Stat label="Disk used" value={`${usedPct}%`} hint={o.disk.total ? `${bytes(o.disk.free)} free of ${bytes(o.disk.total)}` : undefined} />
        <Stat
          label="Last backup"
          value={o.backup.lastRun ? relativeTime(o.backup.lastRun) : 'never'}
          hint={o.backup.running ? 'running now' : o.backup.lastRun ? (o.backup.ok ? 'succeeded' : 'failed') : undefined}
        />
      </div>
      <Card className="divide-y divide-zinc-200 text-sm dark:divide-zinc-800">
        {[
          ['Version', o.version],
          ['Data directory', o.dataDir],
          [
            'Deck previews',
            o.deckPreviews ? 'On (LibreOffice found)' : 'Off. Decks publish as downloads. Use the image built with LibreOffice to preview them.',
          ],
        ].map(([k, v]) => (
          <div key={k} className="flex flex-wrap gap-2 px-4 py-2.5">
            <span className="w-40 text-zinc-500">{k}</span>
            <span className="min-w-0 flex-1 break-words">{v}</span>
          </div>
        ))}
      </Card>
    </div>
  )
}
