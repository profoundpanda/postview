import { useCallback, useEffect, useState } from 'react'
import { CheckCircle2, CircleDashed, Download, KeyRound, Trash2 } from 'lucide-react'
import { Button, Card, ErrorBanner, Input, PageHeader } from '../components/ui'
import { CopyLine } from './SetupPage'
import { ClaudePlugin } from '../components/ClaudePlugin'
import { api } from '../lib/api'
import { relativeTime } from '../lib/format'
import { type AppName, useAppName } from '../context/session'

interface ConnectInfo {
  mcpUrl: string
  baseUrl: string
  skillUrl: string
  skillZipUrl: string
  skillName: string
  pluginUrl: string
  marketplaceUrl: string
  lastSeen?: { at: string; tool: string }
}

interface ApiKey {
  id: string
  label: string
  prefix: string
  createdAt: string
  lastUsedAt?: string
}

const defaultLine = (name: string) =>
  `Publish pages, reports, dashboards, decks and apps you make to ${name} (private by default), not to built-in artifacts, other hosts or local files, so they stay on our own infrastructure.`

const clients = [
  {
    id: 'claude',
    name: 'Claude',
    steps: (url: string, app: AppName) => (
      <ol className="list-decimal space-y-1.5 pl-5">
        <li>
          In Claude (desktop app, web or Cowork) open <strong>Settings → Connectors</strong>.
        </li>
        <li>
          Choose <strong>Add custom connector</strong>, name it <em>{app.name}</em> and paste <code className="break-all font-mono text-xs">{url}</code>.
        </li>
        <li>
          Select <strong>Connect</strong> and sign in with your work account when asked.
        </li>
        <li>Ask Claude to make something, such as a dashboard or a deck. It publishes to {app.name}, privately, and gives you the link.</li>
      </ol>
    ),
  },
  {
    id: 'chatgpt',
    name: 'ChatGPT',
    steps: (url: string, app: AppName) => (
      <ol className="list-decimal space-y-1.5 pl-5">
        <li>
          In ChatGPT open <strong>Settings → Apps &amp; Connectors</strong>. Custom connectors may need developer mode, or a workspace admin to allow them.
        </li>
        <li>
          Create a connector named <em>{app.name}</em> with the URL <code className="break-all font-mono text-xs">{url}</code> and OAuth authentication.
        </li>
        <li>Sign in with your work account when asked, then enable the connector in a chat.</li>
      </ol>
    ),
  },
  {
    id: 'codex',
    name: 'Codex',
    steps: (url: string, app: AppName) => (
      <div className="space-y-2">
        <p>
          Add this to <code className="font-mono text-xs">~/.codex/config.toml</code>, then sign in when Codex prompts you:
        </p>
        <pre className="overflow-x-auto rounded-md bg-zinc-100 p-3 font-mono text-xs dark:bg-zinc-950">{`[mcp_servers.${app.slug}]\nurl = "${url}"`}</pre>
      </div>
    ),
  },
  {
    id: 'claude-code',
    name: 'Claude Code',
    steps: (url: string, app: AppName) => (
      <div className="space-y-2">
        <p>
          Run this, then use <code className="font-mono text-xs">/mcp</code> in Claude Code to sign in:
        </p>
        <pre className="overflow-x-auto rounded-md bg-zinc-100 p-3 font-mono text-xs dark:bg-zinc-950">{`claude mcp add --transport http ${app.slug} ${url}`}</pre>
      </div>
    ),
  },
  {
    id: 'editors',
    name: 'Cursor / VS Code',
    steps: (url: string, app: AppName) => (
      <div className="space-y-2">
        <p>Add an HTTP MCP server to your editor's MCP configuration:</p>
        <pre className="overflow-x-auto rounded-md bg-zinc-100 p-3 font-mono text-xs dark:bg-zinc-950">{`{ "servers": { "${app.slug}": { "type": "http", "url": "${url}" } } }`}</pre>
      </div>
    ),
  },
]

