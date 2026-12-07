import { useCallback, useEffect, useState } from 'react'
import { Button, Card, ErrorBanner, Field, Input, Select, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import { relativeTime } from '../../lib/format'

interface Target {
  kind: 'dir' | 's3'
  path?: string
  endpoint?: string
  region?: string
  bucket?: string
  prefix?: string
  pathStyle?: boolean
}

interface Backup {
  enabled: boolean
  intervalHours: number
  retain: number
  target: Target
}

interface Status {
  running: boolean
  lastRun?: string
  ok: boolean
  error?: string
  snapshot?: string
  durationMs?: number
  newFiles?: number
}

export function BackupsTab() {
  const [cfg, setCfg] = useState<Backup | null>(null)
  const [keysSet, setKeysSet] = useState(false)
  const [status, setStatus] = useState<Status | null>(null)
  const [snapshots, setSnapshots] = useState<string[]>([])
  const [targetError, setTargetError] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)

  const loadStatus = useCallback(
    () =>
      api.get<{ status: Status; snapshots?: string[]; targetError?: string }>('/api/v1/admin/backups').then((r) => {
        setStatus(r.status)
        setSnapshots(r.snapshots ?? [])
        setTargetError(r.targetError ?? '')
      }),
    [],
  )

  useEffect(() => {
    api
      .get<{ backup: Backup; s3KeysSet: boolean }>('/api/v1/admin/settings')
      .then((s) => {
        setCfg(s.backup)
        setKeysSet(s.s3KeysSet)
      })
      .catch(setError)
    loadStatus().catch(setError)
  }, [loadStatus])

  useEffect(() => {
    if (!status?.running) return
    const t = setInterval(() => loadStatus().catch(() => {}), 2000)
    return () => clearInterval(t)
  }, [status?.running, loadStatus])

  if (!cfg) return error ? <ErrorBanner error={error} /> : <Spinner />
  const t = cfg.target
  const setTarget = (patch: Partial<Target>) => setCfg({ ...cfg, target: { ...t, ...patch } })

  async function save() {
    setError(null)
    try {
      const r = await api.patch<{ backup: Backup; s3KeysSet: boolean }>('/api/v1/admin/settings', { backup: cfg })
      setCfg(r.backup)
      setKeysSet(r.s3KeysSet)
      setSaved(true)
      setTimeout(() => setSaved(false), 2000)
      loadStatus()
    } catch (e) {
      setError(e)
    }
  }

  return (
    <div className="space-y-5">
      <ErrorBanner error={error} />
      <Card className="space-y-3 p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="font-semibold">Status</h3>
            <p className="text-sm text-zinc-500">
              {status?.running
                ? 'Backing up now…'
                : status?.lastRun
                  ? `${status.ok ? 'Last backup succeeded' : 'Last backup failed'} ${relativeTime(status.lastRun)}${status.ok ? ` (${status.newFiles ?? 0} new files, ${((status.durationMs ?? 0) / 1000).toFixed(1)}s)` : `: ${status.error}`}`
                  : 'No backup has run yet.'}
            </p>
          </div>
          <Button onClick={() => api.post('/api/v1/admin/backups').then(loadStatus).catch(setError)} disabled={status?.running}>
            Back up now
          </Button>
        </div>
        {targetError ? (
          <p className="text-sm text-red-700 dark:text-red-400">{targetError}</p>
        ) : (
          snapshots.length > 0 && (
            <p className="text-sm text-zinc-500">
              {snapshots.length} snapshot(s) in the target. Latest: {snapshots[snapshots.length - 1]}
            </p>
          )
        )}
      </Card>

      <Card className="space-y-4 p-5">
        <div>
          <h3 className="font-semibold">Schedule and target</h3>
          <p className="text-sm text-zinc-500">
            Store backups somewhere that doesn't share the data disk: a bucket in another region, or a separately mounted volume.
          </p>
        </div>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={cfg.enabled} onChange={(e) => setCfg({ ...cfg, enabled: e.target.checked })} /> Back up automatically
        </label>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Every (hours)" htmlFor="every">
            <Input id="every" type="number" min={1} value={cfg.intervalHours} onChange={(e) => setCfg({ ...cfg, intervalHours: Number(e.target.value) })} />
          </Field>
          <Field label="Keep this many snapshots" htmlFor="retain">
            <Input id="retain" type="number" min={1} value={cfg.retain} onChange={(e) => setCfg({ ...cfg, retain: Number(e.target.value) })} />
          </Field>
        </div>
        <Field label="Target" htmlFor="kind">
          <Select id="kind" value={t.kind} onChange={(e) => setTarget({ kind: e.target.value as Target['kind'] })} className="max-w-xs">
            <option value="dir">Directory on this server</option>
            <option value="s3">S3-compatible bucket</option>
          </Select>
        </Field>
        {t.kind === 'dir' ? (
          <Field label="Directory" hint="Mount a separate volume here, e.g. /backups in Docker." htmlFor="path">
            <Input id="path" value={t.path ?? ''} onChange={(e) => setTarget({ path: e.target.value })} />
          </Field>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Bucket" htmlFor="bucket">
              <Input id="bucket" value={t.bucket ?? ''} onChange={(e) => setTarget({ bucket: e.target.value })} />
            </Field>
            <Field label="Prefix" htmlFor="prefix">
              <Input id="prefix" value={t.prefix ?? ''} onChange={(e) => setTarget({ prefix: e.target.value })} placeholder="postview" />
            </Field>
            <Field label="Endpoint" hint="Leave empty for AWS. For R2, MinIO or GCS enter its S3 endpoint URL." htmlFor="endpoint">
              <Input
                id="endpoint"
                value={t.endpoint ?? ''}
                onChange={(e) => setTarget({ endpoint: e.target.value })}
                placeholder="https://s3.us-east-1.amazonaws.com"
              />
            </Field>
            <Field label="Region" htmlFor="region">
              <Input id="region" value={t.region ?? ''} onChange={(e) => setTarget({ region: e.target.value })} placeholder="us-east-1" />
            </Field>
            <p className={`text-sm sm:col-span-2 ${keysSet ? 'text-zinc-500' : 'text-amber-700 dark:text-amber-400'}`}>
              {keysSet
                ? 'Access keys are set through environment variables.'
                : 'Set POSTVIEW_S3_ACCESS_KEY_ID and POSTVIEW_S3_SECRET_ACCESS_KEY in the server environment and restart.'}
            </p>
            <label className="flex items-center gap-2 text-sm">
              <input type="checkbox" checked={!!t.pathStyle} onChange={(e) => setTarget({ pathStyle: e.target.checked })} /> Path-style URLs (MinIO and some
              providers)
            </label>
          </div>
        )}
        <div className="flex items-center gap-3">
          <Button variant="secondary" onClick={save}>
            Save
          </Button>
          {saved && <span className="text-sm text-accent">Saved.</span>}
        </div>
      </Card>

      <Card className="space-y-2 p-5 text-sm">
        <h3 className="font-semibold">Restoring</h3>
        <p className="text-zinc-600 dark:text-zinc-400">Stop the server, point POSTVIEW_DATA_DIR at an empty directory, then run:</p>
        <pre className="overflow-x-auto rounded-md bg-zinc-100 p-3 font-mono text-xs dark:bg-zinc-950">
          {t.kind === 's3'
            ? `POSTVIEW_S3_ACCESS_KEY_ID=… POSTVIEW_S3_SECRET_ACCESS_KEY=… \\\n  postview restore --from s3://${t.bucket || 'bucket'}/${t.prefix || ''}`
            : `postview restore --from ${t.path || '/backups'}`}
        </pre>
      </Card>
    </div>
  )
}
