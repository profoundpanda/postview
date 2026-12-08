import { Users, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api } from '../lib/api'
import type { Grant, GrantRole, Group, Share, User } from '../lib/types'
import { Avatar, Button, Select } from './ui'

const roleLabels: Record<GrantRole, string> = { view: 'Can view', write: 'Can edit' }

// SharedWith lists and edits the people and groups an artifact is shared with, on top of its access level.
export function SharedWith({ shares, ownerId, onSave }: { shares: Share[]; ownerId: string; onSave: (grants: Grant[]) => Promise<void> }) {
  const [groups, setGroups] = useState<Group[] | null>(null)
  const [users, setUsers] = useState<User[] | null>(null)
  const [choice, setChoice] = useState('')
  const [role, setRole] = useState<GrantRole>('view')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api
      .get<{ groups: Group[] }>('/api/v1/groups')
      .then((r) => setGroups(r.groups))
      .catch(() => setGroups([]))
    api
      .get<{ users: User[] }>('/api/v1/people')
      .then((r) => setUsers(r.users.filter((u) => !u.disabledAt)))
      .catch(() => setUsers([]))
  }, [])

  const grants: Grant[] = shares.map(({ type, id, role }) => ({ type, id, role }))
  const taken = new Set(shares.map((s) => `${s.type}:${s.id}`))
  const groupOptions = (groups ?? []).filter((g) => !taken.has(`group:${g.id}`))
  const userOptions = (users ?? []).filter((u) => u.id !== ownerId && !taken.has(`user:${u.id}`))

  async function save(next: Grant[]) {
    setBusy(true)
    try {
      await onSave(next)
      return true
    } catch {
      return false
    } finally {
      setBusy(false)
    }
  }

  async function add() {
    const [type, id] = choice.split(':') as ['user' | 'group', string]
    if (!id) return
    if (await save([...grants, { type, id, role }])) setChoice('')
  }

  return (
    <div className="space-y-3">
      <div>
        <h2 className="text-sm font-semibold">Shared with</h2>
        <p className="text-sm text-zinc-500">These people and groups can open it whatever the setting above, and edit it if you allow.</p>
      </div>
      {shares.length > 0 && (
        <ul className="divide-y divide-zinc-100 rounded-lg ring-1 ring-zinc-200 dark:divide-zinc-800 dark:ring-zinc-800">
          {shares.map((s) => (
            <li key={`${s.type}:${s.id}`} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
              {s.type === 'group' ? (
                <span className="flex size-7 items-center justify-center rounded-full bg-zinc-100 text-zinc-600 dark:bg-zinc-800 dark:text-zinc-300">
                  <Users size={14} />
                </span>
              ) : (
                <Avatar name={s.name || s.email || '?'} />
              )}
              <div className="min-w-0 flex-1">
                <div className="truncate font-medium">{s.name || s.email || 'Unknown'}</div>
                <div className="truncate text-xs text-zinc-500">{s.type === 'group' ? 'Group' : s.email}</div>
              </div>
              <Select
                aria-label={`Role for ${s.name || s.email}`}
                value={s.role}
                disabled={busy}
                className="w-32 py-1"
                onChange={(e) => save(grants.map((g) => (g.type === s.type && g.id === s.id ? { ...g, role: e.target.value as GrantRole } : g)))}
              >
                <option value="view">{roleLabels.view}</option>
                <option value="write">{roleLabels.write}</option>
              </Select>
              <Button
                variant="ghost"
                aria-label={`Stop sharing with ${s.name || s.email}`}
                disabled={busy}
                onClick={() => save(grants.filter((g) => !(g.type === s.type && g.id === s.id)))}
              >
                <X size={15} />
              </Button>
            </li>
          ))}
        </ul>
      )}
      <form
        className="flex flex-wrap gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          add()
        }}
      >
        <Select aria-label="Share with" value={choice} onChange={(e) => setChoice(e.target.value)} className="min-w-52 flex-1">
          <option value="">Add a person or group…</option>
          {groupOptions.length > 0 && (
            <optgroup label="Groups">
              {groupOptions.map((g) => (
                <option key={g.id} value={`group:${g.id}`}>
                  {g.name} ({g.memberIds.length})
                </option>
              ))}
            </optgroup>
          )}
          {userOptions.length > 0 && (
            <optgroup label="People">
              {userOptions.map((u) => (
                <option key={u.id} value={`user:${u.id}`}>
                  {u.name ? `${u.name} (${u.email})` : u.email}
                </option>
              ))}
            </optgroup>
          )}
        </Select>
        <Select aria-label="Role" value={role} onChange={(e) => setRole(e.target.value as GrantRole)} className="w-32">
          <option value="view">{roleLabels.view}</option>
          <option value="write">{roleLabels.write}</option>
        </Select>
        <Button type="submit" variant="secondary" disabled={busy || !choice}>
          Share
        </Button>
      </form>
    </div>
  )
}