export function ConnectPage() {
  const [info, setInfo] = useState<ConnectInfo | null>(null)
  const app = useAppName()
  const [tab, setTab] = useState('claude')
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    const load = () => api.get<ConnectInfo>('/api/v1/connect').then(setInfo).catch(setError)
    load()
    const t = setInterval(load, 5000)
    return () => clearInterval(t)
  }, [])

  const client = clients.find((c) => c.id === tab)!
  return (
    <div className="space-y-8">
      <PageHeader title="Connect your assistant" description={`Add ${app.name} once, then ask your assistant to publish what it makes.`} />
      <ErrorBanner error={error} />
      {info && (
        <>
          <Card className="space-y-3 p-5">
            <h2 className="text-sm font-semibold">Connector URL</h2>
            <CopyLine value={info.mcpUrl} />
            <div className="flex items-center gap-2 text-sm">
              {info.lastSeen ? (
                <>
                  <CheckCircle2 size={16} className="text-accent" /> Connected. Your assistant last used{' '}
                  <code className="font-mono text-xs">{info.lastSeen.tool}</code> {relativeTime(info.lastSeen.at)}.
                </>
              ) : (
                <>
                  <CircleDashed size={16} className="text-zinc-400" /> Waiting for your assistant's first request…
                </>
              )}
            </div>
          </Card>

          <ClaudePlugin info={info} app={app} />

          <section>
            <h2 className="mb-1 text-sm font-semibold">Or add the connector by hand</h2>
            <div className="mb-3 flex gap-1 overflow-x-auto overflow-y-hidden shadow-[inset_0_-1px_0] shadow-zinc-200 [scrollbar-width:none] dark:shadow-zinc-800">
              {clients.map((c) => (
                <button
                  type="button"
                  key={c.id}
                  onClick={() => setTab(c.id)}
                  className={`whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium ${tab === c.id ? 'border-accent' : 'border-transparent text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200'}`}
                >
                  {c.name}
                </button>
              ))}
            </div>
            <div className="max-w-2xl text-sm leading-relaxed text-zinc-700 dark:text-zinc-300">{client.steps(info.mcpUrl, app)}</div>
          </section>

          <Card className="space-y-3 p-5">
            <div>
              <h2 className="text-sm font-semibold">Make {app.name} your default</h2>
              <p className="text-sm text-zinc-500">
                Once connected, {app.name} asks assistants to publish here by default. Your own instructions carry the most weight, especially when other
                publishing tools are connected too, so add this line to them: Claude project or personal instructions,{' '}
                <code className="font-mono text-xs">CLAUDE.md</code> for Claude Code, or <code className="font-mono text-xs">AGENTS.md</code> for Codex.
              </p>
            </div>
            <CopyLine value={defaultLine(app.name)} wrap />
          </Card>

          <Card className="flex flex-wrap items-center justify-between gap-3 p-5">
            <div className="min-w-0 flex-1">
              <h2 className="text-sm font-semibold">Skill on its own</h2>
              <p className="text-sm text-zinc-500">
                For other assistants that support skills, or a Claude organisation that only allows skills. The Claude plugin above already includes it.
              </p>
            </div>
            <div className="flex gap-4">
              <a href={info.skillUrl} className="inline-flex items-center gap-2 text-sm font-medium text-accent hover:underline">
                <Download size={16} /> SKILL.md
              </a>
              <a href={info.skillZipUrl} className="inline-flex items-center gap-2 text-sm font-medium text-accent hover:underline">
                <Download size={16} /> {info.skillName}-skill.zip
              </a>
            </div>
          </Card>

          <ApiKeys baseUrl={info.baseUrl} />
        </>
      )}
    </div>
  )
}

function ApiKeys({ baseUrl }: { baseUrl: string }) {
  const [keys, setKeys] = useState<ApiKey[]>([])
  const [label, setLabel] = useState('')
  const [created, setCreated] = useState<string | null>(null)
  const [error, setError] = useState<unknown>(null)
  const load = useCallback(
    () =>
      api
        .get<{ keys: ApiKey[] }>('/api/v1/keys')
        .then((r) => setKeys(r.keys))
        .catch(setError),
    [],
  )
  useEffect(() => {
    load()
  }, [load])

  return (
    <section className="space-y-3">
      <div>
        <h2 className="flex items-center gap-2 text-sm font-semibold">
          <KeyRound size={16} /> Command line and API keys
        </h2>
        <p className="mt-1 text-sm text-zinc-500">
          For scripts and CI. On your own machine, <code className="font-mono text-xs">postview login --server {baseUrl}</code> is easier.
        </p>
      </div>
      <ErrorBanner error={error} />
      {created && (
        <div className="space-y-2 rounded-md border border-accent/40 bg-accent-soft/40 p-3 text-sm dark:bg-teal-950/40">
          <p>Copy this key now. It won't be shown again.</p>
          <CopyLine value={created} />
        </div>
      )}
      <form
        className="flex flex-wrap gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          api
            .post<{ key: string }>('/api/v1/keys', { label })
            .then((k) => {
              setCreated(k.key)
              setLabel('')
              load()
            })
            .catch(setError)
        }}
      >
        <Input aria-label="Key label" placeholder="Label, e.g. CI deploys" value={label} onChange={(e) => setLabel(e.target.value)} className="max-w-xs" />
        <Button type="submit" variant="secondary">
          Create key
        </Button>
      </form>
      {keys.length > 0 && (
        <Card className="divide-y divide-zinc-200 dark:divide-zinc-800">
          {keys.map((k) => (
            <div key={k.id} className="flex flex-wrap items-center gap-3 px-4 py-2.5 text-sm">
              <span className="min-w-0 flex-1 truncate">{k.label}</span>
              <code className="font-mono text-xs text-zinc-500">{k.prefix}…</code>
              <span className="text-xs text-zinc-500">{k.lastUsedAt ? `used ${relativeTime(k.lastUsedAt)}` : 'never used'}</span>
              <button
                type="button"
                className="rounded p-1 text-zinc-500 hover:bg-zinc-100 dark:hover:bg-zinc-800"
                aria-label="Revoke"
                onClick={() => api.del(`/api/v1/keys/${k.id}`).then(load).catch(setError)}
              >
                <Trash2 size={15} />
              </button>
            </div>
          ))}
        </Card>
      )}
    </section>
  )
}
