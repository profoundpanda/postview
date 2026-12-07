# Open-source self-hosted artifact server: spec & build plan

Status: **Plan of record; milestones M0–M7 implemented.** Where the implementation deliberately differs from the original plan, the text below has been updated to match it. The working name in this doc is `postview`.

---

## 1. Product

A self-hosted server where anyone on a team can say "publish this" to their AI assistant and get back a link that only the right people can open. It hosts slides, sheets, PDFs, static web apps, and web apps with their own live data store.

**Goals**

1. **Works from the assistants people already use**: Claude Desktop/web, ChatGPT desktop/web, Codex, Claude Code. Setup is one time and needs no terminal.
2. **Easy to self-host** for a developer who follows the repo's instructions with an agent's help. Minimal, cheap infrastructure: one container, one disk. An admin panel handles configuration after first boot.
3. **Google sign-in** to start, behind an interface that takes other providers later.
4. **Simple access model**: public, public with password, internal view, internal write.
5. **Artifact types**: slides, sheets, PDF, static web apps, and data-backed web apps.
6. **Publish semantics**: overwrite the current version, or publish a new version.

**Non-goals for v1**: comments/review, multi-tenancy (workspaces), user-supplied server code, auth providers other than Google, high availability.

---

## 2. Decisions (quick reference)

| Area | Decision |
|---|---|
| Runtime | One Go binary, `postview serve`, with the dashboard embedded. Shipped as a Docker image. |
| Infra | One container plus one local block disk mounted at `/data`. A reverse proxy for TLS (Caddy in the reference setup). Optional object-storage bucket for backups. |
| Metadata | SQLite (`/data/meta.db`) behind `store.Store`. |
| Files | Content-addressed blobs on disk (`/data/blobs/`) behind `blob.Store`. |
| App data | One SQLite file per artifact (`/data/apps/{id}/app.db`) with a change log and current state. It syncs to browsers as **live collections**. |
| Tenancy | Single tenant: one instance is one organization. |
| Human auth | Google OIDC via `auth.Provider`. Members are admitted by allowed email domain or by invite. |
| Agent auth | Remote MCP with OAuth 2.1; the instance is its own authorization server, and login is delegated to the auth provider. API keys for CI. |
| Reachability | **v1 assumes the instance is reachable from the public internet** (behind its own Google sign-in). That is what lets the vendor-hosted connectors of claude.ai and ChatGPT call it. Internal-only installs (local stdio MCP, `.mcpb`) come later. |
| Roles | `admin`, `member`. |
| Access levels | `public`, `public_password`, `internal_view`, `internal_write`. |
| Origins | Dashboard, API and MCP on `BASE_URL`. Each artifact on `{slug}.{CONTENT_DOMAIN}`. |
| Versioning | Integer versions. Publish mode `overwrite` (replace current) or `new` (add a version). App data is independent of versions. |
| Config | Bootstrap via env vars; everything else in the admin panel, stored in `meta.db`. |
| Deployment docs | One agent-followable `DEPLOY.md` (invariants plus a reference compose setup) instead of per-cloud IaC modules. |

---

## 3. Clients and one-time setup

### 3.1 Connection methods

The instance is internet-reachable (§2), so **one remote MCP endpoint serves every assistant**. There is nothing to install.

| Method | How the user sets it up |
|---|---|
| **Remote MCP** at `{BASE_URL}/mcp` with OAuth | Paste the URL into the assistant's connector settings, then sign in with Google in the browser window that opens |
| **CLI**: `postview publish` | `npm i -g` or a downloaded binary (developers and CI) |
| **Web upload** | Drag and drop in the dashboard |

### 3.2 Client matrix

Verify each row in M3, since vendors change connector UIs and requirements often:

