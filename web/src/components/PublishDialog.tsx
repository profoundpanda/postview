import { useState } from 'react'
import { AccessFields } from './AccessFields'
import { DropZone } from './DropZone'
import { TagPicker } from './Tags'
import { Button, ErrorBanner, Field, Input, Modal, Textarea } from './ui'
import { useTags } from '../lib/tags'
import { useSession } from '../context/session'
import { publishFiles, type LocalFile } from '../lib/upload'
import type { AccessLevel, Artifact, PublishResult } from '../lib/types'

// PublishDialog creates a new artifact, or publishes new content to an existing one.
export function PublishDialog({ artifact, onClose, onPublished }: { artifact?: Artifact; onClose: () => void; onPublished: (r: PublishResult) => void }) {
  const [files, setFiles] = useState<LocalFile[]>([])
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [tags, setTags] = useState<string[]>([])
  const { tags: available, create: createTag } = useTags()
  const { session } = useSession()
  const [level, setLevel] = useState<AccessLevel>(session?.defaultAccess ?? 'private')
  const [password, setPassword] = useState('')
  const [mode, setMode] = useState<'new' | 'overwrite'>('new')
  const [message, setMessage] = useState('')
  const [progress, setProgress] = useState('')
  const [error, setError] = useState<unknown>(null)
  const busy = progress !== ''

  async function submit() {
    setError(null)
    try {
      const result = await publishFiles(
        files,
        artifact
          ? { artifact: artifact.id, mode, message }
          : { title, description, tags, access: level, password: level === 'public_password' ? password : undefined },
        setProgress,
      )
      onPublished(result)
    } catch (e) {
      setError(e)
    } finally {
      setProgress('')
    }
  }

  return (
    <Modal
      title={artifact ? `Update ${artifact.title}` : 'Publish an artifact'}
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={busy || !files.length}>
            {progress || 'Publish'}
          </Button>
        </>
      }
    >
      <ErrorBanner error={error} />
      <DropZone files={files} onFiles={setFiles} />
      {artifact ? (
        <>
          <fieldset className="grid grid-cols-2 gap-2">
            {(['new', 'overwrite'] as const).map((m) => (
              <label
                key={m}
                className={`cursor-pointer rounded-md border px-3 py-2 text-sm ${mode === m ? 'border-accent' : 'border-zinc-200 dark:border-zinc-800'}`}
              >
                <input type="radio" name="mode" className="mr-2" checked={mode === m} onChange={() => setMode(m)} />
                {m === 'new' ? `New version (v${artifact.currentVersion + 1})` : `Replace v${artifact.currentVersion}`}
              </label>
            ))}
          </fieldset>
          <Field label="What changed (optional)" htmlFor="message">
            <Input id="message" value={message} onChange={(e) => setMessage(e.target.value)} />
          </Field>
        </>
      ) : (
        <>
          <Field label="Title" hint="Also used for the link, e.g. team-tasks.your-domain" htmlFor="title">
            <Input
              id="title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={files[0]?.path.replace(/\.[^.]+$/, '') ?? 'Q3 planning deck'}
            />
          </Field>
          <Field label="Description (optional)" hint="One sentence on what it is and who it's for. Used in search." htmlFor="description">
            <Textarea id="description" rows={2} maxLength={300} value={description} onChange={(e) => setDescription(e.target.value)} />
          </Field>
          {available && (
            <Field label="Tags (optional)">
              <TagPicker available={available.map((t) => t.name)} value={tags} onChange={setTags} onCreate={createTag} />
            </Field>
          )}
          <AccessFields level={level} onLevel={setLevel} password={password} onPassword={setPassword} />
        </>
      )}
    </Modal>
  )
}
