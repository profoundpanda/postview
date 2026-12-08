export type Role = 'admin' | 'member'
export type AccessLevel = 'private' | 'public' | 'public_password' | 'internal_view' | 'internal_write'

export interface User {
  id: string
  email: string
  name: string
  avatarUrl?: string
  role: Role
  createdAt: string
  disabledAt?: string
}

export interface Invite {
  email: string
  role: Role
  invitedBy: string
  createdAt: string
}

export interface Provider {
  id: string
  name: string
  startUrl: string
}

export interface SessionView {
  appName: string
  appSlug: string
  user: User | null
  providers: Provider[]
  setupNeeded: boolean
  signInDomains?: string[]
  contentDomain: string
  baseUrl: string
  defaultAccess: AccessLevel
}

export interface Check {
  id: string
  label: string
  ok: boolean
  detail?: string
  blocker: boolean
}

export interface SetupStatus {
  needed: boolean
  checks: Check[]
  googleConfigured: boolean
  googleReady: boolean
  allowedDomains: string[]
  domainsPinned: boolean
  redirectUri: string
}

export interface AuditEntry {
  id: number
  at: string
  actorEmail?: string
  action: string
  targetType?: string
  targetId?: string
  detail?: unknown
}

export interface Person {
  id: string
  name: string
  email: string
  avatarUrl?: string
}

export interface Artifact {
  id: string
  slug: string
  title: string
  description: string
  tags: string[]
  kind: string
  ownerId: string
  access: AccessLevel
  currentVersion: number
  createdAt: string
  updatedAt: string
  deletedAt?: string
  url: string
  owner?: Person
  hasPassword: boolean
  permissions: { canWrite: boolean; canManage: boolean }
  sharedWith?: Share[]
}

export type GrantRole = 'view' | 'write'

export interface Grant {
  type: 'user' | 'group'
  id: string
  role: GrantRole
}

export interface Share extends Grant {
  name: string
  email?: string
}

export interface Group {
  id: string
  name: string
  description: string
  memberIds: string[]
  createdAt: string
}

export interface Tag {
  name: string
  artifacts: number
  createdAt: string
}

export interface Revision {
  id: string
  versionId: string
  kind: string
  replacedBy: string
  replacedAt: string
}

export interface Version {
  id: string
  number: number
  kind: string
  message?: string
  createdBy: string
  createdAt: string
  updatedAt: string
  author?: Person
  revisions?: Revision[]
  url: string
}

export interface PublishResult {
  artifact: Artifact
  version: Version
  created: boolean
  url: string
  mode: 'new' | 'overwrite'
}