| Client | How to add the remote MCP | Notes |
|---|---|---|
| Claude Desktop / claude.ai / Cowork | Settings → Connectors → Add custom connector | Primary target |
| ChatGPT desktop / web | Connector / apps settings (may require developer mode or an admin-enabled workspace setting) | Check plan and admin requirements |
| Codex (CLI / IDE / app) | HTTP MCP server in config; Connect page shows the snippet | |
| Claude Code | `claude mcp add --transport http …` | |
| Cursor / VS Code | Add an HTTP MCP server | Free, since both speak MCP |

### 3.3 The Connect page (`{BASE_URL}/connect`)

This is a single page that admins send to their team. It detects or lets the user pick their assistant, and shows one step plus a screenshot: "Copy this URL → Settings → Connectors → Add". It also shows the Codex/Claude Code snippets, and has a **Test connection** button that shows the last MCP call seen from this user. No terminal is required for Claude or ChatGPT users.

### 3.4 Agent skill / instructions

Exposed through MCP and also as a downloadable skill:

- The server's MCP `instructions` field and tool descriptions carry the essentials, so clients without skills still behave well. That means how to choose an artifact type, how to use the data SDK, and when to choose overwrite or new.
- A `SKILL.md` bundle with fuller guidance and examples (task tracker, poll, deck), for clients that support skills.

---

## 4. Access model

### 4.1 People

| Role | Who | Can |
|---|---|---|
| `admin` | The first user (claimed with a setup token) and anyone promoted | Everything; the admin panel |
| `member` | A Google account in an allowed domain, or an invited email | Create artifacts; access per the table below |
| anonymous | Everyone else | Only `public` / `public_password` artifacts |

### 4.2 Artifact access levels

Each artifact has one `access` value and one `owner_id`.

| Level | Anonymous | Member (not owner) | Owner / admin |
|---|---|---|---|
| `private` | — | — | manage |
| `public` | view | view | manage |
| `public_password` | view after password | view (no password) | manage |
| `internal_view` *(default)* | — | view | manage |
| `internal_write` | — | view + publish (overwrite or new) | manage |

Actions: `view` < `write` (publish) < `manage` (access, password, rename, restore, delete, data export/reset).

### 4.3 Data permissions are separate from content permissions

The access level governs the artifact's *content*. What a viewer can do with its *data* is set per collection (§7.4). So an `internal_view` task tracker still lets every member add tasks, without letting them republish the tracker.

### 4.4 Evaluation

`access.Can(principal, action, artifact)` is a rule chain: the first rule that doesn't abstain decides, and the default is deny. The v1 rules are `Admin`, then `Owner`, then `AccessLevel`. Later rules (per-user grants, groups, expiring links) slot into the chain. **Only the service layer calls it**; transports never check permissions on their own.

---

## 5. Artifact types

`artifact.Kind` is an interface plus a registry. Each kind detects from the uploaded files, optionally builds at publish time, and chooses how the file is served or viewed.

| Kind | Input | Served as |
|---|---|---|
| `site` | Directory or `.zip` with `index.html` | Static files. SPA fallback when `index.html` is at the root |
| `html` | Single `.html` | As is |
| `react` | Single `.jsx` / `.tsx` | Compiled at publish time with esbuild (Go library) against a **vendored runtime**: React, Tailwind, lucide-react, recharts, d3, lodash, Papa Parse, date-fns and the `postview` hooks. Works offline |
| `markdown` | `.md` | Rendered into a clean reading template |
| `slides` | `.pptx`, `.ppt`, `.odp`, `.key` | Converted to PDF with LibreOffice at publish time when it is installed (image built with `WITH_OFFICE=true`), shown one slide at a time with keyboard navigation and presenting. Without LibreOffice: download plus the embedded thumbnail. HTML decks publish as `html`. |
| `sheet` | `.xlsx`, `.xlsm`, `.csv`, `.tsv` | Converted to JSON at publish time (excelize), shown as a read-only grid with sheet tabs, plus download. Browsers never parse the uploaded file. |
| `pdf` | `.pdf` | pdf.js viewer plus download |
| `image` / `svg` | Image files | Viewer |

