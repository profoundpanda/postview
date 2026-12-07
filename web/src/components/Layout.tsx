import { NavLink, Outlet } from 'react-router-dom'
import { LogOut } from 'lucide-react'
import { useAppName, useSession } from '../context/session'
import { Avatar } from './ui'

const linkClass = ({ isActive }: { isActive: boolean }) =>
  `rounded-md px-3 py-1.5 text-sm font-medium ${isActive ? 'bg-zinc-100 text-zinc-900 dark:bg-zinc-800 dark:text-white' : 'text-zinc-600 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-white'}`

export function Layout() {
  const { session, signOut } = useSession()
  const app = useAppName()
  const user = session?.user
  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-40 border-b border-zinc-200 bg-white/90 backdrop-blur dark:border-zinc-800 dark:bg-zinc-950/90">
        <div className="mx-auto flex max-w-6xl items-center gap-4 px-4 py-2.5 sm:px-6">
          <NavLink to="/" className="flex items-center gap-2 font-semibold tracking-tight">
            <span className="inline-block h-5 w-5 rounded bg-accent" aria-hidden />
            {app.name}
          </NavLink>
          <nav className="flex flex-1 items-center gap-1 overflow-x-auto">
            <NavLink to="/" end className={linkClass}>
              Artifacts
            </NavLink>
            <NavLink to="/tags" className={linkClass}>
              Tags
            </NavLink>
            <NavLink to="/connect" className={linkClass}>
              Connect
            </NavLink>
            {user?.role === 'admin' && (
              <NavLink to="/admin" className={linkClass}>
                Admin
              </NavLink>
            )}
          </nav>
          {user && (
            <div className="flex items-center gap-2">
              <Avatar name={user.name || user.email} src={user.avatarUrl} />
              <span className="hidden text-sm text-zinc-600 sm:inline dark:text-zinc-400">{user.email}</span>
              <button
                type="button"
                onClick={signOut}
                className="rounded-md p-1.5 text-zinc-500 hover:bg-zinc-100 dark:hover:bg-zinc-800"
                aria-label="Sign out"
                title="Sign out"
              >
                <LogOut size={16} />
              </button>
            </div>
          )}
        </div>
      </header>
      <main className="mx-auto max-w-6xl px-4 py-8 sm:px-6">
        <Outlet />
      </main>
    </div>
  )
}

export function CenteredPage({ children }: { children: React.ReactNode }) {
  const app = useAppName()
  return (
    <div className="flex min-h-screen items-start justify-center px-4 pt-[12vh]">
      <div className="w-full max-w-md">
        <div className="mb-6 flex items-center gap-2 font-semibold tracking-tight">
          <span className="inline-block h-5 w-5 rounded bg-accent" aria-hidden />
          {app.name}
        </div>
        {children}
      </div>
    </div>
  )
}
