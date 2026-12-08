import { Users } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { Avatar, Button, Card, Empty, ErrorBanner, Input, Modal, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import type { Group, User } from '../../lib/types'

export function GroupsTab() {
  const [groups, setGroups] = useState<Group[] | null>(null)
  const [users, setUsers] = useState<User[]>([])
  const [error, setError] = useState<unknown>(null)
  const [name, setName] = useState('')
  const [editing, setEditing] = useState<Group | null>(null)

  const load = useCallback(async () => {
    try {
      const [g, p] = await Promise.all([api.get<{ groups: Group[] }>('/api/v1/groups'), api.get<{ users: User[] }>('/api/v1/people')])
      setGroups(g.groups)
      setUsers(p.users)
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => {
    load()
  }, [load])

  async function run(fn: () => Promise<unknown>) {
    setError(null)
    try {
      await fn()
      await load()
      return true
    } catch (e) {
      setError(e)
      return false
    }
  }

  if (!groups) return error ? <ErrorBanner error={error} /> : <Spinner />
  const byId = new Map(users.map((u) => [u.id, u]))

  return (
    <div className="space-y-6">
      <ErrorBanner error={error} />
      <Card className="p-4">
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={async (e) => {
            e.preventDefault()
            if (await run(() => api.post('/api/v1/admin/groups', { name }))) setName('')
          }}
        >
          <div className="min-w-56 flex-1">
            <label className="mb-1.5 block text-sm font-medium" htmlFor="group-name">
              New group
            </label>
            <Input id="group-name" required maxLength={60} placeholder="Finance" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <Button type="submit">Create</Button>
        </form>
        <p className="mt-2 text-xs text-zinc-500">Owners can share an artifact with a group instead of the whole organisation.</p>
      </Card>

      {groups.length === 0 ? (
        <Empty title="No groups yet">Create one, then add members to it.</Empty>
      ) : (
        <Card className="divide-y divide-zinc-200 dark:divide-zinc-800">
          {groups.map((g) => (
            <div key={g.id} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
              <span className="flex size-7 items-center justify-center rounded-full bg-zinc-100 text-zinc-600 dark:bg-zinc-800 dark:text-zinc-300">
                <Users size={14} />
              </span>
              <div className="min-w-0 flex-1">
                <div className="truncate font-medium">{g.name}</div>
                <div className="truncate text-xs text-zinc-500">
                  {g.memberIds.length === 0
                    ? 'No members'
                    : g.memberIds
                        .map((id) => byId.get(id))
                        .map((u) => u?.name || u?.email || 'Unknown')
                        .join(', ')}
                </div>
              </div>
              <Button variant="secondary" onClick={() => setEditing(g)}>
                Edit
              </Button>
              <Button
                variant="ghost"
                onClick={() => {
                  if (confirm(`Delete "${g.name}"? Artifacts shared with it stop being shared with its members.`))
                    run(() => api.del(`/api/v1/admin/groups/${g.id}`))
                }}
              >
                Delete
              </Button>
            </div>
          ))}
        </Card>
      )}

      {editing && (
        <EditGroup
          group={editing}
          users={users.filter((u) => !u.disabledAt || editing.memberIds.includes(u.id))}
          onClose={() => setEditing(null)}
          onSave={async (next, memberIds) => {
            const ok = await run(async () => {
              if (next.name !== editing.name || next.description !== editing.description)
                await api.patch(`/api/v1/admin/groups/${editing.id}`, { name: next.name, description: next.description })
              await api.put(`/api/v1/admin/groups/${editing.id}/members`, { memberIds })
            })
            if (ok) setEditing(null)
          }}
        />
      )}
    </div>
  )
}

function EditGroup({
  group,
  users,
  onClose,
  onSave,
}: {
  group: Group
  users: User[]
  onClose: () => void
  onSave: (g: { name: string; description: string }, memberIds: string[]) => Promise<void>
}) {
  const [name, setName] = useState(group.name)
  const [description, setDescription] = useState(group.description)
  const [members, setMembers] = useState(new Set(group.memberIds))
  const [filter, setFilter] = useState('')
  const [busy, setBusy] = useState(false)
  const q = filter.trim().toLowerCase()
  const shown = users.filter((u) => !q || u.email.toLowerCase().includes(q) || u.name.toLowerCase().includes(q))

  return (
    <Modal
      title={`Edit ${group.name}`}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            disabled={busy || !name.trim()}
            onClick={async () => {
              setBusy(true)
              await onSave({ name, description }, [...members])
              setBusy(false)
            }}
          >
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-2 sm:grid-cols-2">
          <Input aria-label="Name" maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />
          <Input
            aria-label="Description"
            placeholder="Description (optional)"
            maxLength={300}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </div>
        <div>
          <div className="mb-2 flex items-center justify-between gap-2">
            <span className="text-sm font-medium">Members ({members.size})</span>
            <Input aria-label="Filter people" placeholder="Filter" className="max-w-48 py-1" value={filter} onChange={(e) => setFilter(e.target.value)} />
          </div>
          <ul className="max-h-72 divide-y divide-zinc-100 overflow-y-auto rounded-lg ring-1 ring-zinc-200 dark:divide-zinc-800 dark:ring-zinc-800">
            {shown.map((u) => (
              <li key={u.id}>
                <label className="flex cursor-pointer items-center gap-3 px-3 py-2 text-sm">
                  <input
                    type="checkbox"
                    checked={members.has(u.id)}
                    onChange={(e) => {
                      const next = new Set(members)
                      if (e.target.checked) next.add(u.id)
                      else next.delete(u.id)
                      setMembers(next)
                    }}
                  />
                  <Avatar name={u.name || u.email} src={u.avatarUrl} size={24} />
                  <span className="min-w-0 flex-1 truncate">{u.name || u.email}</span>
                  <span className="truncate text-xs text-zinc-500">{u.email}</span>
                </label>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </Modal>
  )
}