Every content-origin page can load the data SDK (§7). The `react`, `html` and `site` kinds get it injected automatically.

---

## 6. Publishing and versioning

### 6.1 Semantics

- **`mode: "new"`** creates version *n+1* and makes it current. Earlier versions stay at `/v{n}/`.
- **`mode: "overwrite"`** replaces the files of the current version; the version number stays the same. The previous files are kept as a hidden *revision* for 30 days (cheap, since blobs are content-addressed), so an accidental overwrite can be undone from the dashboard.
- **Defaults:** MCP tools default to `overwrite` when updating an artifact the same conversation created, and to `new` otherwise. The tool descriptions explain this, and the user can always say which they want.
- **Optimistic concurrency:** `expected_version` is optional. When it's set and stale, the publish returns 409 with the current version.
- **Restore:** restoring version *k* creates a new version whose manifest copies *k*.
- **App data is never versioned or reset by a publish.**

### 6.2 Protocol (kept)

`negotiate` (hash diff) → `upload` (missing blobs only) → `commit` (manifest, mode, message). Single text files skip negotiation: the MCP tool sends content inline and the server runs all three steps.

### 6.3 Getting files from assistants

| Situation | Path |
|---|---|
| Text artifact (HTML, JSX, MD, SVG, CSV) | `publish_artifact` with `content` inline |
| Binary or multi-file, and the assistant has a sandbox with network access | `begin_upload` returns signed PUT URLs → the sandbox uploads → `commit_upload` |
| Binary up to about 5 MB, no network from the sandbox | `upload_chunk` with base64 chunks, then `commit_upload` |
| No usable sandbox, or a file the user downloaded | `create_upload_link` returns a dashboard URL; the user drops the file there, and it attaches to the pending artifact with the access already set |

### 6.4 MCP tools (v1)

`publish_artifact`, `begin_upload`, `upload_chunk`, `commit_upload`, `create_upload_link`, `list_artifacts` (filter by words or tags), `list_tags`, `get_artifact` (versions, access, link), `update_details` (title, description, tags), `set_access` (level and optional password), `restore_version`, `archive_artifact`, `get_app_data` (owner only, read-only snapshot of collections for debugging).

---

## 7. App data: live collections

### 7.1 Model

Each artifact can have collections of JSON documents. The server is the source of truth. Browsers keep a live copy of the collections they're allowed to read, and query them locally.

In `/data/apps/{id}/app.db`:

```
changes  seq INTEGER PK, collection, doc_id, op ('put'|'patch'|'delete'),
         patch JSON, actor_id, client_op_id, at
docs     collection, doc_id, data JSONB, owner_id, created_at, updated_at, version
         PK (collection, doc_id)
meta     key, value                -- retention cursor, schema hints
```

- **A write** is one transaction: check permission against the current document → append to `changes` → merge into `docs`. Constant cost; the log is never replayed to serve reads.
- **Conflicts** are resolved per field: the last writer wins, at field level. Every change is attributed, so it can be seen and undone.
- **Server-stamped fields** the client can't set: `_id`, `_owner`, `_created`, `_updated`, `_by`.
- **Retention:** the change log is kept for 90 days or 10k changes per artifact, whichever is larger. Current state lives in `docs` and is unaffected.

### 7.2 Sync protocol (on the artifact's content origin)

| Endpoint | Purpose |
|---|---|
| `GET /_pv/data/snapshot?c=tasks,people` | `{ cursor, collections: { tasks: [...] } }` from `docs` |
| `GET /_pv/data/events?cursor=N` (SSE) | Changes since the cursor; a "resnapshot" event if the cursor is older than retention |
| `POST /_pv/data/ops` | Batch of `{client_op_id, collection, op, doc_id?, patch}` → per-op ack (with `seq` and the stamped doc) or reject (with a reason) |
| `GET /_pv/me`, `GET /_pv/people` | The viewer, and members who can open this artifact |

The client applies ops optimistically, rolls back on reject, and deduplicates by `client_op_id`. Change events carry only documents the subscriber may read.

