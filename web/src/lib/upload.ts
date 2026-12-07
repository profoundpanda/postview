import { api } from './api'
import type { AccessLevel, PublishResult } from './types'

export interface LocalFile {
  path: string
  file: File
}

async function sha256(file: File): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('')
}

export interface PublishOptions {
  artifact?: string
  title?: string
  description?: string
  tags?: string[]
  mode?: 'new' | 'overwrite'
  access?: AccessLevel
  password?: string
  message?: string
}

// publishFiles hashes files locally, uploads only the ones the server lacks,
// then publishes them as one version.
export async function publishFiles(files: LocalFile[], opts: PublishOptions, onProgress?: (msg: string) => void): Promise<PublishResult> {
  onProgress?.('Preparing files…')
  const hashed = await Promise.all(files.map(async (f) => ({ ...f, hash: await sha256(f.file) })))
  const { missing } = await api.post<{ missing: string[] }>('/api/v1/artifacts/negotiate', { files: hashed.map((f) => ({ hash: f.hash })) })
  const toUpload = hashed.filter((f) => missing.includes(f.hash))
  let done = 0
  const queue = [...new Map(toUpload.map((f) => [f.hash, f])).values()]
  const workers = Array.from({ length: Math.min(6, queue.length) }, async () => {
    for (let f = queue.shift(); f; f = queue.shift()) {
      await api.put(`/api/v1/blobs/${f.hash}`, f.file)
      onProgress?.(`Uploading ${++done} of ${toUpload.length}…`)
    }
  })
  await Promise.all(workers)
  onProgress?.('Publishing…')
  return api.post<PublishResult>('/api/v1/artifacts/publish', {
    ...opts,
    files: hashed.map((f) => ({ path: f.path, hash: f.hash, size: f.file.size })),
  })
}

type Entry = FileSystemEntry & Partial<FileSystemFileEntry & FileSystemDirectoryEntry>

async function walk(entry: Entry, prefix: string, out: LocalFile[]) {
  if (entry.isFile && entry.file) {
    const file = await new Promise<File>((resolve, reject) => entry.file!(resolve, reject))
    out.push({ path: prefix + entry.name, file })
  } else if (entry.isDirectory && entry.createReader) {
    const reader = entry.createReader()
    for (;;) {
      const batch = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject))
      if (!batch.length) break
      for (const child of batch) await walk(child as Entry, `${prefix}${entry.name}/`, out)
    }
  }
}

// filesFromDrop keeps folder structure for dropped folders.
export async function filesFromDrop(dt: DataTransfer): Promise<LocalFile[]> {
  const entries = Array.from(dt.items)
    .map((i) => i.webkitGetAsEntry?.())
    .filter(Boolean) as Entry[]
  if (!entries.length) return Array.from(dt.files).map((file) => ({ path: file.name, file }))
  const out: LocalFile[] = []
  for (const e of entries) await walk(e, '', out)
  return out.filter((f) => !f.path.split('/').some((seg) => seg.startsWith('.')))
}

export function filesFromInput(list: FileList | null): LocalFile[] {
  return Array.from(list ?? []).map((file) => ({ path: file.webkitRelativePath || file.name, file }))
}
