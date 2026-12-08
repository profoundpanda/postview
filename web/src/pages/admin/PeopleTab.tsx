import { useCallback, useEffect, useState } from 'react'
import { Avatar, Badge, Button, Card, ErrorBanner, Input, Select, Spinner } from '../../components/ui'
import { api } from '../../lib/api'
import { relativeTime } from '../../lib/format'
import type { Invite, Role, User } from '../../lib/types'
import { useSession } from '../../context/session'

export function PeopleTab() {
  const { session } = useSession()
  const [people, setPeople] = useState<{ users: User[]; invites: Invite[] } | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('member')

  const load = useCallback(
    () =>
      api
        .get<{ users: User[]; invites: Invite[] | null }>('/api/v1/people')
        .then((p) => setPeople({ users: p.users ?? [], invites: p.invites ?? [] }))
        .catch(setError),
    [],
  )
  useEffect(() => {
    load()
  }, [load])

  async function run(fn: () => Promise<unknown>) {
    setError(null)
    try {
      await fn()
      await load()
    } catch (e) {
      setError(e)
    }
  }

  if (!people) return error ? <ErrorBanner error={error} /> : <Spinner />

  return (
    <div className="space-y-6">
      <ErrorBanner error={error} />
      <Card className="p-4">
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            run(() => api.post('/api/v1/invites', { email, role })).then(() => setEmail(''))
          }}
        >
          <div className="min-w-56 flex-1">
            <label className="mb-1.5 block text-sm font-medium" htmlFor="invite-email">
              Invite someone
            </label>
            <Input id="invite-email" type="email" required placeholder="name@company.com" value={email} onChange={(e) => setEmail(e.target.value)} />
          </div>
          <Select aria-label="Role" value={role} onChange={(e) => setRole(e.target.value as Role)} className="w-32">
            <option value="member">Member</option>
            <option value="admin">Admin</option>
          </Select>
          <Button type="submit">Invite</Button>
        </form>
        <p className="mt-2 text-xs text-zinc-500">Invited people sign in with Google at {session?.baseUrl}/login. Share that link with them.</p>
      </Card>

      {people.invites.length > 0 && (
        <section>
          <h3 className="mb-2 text-sm font-semibold">Pending invites</h3>
          <Card className="divide-y divide-zinc-200 dark:divide-zinc-800">
            {people.invites.map((inv) => (
              <div key={inv.email} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
                <span className="min-w-0 flex-1 truncate">{inv.email}</span>
                <Badge>{inv.role}</Badge>
                <span className="text-xs text-zinc-500">invited {relativeTime(inv.createdAt)}</span>
                <Button variant="ghost" onClick={() => run(() => api.del(`/api/v1/invites/${encodeURIComponent(inv.email)}`))}>
                  Revoke
                </Button>
              </div>
            ))}
          </Card>
        </section>
      )}

      <section>
        <h3 className="mb-2 text-sm font-semibold">Members</h3>
        <Card className="divide-y divide-zinc-200 dark:divide-zinc-800">
          {people.users.map((u) => (
            <div key={u.id} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
              <Avatar name={u.name || u.email} src={u.avatarUrl} />
              <div className="min-w-0 flex-1">
                <div className="truncate font-medium">{u.name || u.email}</div>
                <div className="truncate text-xs text-zinc-500">{u.email}</div>
              </div>
              {u.disabledAt && <Badge tone="danger">disabled</Badge>}
              <Select
                aria-label={`Role for ${u.email}`}
                value={u.role}
                className="w-32"
                onChange={(e) => run(() => api.patch(`/api/v1/users/${u.id}`, { role: e.target.value }))}
              >
                <option value="member">Member</option>
                <option value="admin">Admin</option>
              </Select>
              {u.id !== session?.user?.id && (
                <Button variant="ghost" onClick={() => run(() => api.patch(`/api/v1/users/${u.id}`, { disabled: !u.disabledAt }))}>
                  {u.disabledAt ? 'Enable' : 'Disable'}
                </Button>
              )}
            </div>
          ))}
        </Card>
      </section>
    </div>
  )
}