### 7.3 SDK (`/_pv/sdk.js`, plus `@postview/sdk` with React hooks)

```js
const me = await postview.me()                 // { id, name, email, avatar } | null
const people = await postview.people()
const tasks = postview.collection('tasks')

tasks.subscribe(docs => render(docs))          // live; React: const docs = useCollection('tasks')
await tasks.add({ title: 'Draft launch post', status: 'todo', assignee: me.id })
await tasks.update(id, { status: 'done' })
await tasks.remove(id)
await tasks.history(id)                        // [{ at, by, patch }]
```

`window.storage` compatibility: `get`, `set`, `delete` and `list` with a `shared` flag map onto a reserved `_kv` collection. Personal keys are namespaced by viewer. Existing Claude artifacts that use storage work unmodified, and a conformance test pins the API shape against Claude's documentation.

### 7.4 Collection permissions

Optional `postview.json` (or a `<script type="application/postview+json">` block in single-file artifacts):

```json
{ "collections": {
    "tasks":    { "read": "viewer", "create": "member", "update": "member", "delete": "own" },
    "settings": { "read": "viewer", "create": "editor", "update": "editor", "delete": "editor" } } }
```

| Value | Meaning |
|---|---|
| `viewer` | Anyone who can view the artifact (anonymous only on public levels, **read only**) |
| `member` | Signed-in members who can view |
| `own` | The document's creator, plus editors and owner |
| `editor` | Callers with `write` on the artifact |
| `owner` | Callers with `manage` |

**Default for undeclared collections:** `read: viewer, create: member, update: own, delete: own`. **Anonymous visitors can never write in v1.** Optional `schema` (JSON Schema) per collection is validated on write.

### 7.5 Limits (defaults, editable in the admin panel)

| Limit | Default |
|---|---|
| Data per artifact | 50 MB |
| Documents per collection | 10k |
| Document size | 256 KB |
| Ops per request | 100 |
| Writes per viewer per artifact | 20/s |
| Open SSE streams per viewer | 10 |

Collections over the document cap fail writes with a clear error. Paged server queries are a later extension.

---

## 8. Admin panel

Bootstrap with env vars only:

```
POSTVIEW_BASE_URL=https://artifacts.acme.com
POSTVIEW_CONTENT_DOMAIN=acme-usercontent.com
POSTVIEW_DATA_DIR=/data
POSTVIEW_GOOGLE_CLIENT_ID=...
POSTVIEW_GOOGLE_CLIENT_SECRET=...
# optional, for S3 backups: POSTVIEW_S3_ACCESS_KEY_ID / POSTVIEW_S3_SECRET_ACCESS_KEY
# Secrets are read only from the environment, never stored in the database.
```

**First run:**
1. The server prints a one-time **setup URL with a token** to the logs. This prevents someone else claiming a fresh instance.
2. The wizard:
   - checks DNS and TLS for both hostnames and checks storage
   - checks Google sign-in is configured, and shows the exact redirect URI if it isn't
   - sets allowed domains
   - makes the first Google login the admin

**Admin panel sections:**

| Section | Contents |
|---|---|
| Overview | Health, version, disk usage, last backup, update available |
| People | Members, invites (copy link; email if SMTP is configured), promote/demote, disable |
| Sign-in | Whether Google is configured, allowed domains, session length. The provider list is ready for more |
| Artifacts | All artifacts, owner, access, size, data size; change access, transfer owner, delete |
| Defaults & limits | Default access level, upload size, the data limits in §7.5 |
| Connect | The Connect page content, OAuth client list (revoke) |
| API keys | All keys, last used, revoke |
| Backups | Schedule, target (local directory or S3-compatible bucket), retention, "back up now", restore instructions |
| Audit log | Logins, publishes, access changes, deletes, admin actions; filter and export as JSON |

Settings live in `meta.db`, and changes take effect without a restart.

---

## 9. Hosting and durability

