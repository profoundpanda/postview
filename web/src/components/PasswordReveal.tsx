import { Check, Copy, Eye, EyeOff } from 'lucide-react'
import { useState } from 'react'
import { api } from '../lib/api'

export function PasswordReveal({ artifactId, className = '' }: { artifactId: string; className?: string }) {
  const [password, setPassword] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)

  async function reveal() {
    setError('')
    try {
      const r = await api.get<{ password: string }>(`/api/v1/artifacts/${artifactId}/password`)
      setPassword(r.password)
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e)
      setError(message.charAt(0).toUpperCase() + message.slice(1))
    }
  }
  async function copy() {
    if (!password) return
    await navigator.clipboard.writeText(password)
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  const iconButton = 'rounded p-1 text-zinc-400 hover:bg-zinc-100 hover:text-zinc-700 dark:hover:bg-zinc-800 dark:hover:text-zinc-200'
  return (
    <div className={`text-xs ${className}`}>
      {password === null ? (
        <button type="button" onClick={reveal} className="inline-flex items-center gap-1 text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200">
          <Eye size={13} /> Show password
        </button>
      ) : (
        <span className="inline-flex items-center gap-0.5">
          <code className="mr-1 rounded bg-zinc-100 px-1.5 py-0.5 font-mono text-zinc-800 dark:bg-zinc-800 dark:text-zinc-100">{password}</code>
          <button type="button" onClick={copy} className={iconButton} aria-label="Copy password" title="Copy">
            {copied ? <Check size={13} /> : <Copy size={13} />}
          </button>
          <button type="button" onClick={() => setPassword(null)} className={iconButton} aria-label="Hide password" title="Hide">
            <EyeOff size={13} />
          </button>
        </span>
      )}
      {error && <p className="mt-1 max-w-56 whitespace-normal text-red-600 dark:text-red-400">{error}</p>}
    </div>
  )
}
