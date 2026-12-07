import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { DropZone } from '../components/DropZone'
import { Button, Card, ErrorBanner, PageHeader, Spinner } from '../components/ui'
import { api } from '../lib/api'
import { accessLabel } from '../lib/access'
import { useSession } from '../context/session'
import type { LocalFile } from '../lib/upload'
import type { AccessLevel, PublishResult } from '../lib/types'

interface UploadLink {
  id: string
  options: { title?: string; artifact?: string; mode?: string; access?: AccessLevel }
  expiresAt: string
  result?: PublishResult
}

async function sha256(file: File) {
  const digest = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('')
}

export function UploadLinkPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const { session } = useSession()
  const [link, setLink] = useState<UploadLink | null>(null)
  const [files, setFiles] = useState<LocalFile[]>([])
  const [error, setError] = useState<unknown>(null)
  const [progress, setProgress] = useState('')

  useEffect(() => {
    api.get<UploadLink>(`/api/v1/upload-links/${id}`).then(setLink).catch(setError)
  }, [id])

  async function publish() {
    setError(null)
    try {
      setProgress('Uploading…')
      const hashed = await Promise.all(files.map(async (f) => ({ ...f, hash: await sha256(f.file) })))
      const { missing } = await api.post<{ missing: string[] }>('/api/v1/artifacts/negotiate', { files: hashed })
      for (const f of hashed.filter((f) => missing.includes(f.hash))) await api.put(`/api/v1/blobs/${f.hash}`, f.file)
      setProgress('Publishing…')
      const res = await api.post<PublishResult>(`/api/v1/upload-links/${id}`, { files: hashed.map((f) => ({ path: f.path, hash: f.hash, size: f.file.size })) })
      navigate(`/a/${res.artifact.slug}`)
    } catch (e) {
      setError(e)
      setProgress('')
    }
  }

  if (!link) return error ? <ErrorBanner error={error} /> : <Spinner />
  const o = link.options
  if (link.result) {
    const a = link.result.artifact
    return (
      <div className="mx-auto max-w-xl">
        <PageHeader title="Already uploaded" description="This link has been used." />
        <Card className="p-5">
          <Link to={`/a/${a.slug}`} className="text-sm font-medium text-accent hover:underline">
            Open {a.title}
          </Link>
        </Card>
      </div>
    )
  }
  return (
    <div className="mx-auto max-w-xl">
      <PageHeader
        title={o.title || 'Upload files'}
        description="Your assistant asked you to upload files here. They'll be published as soon as you upload them."
      />
      <Card className="space-y-4 p-5">
        <ErrorBanner error={error} />
        <DropZone files={files} onFiles={setFiles} />
        <p className="text-sm text-zinc-500">
          {o.artifact
            ? `Updates ${o.artifact} (${o.mode === 'overwrite' ? 'replacing the current version' : 'as a new version'}).`
            : `Access: ${accessLabel(o.access ?? session?.defaultAccess ?? 'private')}.`}
        </p>
        <Button className="w-full" onClick={publish} disabled={!files.length || !!progress}>
          {progress || 'Publish'}
        </Button>
      </Card>
    </div>
  )
}