`DEPLOY.md` is written for an agent to follow. It states the **invariants** and gives a reference setup; the agent translates it into whatever IaC the developer uses (Terraform, Pulumi, CDK, Bicep, compose, Helm).

**Invariants**

1. **Exactly one** `postview` process per data directory. The binary takes `/data/postview.lock` and refuses a second instance.
2. `/data` is a **local or block disk** (EBS, Persistent Disk, Azure Managed Disk, local SSD), **never** NFS/SMB/EFS/Azure Files/Cloud Storage FUSE.
3. Two public DNS names: `BASE_URL` and a wildcard `*.CONTENT_DOMAIN`, both with TLS and reachable from the internet. This is required for claude.ai/ChatGPT connectors and for public artifacts; internal artifacts stay protected by sign-in, not by the network.
4. The proxy forwards `Host` and `X-Forwarded-*`, and allows SSE (no response buffering).
5. Backups go to storage that doesn't share the disk's failure domain (a bucket in another zone or region).

**Reference setup:** a VM with 2 vCPU and 2–4 GB RAM, a 30 GB SSD block disk, and `docker-compose.yml` (postview + Caddy) with a `Caddyfile` for wildcard TLS via a DNS challenge. Per-cloud notes cover which services to use and which to avoid.

**Built into the binary:**
- SQLite in WAL mode with `synchronous=FULL`.
- App databases open lazily and are held in an LRU pool; idle ones are checkpointed and closed.
- Graceful shutdown checkpoints everything.
- A disk-space guard rejects writes before the disk fills.
- Artifacts are archived, never deleted. An owner or admin can restore an archived artifact at any time.
- `postview backup` / `postview restore` use `VACUUM INTO` plus incremental blob copies.
- `/healthz` and `/readyz`.

---

## 10. Architecture

```
transports:  MCP (/mcp) · HTTP API (/api/v1) · Dashboard · Content server ({slug}.CONTENT_DOMAIN)
                │
service layer ──┤── access.Can()          (the only place permissions are decided)
                │
interfaces:  auth.Provider · store.Store · blob.Store · artifact.Kind · appdata.Engine · backup.Target
v1 impls:    google        · sqlite      · fs         · site/html/react/md/slides/sheet/pdf/image · changelog-sqlite · dir/s3
```

### 10.1 Security notes

- **Origin isolation:** each artifact has its own origin. Sessions are host-only `__Host-` cookies set through the one-time-token handoff, so artifact JavaScript can never reach the dashboard or another artifact.
- **Data endpoint checks:** data endpoints require JSON content-type, a custom header, and a matching `Origin`.
- **Passwords:** PBKDF2 hashing with attempt limiting. A copy is also sealed with AES-GCM under a key derived from the instance secret, so signed-in members can look a password up to share it outside the org (each lookup is audited; signing in already opens the artifact). Anyone holding both `meta.db` and the secret can read them.
- **No server-side fetches** of user-supplied URLs. Upload size caps.
- **Security headers:** content responses carry `X-Content-Type-Options` and `Referrer-Policy`. A permissive CSP by default, since artifacts load CDNs, and admin-tightenable.

---

## 11. Repository layout (new repo)

```
cmd/postview/            main: serve | publish | login | backup | restore | version
internal/
  server/                router, middleware, host classification, content server
  service/               use cases
  access/                rules, Can()
  auth/                  Provider, registry, sessions, OTT handoff, OAuth AS for MCP
    google/
  store/  sqlite/        metadata + embedded migrations
  blob/   fs/
  artifact/              Kind registry
    site/ html/ react/ markdown/ slides/ sheet/ pdf/ image/
  appdata/               change-log engine, sync endpoints, limits
  mcp/                   tools, instructions
  backup/  dir, s3
  bundler/               hashing 
web/                     dashboard + admin + connect pages (React, embedded via go:embed)
sdk/                     @postview/sdk: sdk.js bundle + React hooks + window.storage shim
runtime/                 vendored libraries for the react kind
viewers/                 slide, sheet, pdf viewer bundles
skill/                   SKILL.md bundle
packaging/               npm/ (CLI), docker/
examples/                task-tracker, poll, deck, sheet
DEPLOY.md  AGENTS.md  CLAUDE.md  README.md  LICENSE
```

