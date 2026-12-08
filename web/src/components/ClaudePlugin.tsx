import { Download } from 'lucide-react'
import { useState } from 'react'
import type { AppName } from '../context/session'
import { CopyLine } from '../pages/SetupPage'
import { Card } from './ui'

interface Urls {
  mcpUrl: string
  pluginUrl: string
  marketplaceUrl: string
  skillName: string
}

const audiences = [
  { id: 'org', label: 'Whole organisation' },
  { id: 'me', label: 'Just me' },
  { id: 'code', label: 'Claude Code' },
] as const

type Audience = (typeof audiences)[number]['id']

// ClaudePlugin offers the plugin that bundles the skill and the connector, for an org owner, one person, or Claude Code.
export function ClaudePlugin({ info, app }: { info: Urls; app: AppName }) {
  const [audience, setAudience] = useState<Audience>('org')
  const download = (
    <a href={info.pluginUrl} className="inline-flex items-center gap-1.5 font-medium text-accent hover:underline">
      <Download size={15} /> {info.skillName}.zip
    </a>
  )

  return (
    <Card className="space-y-4 p-5">
      <div>
        <h2 className="text-sm font-semibold">Claude plugin</h2>
        <p className="text-sm text-zinc-500">
          Recommended for Claude. One install adds the {app.name} connector and the skill that tells Claude when and how to publish here.
        </p>
      </div>
      <div className="flex gap-1 overflow-x-auto overflow-y-hidden shadow-[inset_0_-1px_0] shadow-zinc-200 [scrollbar-width:none] dark:shadow-zinc-800">
        {audiences.map((a) => (
          <button
            type="button"
            key={a.id}
            onClick={() => setAudience(a.id)}
            className={`whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium ${audience === a.id ? 'border-accent' : 'border-transparent text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200'}`}
          >
            {a.label}
          </button>
        ))}
      </div>
      <div className="max-w-2xl text-sm leading-relaxed text-zinc-700 dark:text-zinc-300">
        {audience === 'org' && (
          <ol className="list-decimal space-y-1.5 pl-5">
            <li>For a Claude Team or Enterprise owner. Download {download}.</li>
            <li>
              In Claude open <strong>Organization settings → Plugins &amp; skills</strong>, choose <strong>Add → Upload plugin</strong> and pick the file. Set
              it to <strong>Installed for everyone</strong> (or <strong>Required</strong>).
            </li>
            <li>
              In <strong>Organization settings → Connectors</strong>, add a custom connector named <em>{app.name}</em> with{' '}
              <code className="break-all font-mono text-xs">{info.mcpUrl}</code>. Installing a plugin doesn't add its connector for you.
            </li>
            <li>Everyone then connects it once and signs in with their work account. The skill also reaches Claude Code for people signed in there.</li>
            <li>When {app.name} is upgraded, upload the new file the same way; it replaces the old version.</li>
          </ol>
        )}
        {audience === 'me' && (
          <ol className="list-decimal space-y-1.5 pl-5">
            <li>Download {download}.</li>
            <li>
              In Claude (desktop app or web) open your plugins, choose <strong>Add → Upload plugin</strong> and pick the file.
            </li>
            <li>
              On the plugin's page, connect <em>{app.name}</em> under <strong>Connectors</strong> and sign in with your work account.
            </li>
            <li>It syncs to Claude Code too, at its next start.</li>
          </ol>
        )}
        {audience === 'code' && (
          <div className="space-y-2">
            <p>Skip this if the plugin is already on your Claude account: Claude Code picks it up. Otherwise run:</p>
            <CopyLine value={`claude plugin marketplace add ${info.marketplaceUrl}`} wrap />
            <CopyLine value={`claude plugin install ${info.skillName}@${info.skillName}`} wrap />
            <p className="text-zinc-500">
              Then run <code className="font-mono text-xs">/mcp</code> in Claude Code and sign in to <em>{info.skillName}</em>. Updates arrive with{' '}
              <code className="font-mono text-xs">claude plugin marketplace update</code>.
            </p>
          </div>
        )}
      </div>
    </Card>
  )
}