---

## 12. Milestones

Each milestone ends with a demo and its acceptance criteria green in CI.

| # | Milestone | Scope | Accept when |
|---|---|---|---|
| **M0** | Skeleton | New repo, license, CI (Go test, lint, web build), `serve` with `/healthz`, SQLite store + migrations, fs blob store, config loader, data-dir lock, Docker image, compose + Caddyfile, `DEPLOY.md` draft | `docker compose up` serves `/healthz` over TLS on a test VM |
| **M1** | Sign-in & access | `auth.Provider` + Google, setup token + wizard, sessions, members (domain + invites), `access` rule chain with a table-driven test matrix, OTT handoff to content origins | A Google user from an allowed domain signs in; a matrix of 4 levels × 3 principals × 3 actions passes |
| **M2** | Publish & serve | Publish protocol, overwrite/new/restore, revisions, `site`/`html`/`react`/`markdown`/`image` kinds, content server with password gate, dashboard (list, detail, versions, access dialog, upload) | Upload a JSX file in the dashboard, share as `internal_view`, open as another member; overwrite and new both behave per §6 |
| **M3** | Assistants | Remote MCP + OAuth AS (dynamic client registration), tools in §6.4, upload paths in §6.3, Connect page, MCP instructions + `SKILL.md`, CLI on the new API | "Publish this" works end to end from Claude Desktop, ChatGPT, Codex and Claude Code; client matrix in §3.2 verified and documented |
| **M4** | Live data | `appdata` engine, sync endpoints, SDK + React hooks, collection permissions, `me` / `people`, `window.storage` shim, limits, owner data view | Two browsers see each other's task changes within 1 s; permission tests pass; an unmodified `window.storage` Claude artifact works |
| **M5** | Documents | `slides` (LibreOffice conversion or download/thumbnail), `sheet`, `pdf` viewers | A pptx, an xlsx and a pdf published from ChatGPT or Claude render or download correctly |
| **M6** | Admin & ops | Full admin panel (§8), audit log, backups (dir/S3) + restore, disk guard, trash, limits UI | Restore drill from a bucket onto a fresh VM succeeds |
| **M7** | Release v0.1 | Docs site, examples, security review, load test (1k artifacts, 200 concurrent viewers on a 2-vCPU VM), upgrade path | Tagged release; a fresh install by following `DEPLOY.md` with an agent succeeds on AWS, GCP and Azure |

**Ordering:** M0–M2 are sequential. M3 and M4 can run in parallel after M2. M5 and M6 can run in parallel after M3.

### 12.1 Test strategy

- **Unit tests:** access matrix, merge and permission rules, kind detection, publish modes.
- **Integration tests** against a real server on a temp data dir: publish → serve, OTT handoff, sync protocol, backup/restore.
- **Playwright end-to-end:** dashboard flows, two-browser live data, password gate.
- **MCP conformance** with the MCP Inspector, plus a scripted test client. The manual client matrix is re-run every release.

---

## 13. Open questions

1. **Name:** keep `postview`, or rename before the first public release? (License is settled: Apache-2.0.)
2. **Internal-only instances** (no public ingress): out of scope for v1. When added, they'd use a local stdio MCP shipped as a `.mcpb` for Claude Desktop and a config snippet for Codex. ChatGPT would likely still need public reachability.
3. **pptx rendering:** LibreOffice in an optional image variant, with download plus thumbnail otherwise. Revisit if a lighter renderer appears.
4. **Anonymous writes on public apps** (public poll or form): proposed later, as an owner opt-in with rate limits.
5. **Email:** SMTP optional for invites and access notices, or copy-link only in v0.1?
