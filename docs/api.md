# HTTP API reference

This is the JSON API the built-in dashboard uses. Use it to build your own dashboard, or to script Postview
without the `postview` CLI. Every route here is registered in `internal/api/*.go`, and a test fails if one is
missing from this file. [dashboard.md](dashboard.md) explains how to serve your own dashboard and which pages it must
cover.

## Basics

- **Base path:** `/api/v1` on the app origin (`POSTVIEW_BASE_URL`). Artifact content is served on separate
  origins (`<slug>.<content domain>`), which do not serve this API.
- **Format:** request bodies are JSON (`Content-Type: application/json`) unless a route says otherwise. Responses
  are JSON with `Cache-Control: no-store`. Routes that return nothing answer `204 No Content` with an empty body.
- **Body limits:** each route caps its JSON body (noted per route). A larger body is `413 too_large`; a body that
  isn't valid JSON is `400 invalid` with the message `request body must be valid JSON`.
- **Unknown routes:** `/api`, and any path under `/api/` that doesn't match a route below, including a known path called with
  the wrong method, returns `404` with `{"error":"not_found","message":"no such API route: <METHOD> <path>"}`.
- **Custom dashboards:** set `POSTVIEW_DASHBOARD_DIR` to a directory containing `index.html`. The server serves
  files from it and returns `index.html` for every other non-API path, so client-side routes such as `/a/{slug}`
  work. The API, `/auth/*`, `/oauth/*`, `/mcp` and the other endpoints listed at the end keep working.

### Errors

Every API error has the same shape:

```json
{ "error": "forbidden", "message": "only the owner or an administrator can change this artifact's settings" }
```

| Status | `error` | Default `message` |
|---|---|---|
| 400 | `invalid` | `invalid request` |
| 401 | `unauthorized` | `sign-in required` |
| 403 | `forbidden` | `permission denied` |
| 404 | `not_found` | `not found` |
| 409 | `conflict` | `conflict` |
| 413 | `too_large` | `too large` |
| 429 | `rate_limited` | `too many requests` |
| 500 | `internal` | `something went wrong` (the real error is only logged) |
| 507 | `storage_full` | `storage is almost full` |

Most errors carry a more specific, human-readable `message`; show it to the person. Branch on `error`, not on
`message`.

The browser sign-in routes (`/auth/...`) are the exception: they redirect, or answer with plain text, as described
in [Sign-in routes](#sign-in-routes).

### Authentication

The API accepts two credentials. Routes marked "signed-in user" accept either.

1. **Session cookie.** The [sign-in flow](#sign-in-routes) sets `pv_session` (`__Host-pv_session` when the base URL
   is HTTPS): host-only, `HttpOnly`, `SameSite=Lax`, valid for the instance's session length (admin setting
   `sessionDays`, default 30). A dashboard served from the app origin gets it automatically; send requests with
   `credentials: 'same-origin'`.
2. **API key** as `Authorization: Bearer pvk_…`. Keys come from [`POST /api/v1/keys`](#post-apiv1keys) or the
   [CLI sign-in](#cli-sign-in). A key acts as the person who created it, with their role.

Rules, from `auth.Chain(bearer.APIKeysOnly(), sessions)`:

- If an `Authorization: Bearer …` header is present it is used, and the cookie is ignored. An unknown, revoked or
  expired key is `401` `invalid or expired token`; there is no fallback to the cookie.
- OAuth access tokens (`pva_…`) issued to MCP clients only work on `/mcp`. On this API they are `401` with
  `this token only works on the MCP endpoint; use an API key or sign in`.
- Disabled users, and users whose email falls outside `POSTVIEW_ALLOWED_DOMAINS` when that is set, are treated as
  signed out: their sessions and keys stop working.
- A route that needs a signed-in user and gets none answers `401 unauthorized`.

### Same-origin rule for state-changing requests

Every signed-in route (and `POST /auth/logout`) refuses cross-site requests with
`403 {"error":"forbidden","message":"cross-site request refused"}`. A request passes if any of these holds:

- the method is `GET`, `HEAD` or `OPTIONS`;
- it has an `Authorization` header (API-key calls);
- its `Origin` header has the same scheme and host as `POSTVIEW_BASE_URL`;
- it has no `Origin` header and `Sec-Fetch-Site` is not `cross-site` (for example `curl`).

A dashboard on another origin (say a dev server on `localhost:5173`) must proxy `/api`, `/auth` and `/oauth` to
the server so the browser sees one origin; a proxy that forwards the browser's `Origin` unchanged will be refused.
The API sends no CORS headers.

### Roles and permissions

Users are `member` or `admin`. Admins may do anything, including on other people's artifacts. On an artifact:

| Permission | Who has it |
|---|---|
| view | admins, the owner; signed-in members when access is `public`, `public_password`, `internal_view` or `internal_write`; people and group members the artifact is shared with |
| write (publish new versions, restore) | admins, the owner; signed-in members when access is `internal_write`; people and group members it is shared with as `write` |
| manage (settings, sharing, trash, app data) | admins, the owner |

Sharing adds to the access level and never narrows it: a `private` artifact shared with a group is open to that
group's members and nobody else, while sharing an `internal_view` artifact as `write` lets those people publish to
it. Disabled users get nothing from a share. Archived (trashed) artifacts allow only manage. Access levels are `private`, `public`, `public_password`,
`internal_view`, `internal_write`.

Permission failures are `403 forbidden`, usually with a specific message. An artifact you can't see at all is
`404 not_found`, so its existence isn't revealed. Admin-only routes return `403` with `permission denied` to
members.

### Routes a dashboard must support

The server and the MCP tools send people to these dashboard pages, so a custom dashboard must serve them. Routes
marked **Required for a dashboard** below are the ones these pages need:

| Page | Purpose | Routes |
|---|---|---|
| `/login?next=&error=` | Sign in | `GET /api/v1/session`, `GET /auth/{provider}/start` |
| `/setup?token=` | First-run setup | `GET /api/v1/session`, `GET /api/v1/setup`, `POST /api/v1/setup`, `GET /auth/{provider}/start` |
| `/oauth/consent?<authorize query>` | Approve an MCP client | `GET /api/v1/oauth/consent`, `POST /api/v1/oauth/consent` |
| `/cli/login?code=&device=` | Approve `postview login` | `POST /api/v1/cli/approve` |
| `/upload/{id}` | Finish a publish an assistant started | `GET /api/v1/upload-links/{id}`, `POST /api/v1/artifacts/negotiate`, `PUT /api/v1/blobs/{hash}`, `POST /api/v1/upload-links/{id}` |
| `/a/{slug}` | One artifact | `GET /api/v1/artifacts/{ref}` |
| `/` | Artifact list and publishing | `GET /api/v1/artifacts`, `POST /api/v1/artifacts/negotiate`, `PUT /api/v1/blobs/{hash}`, `POST /api/v1/artifacts/publish` |

`/oauth/consent`, `/cli/login`, `/upload/{id}`, `/a/{slug}` and `/` need a signed-in user. When there is none, send
the person to `/login?next=<current path and query>`.

---

## Session

### `GET /api/v1/session`

**Required for a dashboard.** Who is signed in, and how to sign in. Anyone may call it; it never returns `401`
for a missing credential.

Response:

```json
{
  "appName": "Postview",
  "appSlug": "postview",
  "user": { "id": "…", "email": "ada@acme.com", "name": "Ada", "avatarUrl": "https://…", "role": "admin", "createdAt": "2026-11-02T10:00:00Z" },
  "providers": [{ "id": "google", "name": "Google", "startUrl": "/auth/google/start" }],
  "setupNeeded": false,
  "defaultAccess": "private",
  "signInDomains": ["acme.com"],
  "contentDomain": "pv.acme.com",
  "baseUrl": "https://postview.acme.com"
}
```

- `user` is `null` when signed out.
- `providers` lists the enabled sign-in providers (`google`; `dev` when `POSTVIEW_DEV_LOGIN` is on). Empty when
  none is configured.
- `setupNeeded` is `true` until the first person signs in.
- `defaultAccess` is the access level new artifacts get when the publisher doesn't choose one; preselect it.
- `signInDomains` is present only when `POSTVIEW_ALLOWED_DOMAINS` restricts who can sign in.
- An artifact with slug `s` is served at `<baseUrl scheme>://s.<contentDomain>/`; artifact objects also carry a
  ready-made `url`.

Errors: `401` if an `Authorization` header carries an invalid key or a `pva_` token.

## Setup

These routes work without signing in; the setup token authorizes them. The server prints the setup link
(`/setup?token=setup_…`) to its log on start while no user exists.

### `GET /api/v1/setup`

**Required for a dashboard.** Setup checks for the `/setup` page.

Query: `token` — the setup token from the link.

Response when setup is needed and the token is valid:

```json
{
  "needed": true,
  "checks": [
    { "id": "data", "label": "Data directory is writable", "ok": true, "detail": "/data", "blocker": true },
    { "id": "base", "label": "Dashboard address answers", "ok": true, "detail": "https://…/healthz", "blocker": false },
    { "id": "content", "label": "Artifact domain answers (wildcard DNS and TLS)", "ok": false, "detail": "…", "blocker": false },
    { "id": "google", "label": "Google sign-in configured", "ok": true, "blocker": true }
  ],
  "googleConfigured": true,
  "googleReady": true,
  "allowedDomains": ["acme.com"],
  "domainsPinned": false,
  "redirectUri": "https://postview.acme.com/auth/google/callback"
}
```

- A check with `blocker: true` and `ok: false` must be fixed before signing in.
- `redirectUri` is the callback to register with Google.
- `domainsPinned` means `allowedDomains` comes from `POSTVIEW_ALLOWED_DOMAINS` and can't be changed here.

Once setup is complete it returns `{"needed": false}` (other fields empty) whatever the token; redirect to `/`.

Errors: `403` `the setup link is invalid; restart the server to print a new one`.

### `POST /api/v1/setup`

**Required for a dashboard.** Saves the email domains whose people can join without an invite. Body limit 16 KB.

Body:

| Field | Type | Notes |
|---|---|---|
| `token` | string | Required. The setup token. |
| `allowedDomains` | string[] | Optional. Leading `@` and blanks are dropped; each must look like a domain. Omit to leave unchanged. |

Response: the same object as `GET /api/v1/setup`.

Errors: `403` invalid token; `409` `setup is already complete`; `400` for a malformed domain, or for a change when
the domains are pinned by `POSTVIEW_ALLOWED_DOMAINS`.

To finish setup, send the person to `GET /auth/{provider}/start?setup=<token>&next=/admin`. The first person to
sign in with a valid setup token becomes an admin.

## Artifacts and publishing

Artifact object (`ArtifactView`), returned by most routes in this section:

```json
{
  "id": "…",
  "slug": "q3-report",
  "title": "Q3 report",
  "description": "",
  "tags": ["finance"],
  "kind": "html",
  "ownerId": "…",
  "access": "internal_view",
  "currentVersionId": "…",
  "currentVersion": 3,
  "createdAt": "…",
  "updatedAt": "…",
  "deletedAt": "…",
  "url": "https://q3-report.pv.acme.com/",
  "owner": { "id": "…", "name": "Ada", "email": "ada@acme.com", "avatarUrl": "…" },
  "permissions": { "canWrite": true, "canManage": true },
  "hasPassword": false,
  "sharedWith": [
    { "type": "group", "id": "…", "name": "Finance", "role": "view" },
    { "type": "user", "id": "…", "name": "Bob", "email": "bob@acme.com", "role": "write" }
  ]
}
```

`sharedWith` is present only for callers who can manage the artifact and only when it is shared.
`deletedAt` is present only on archived artifacts. `owner` is omitted if the owner can't be loaded. `permissions`
are the caller's. `kind` is one of `site`, `html`, `react`, `markdown`, `pdf`, `sheet`, `slides`, `image`.

Publishing takes three steps, as `web/src/lib/upload.ts` does:

1. Hash each file (lowercase hex SHA-256) and ask [`negotiate`](#post-apiv1artifactsnegotiate) which hashes the
   server lacks.
2. [`PUT`](#put-apiv1blobshash) each missing file's bytes.
3. [`publish`](#post-apiv1artifactspublish) the list of `{path, hash, size}`.

### `GET /api/v1/artifacts`

**Required for a dashboard.** Lists the artifacts the caller can see, most recently updated first. Signed-in user.

Query:

| Param | Notes |
|---|---|
| `mine=1` | Only artifacts the caller owns. |
| `q` | Search. Every word must match the title, slug, description, a tag, or the owner's name or email. |
| `tag` | Repeatable. Keeps artifacts that have all the given tags. |
| `trash=1` | Archived artifacts instead of live ones; only those the caller can manage. |

Response: `{"artifacts": [ArtifactView, …]}`.

### `POST /api/v1/artifacts/negotiate`

**Required for a dashboard.** Reports which files need uploading before a publish. Signed-in user. Body limit 4 MB.

Body: `{"files": [{"hash": "<sha256>"}, …]}`. Other fields on each file are ignored.

Response:

```json
{ "missing": ["9f86d0…"], "uploadUrl": "/api/v1/blobs/{hash}", "maxBytes": 104857600 }
```

`maxBytes` is the per-file upload limit (admin setting `limits.maxUploadMb`, default 100 MB).

Errors: `400` `file hashes must be lowercase hex sha256`.

### `PUT /api/v1/blobs/{hash}`

**Required for a dashboard.** Uploads one file. Signed-in user.

Path: `hash` — the lowercase hex SHA-256 of the body. Body: the raw file bytes (any `Content-Type`; the dashboard
sends `application/octet-stream`).

Response: `{"hash": "9f86d0…", "size": 1234}`.

Errors: `400` `uploaded content does not match its sha256 hash` (also for a malformed hash); `413` when
`Content-Length` exceeds `maxBytes`; `507` when the server's disk is nearly full.

### `POST /api/v1/artifacts/publish`

**Required for a dashboard.** Creates an artifact, or publishes a new version of one. Signed-in user. Body limit
8 MB.

Body:

| Field | Type | Notes |
|---|---|---|
| `files` | `{path, hash, size}[]` | Required, 1–10,000 files, each already uploaded. Paths may not contain `..` or start with `_pv/`. A single `.zip` is expanded; a folder shared by every file is stripped. |
| `artifact` | string | ID or slug of an existing artifact to update. Omit to create. |
| `title` | string | Defaults to the existing title, else the single file's name, else `Untitled`. |
| `description` | string | Up to 300 characters; whitespace is collapsed. On update, applied only if non-empty. |
| `tags` | string[] | Existing tag names, at most 10. Replaces the artifact's tags. |
| `kind` | string | Force a kind (see above). Detected from the files when omitted. |
| `mode` | `"new"` \| `"overwrite"` | On update: add a version (default) or replace the current version's content, keeping the old content as a revision. |
| `expectedVersion` | int | On update: fail with `409` unless the artifact is still at this version. |
| `message` | string | Version note. |
| `access` | access level | Create only. Defaults to the instance's `defaultAccess`. |
| `password` | string | Create only. Required for `public_password`, at least 6 characters. |
| `slug` | string | Create only. Lowercase letters, digits and single hyphens, up to 63 characters; some names are reserved. Generated from the title when omitted. |

On update, `access`, `password` and `slug` are ignored; change them with
[`PATCH /api/v1/artifacts/{ref}`](#patch-apiv1artifactsref).

Response: `201 Created` for a new artifact, `200 OK` for an update.

```json
{
  "artifact": { "…": "ArtifactView" },
  "version": { "id": "…", "artifactId": "…", "number": 1, "kind": "html", "manifest": { "index.html": "9f86d0…" }, "message": "", "createdBy": "…", "createdAt": "…", "updatedAt": "…" },
  "created": true,
  "url": "https://q3-report.pv.acme.com/",
  "mode": "new"
}
```

`version` may also carry `dataConfig`. Send people to `/a/{slug}` afterwards.

Errors: `400` (no files, a file not uploaded, unknown kind or unsupported files, invalid access, password, slug,
tag or description, `mode` not `new`/`overwrite`); `403` `you can view this artifact but not publish to it`, or
`only the owner or an administrator can change this artifact's description or tags`; `404` unknown `artifact`;
`409` slug taken, or `expectedVersion` mismatch; `413` too many files or archive too large; `507` disk nearly full.

### `GET /api/v1/artifacts/{ref}`

**Required for a dashboard.** One artifact, for the `/a/{slug}` page. Signed-in user with view or manage
permission (owners and admins can open archived artifacts).

Path: `ref` — artifact ID or slug.

Response: `ArtifactView`.

Errors: `404` when it doesn't exist or the caller can't see it.

### `PATCH /api/v1/artifacts/{ref}`

Changes an artifact's settings. Owner or admin. Body limit 16 KB. Send only the fields to change.

Body:

| Field | Type | Notes |
|---|---|---|
| `title` | string | Ignored if blank. |
| `description` | string | Up to 300 characters. |
| `tags` | string[] | Existing tag names, at most 10. Replaces all tags. |
| `slug` | string | New link name; the artifact's URL changes. |
| `access` | access level | |
| `password` | string | For `public_password`, at least 6 characters. Required when switching to `public_password` without an existing password. Ignored for other access levels. |
| `ownerId` | string | Admins only: transfer ownership to this user. |

Response: the updated `ArtifactView`. If `slug` changed, move the page to the new `/a/{slug}`.

Errors: `400` invalid value; `403` not owner or admin, or `only administrators can transfer ownership`; `404`
unknown artifact or `ownerId`; `409` slug taken.

### `PUT /api/v1/artifacts/{ref}/grants`

Replaces who the artifact is shared with. Owner or admin. Body limit 64 KB.

Body: `{"grants": [{"type": "group", "id": "<group id>", "role": "view"}, {"type": "user", "id": "<user id>", "role": "write"}]}`.
`type` is `user` or `group`; `role` is `view` or `write`. Send `[]` to stop sharing. A repeated subject keeps
its last role, and a grant to the owner is dropped. At most 200 grants.

Response: the updated `ArtifactView`, with `sharedWith`.

Errors: `400` unknown type, role, user or group; `403` can view but not manage; `404` unknown artifact or not
visible.

### `DELETE /api/v1/artifacts/{ref}`

Archives (trashes) an artifact. Its content stops being served. Owner or admin. Response: `204`.

Errors: `403`, `404`.

### `POST /api/v1/artifacts/{ref}/untrash`

Restores an archived artifact. Owner or admin. No body. Response: `204`.

Errors: `403`, `404`.

### `GET /api/v1/artifacts/{ref}/password`

Reveals the password of a `public_password` artifact, so a member can share it. Signed-in user with view
permission. The reveal is recorded in the audit log.

Response: `{"password": "…"}`.

Errors: `400` when the artifact isn't password protected, or the password was set before passwords could be
revealed, or can't be decrypted (the instance secret changed); `404`.

## Versions

### `GET /api/v1/artifacts/{ref}/versions`

Lists versions, newest first. Signed-in user with view permission (not available on archived artifacts).

Response:

```json
{
  "versions": [
    {
      "id": "…", "artifactId": "…", "number": 3, "kind": "html", "manifest": { "index.html": "…" },
      "message": "Restored from version 1", "createdBy": "…", "createdAt": "…", "updatedAt": "…",
      "author": { "id": "…", "name": "Ada", "email": "ada@acme.com" },
      "url": "https://q3-report.pv.acme.com/v3/",
      "revisions": [
        { "id": "…", "versionId": "…", "kind": "html", "manifest": { "…": "…" }, "replacedBy": "<user id>", "replacedAt": "…" }
      ]
    }
  ]
}
```

- `url` serves that exact version.
- `revisions` are earlier contents of a version that was overwritten, newest first. They are included only when
  the caller has write permission, and omitted when empty.

Errors: `404`.

### `POST /api/v1/artifacts/{ref}/restore`

Publishes a copy of an earlier version as a new version, with the message `Restored from version N`. Write
permission. Body limit 1 KB.

Body: `{"version": 2}`.

Response: the publish result, as for [`POST /api/v1/artifacts/publish`](#post-apiv1artifactspublish)
(`created: false`, `mode: "new"`), status `200`.

Errors: `403`; `404` unknown artifact or version.

### `POST /api/v1/artifacts/{ref}/revisions/{rev}/restore`

Undoes an overwrite: puts a revision's content back into the current version (itself an overwrite, so the
replaced content becomes a new revision). Write permission. No body.

Path: `rev` — revision ID from the versions list.

Response: the publish result (`mode: "overwrite"`), status `200`.

Errors: `400` `only revisions of the current version can be restored`; `403`; `404`.

## App data

Artifacts can keep live data in collections; see [data.md](data.md). These routes let owners inspect and reset it.

### `GET /api/v1/artifacts/{ref}/data`

Owner or admin.

Query:

| Param | Notes |
|---|---|
| `collection` | Omit to list collections. |
| `limit` | With `collection`: 1–500 documents, default 50. |

Response without `collection`: `{"data": [{"name": "tasks", "count": 12}, …]}` (empty when the artifact has no
data).

Response with `collection`: `{"data": [document, …]}`, most recently updated first. Documents are the stored JSON
objects with the read-only fields `_id`, `_owner`, `_created`, `_updated` and `_version` described in
[data.md](data.md).

Errors: `403` `only the owner or an administrator can read raw app data`; `404`.

### `DELETE /api/v1/artifacts/{ref}/data`

Deletes all of an artifact's live data. Owner or admin. Response: `204`.

Errors: `403` `only the owner or an administrator can reset app data`; `404`.

## Tags

Tags are created on purpose (publishing with an unknown tag is an error), so a typo can't start a new one. Names
are lowercase letters, digits and single hyphens, up to 32 characters; a leading `#` is dropped and the name is
lowercased.

Tag object: `{"name": "finance", "artifacts": 4, "createdAt": "…"}`. `artifacts` counts live (not archived)
artifacts with the tag.

### `GET /api/v1/tags`

All tags, by name. Signed-in user. Response: `{"tags": [Tag, …]}`.

### `POST /api/v1/tags`

Creates a tag. Any signed-in user. Body limit 4 KB.

Body: `{"name": "finance"}`.

Response: `200` with the new tag object.

Errors: `400` invalid name; `409` `the tag "finance" already exists`.

### `PATCH /api/v1/tags/{name}`

Renames a tag on every artifact that has it. Any signed-in user. Body limit 4 KB.

Path: `name` — current name. Body: `{"name": "new-name"}`.

Response: `{"ok": true}`.

Errors: `400` invalid new name; `404` no tag with the current name; `409` the new name exists.

### `DELETE /api/v1/admin/tags/{name}`

Deletes a tag and removes it from every artifact. Admins only.

Response: `{"ok": true}`.

Errors: `403`; `404`.

## Groups

Admins group members so artifacts can be shared with a few people at once (see
[`grants`](#put-apiv1artifactsrefgrants)). Group object:
`{"id": "…", "name": "Finance", "description": "", "memberIds": ["<user id>", …], "createdAt": "…"}`.

### `GET /api/v1/groups`

All groups, by name, with their members. Signed-in user, so anyone sharing an artifact can pick a group.
Response: `{"groups": [Group, …]}`.

### `POST /api/v1/admin/groups`

Creates an empty group. Admins only. Body limit 4 KB.

Body: `{"name": "Finance", "description": "Month-end reporting"}`. Names are up to 60 characters and unique,
ignoring case; descriptions up to 300.

Response: the new group.

Errors: `400` blank or long name or description; `403`; `409` `there is already a group called "Finance"`.

### `PATCH /api/v1/admin/groups/{id}`

Renames a group or changes its description. Admins only. Body limit 4 KB. Body as for creating; send both fields.

Response: the updated group.

Errors: as for creating, plus `404` unknown group.

### `DELETE /api/v1/admin/groups/{id}`

Deletes a group and every share with it. Admins only.

Response: `{"ok": true}`.

Errors: `403`; `404`.

### `PUT /api/v1/admin/groups/{id}/members`

Replaces a group's members. Admins only. Body limit 64 KB.

Body: `{"memberIds": ["<user id>", …]}`.

Response: the updated group.

Errors: `400` unknown user; `403`; `404` unknown group.

## People and invites

### `GET /api/v1/people`

Every user, oldest first, plus pending invites for admins. Signed-in user.

Response:

```json
{
  "users": [{ "id": "…", "email": "ada@acme.com", "name": "Ada", "avatarUrl": "…", "role": "admin", "createdAt": "…", "disabledAt": "…" }],
  "invites": [{ "email": "bob@acme.com", "role": "member", "invitedBy": "<user id>", "createdAt": "…" }]
}
```

`users` includes disabled users (with `disabledAt`). `invites` is `[]` for members and when there are none; for
admins it is newest first.

### `POST /api/v1/invites`

Invites an email address. The person joins with that role the first time they sign in. Admins only. Body limit
4 KB.

Body: `{"email": "bob@acme.com", "role": "member"}`. `role` defaults to `member`.

Response: `201`

```json
{ "invite": { "email": "bob@acme.com", "role": "member", "invitedBy": "…", "createdAt": "…" }, "loginUrl": "https://postview.acme.com/login" }
```

Inviting an address again updates its role.

Errors: `400` invalid email or role, or an address outside `POSTVIEW_ALLOWED_DOMAINS`; `403`; `409` the address
already has an account.

### `DELETE /api/v1/invites/{email}`

Revokes an invite. Admins only. Succeeds even if there was no such invite.

Response: `204`. Errors: `403`.

### `PATCH /api/v1/users/{id}`

Changes a user's role or disables them. Admins only. Body limit 4 KB.

Body: `{"role": "admin"}` and/or `{"disabled": true}`.

Disabling signs the user out everywhere and stops their API keys; `disabled: false` re-enables them.

Response: the updated user object.

Errors: `400` invalid role, `you can't disable your own account`, or
`there must always be at least one active administrator`; `403`; `404`.

## API keys and connecting assistants

API key object:

```json
{ "id": "…", "userId": "…", "label": "CI", "prefix": "pvk_ab12cd", "createdAt": "…", "lastUsedAt": "…", "expiresAt": "…" }
```

`lastUsedAt` and `expiresAt` are omitted when unset. `prefix` is the start of the key, to tell keys apart.

### `GET /api/v1/keys`

The caller's keys, newest first. Signed-in user.

Query: `all=1` — every user's keys (admins only; `403` otherwise).

Response: `{"keys": [APIKey, …]}`.

### `POST /api/v1/keys`

Creates an API key acting as the caller. Signed-in user. Body limit 4 KB.

Body:

| Field | Type | Notes |
|---|---|---|
| `label` | string | Defaults to `API key`; cut to 80 characters. |
| `expiresInDays` | int | Omit or `0` for a key that never expires. |

Response: `201` with the key object plus `key`, the full secret (`pvk_…`). It is returned only this once.

### `DELETE /api/v1/keys/{id}`

Revokes a key. The key's owner or an admin.

Response: `204`. Errors: `403`; `404`.

### `GET /api/v1/connect`

What an assistant needs to connect to this instance. Signed-in user.

Response:

```json
{
  "mcpUrl": "https://postview.acme.com/mcp",
  "baseUrl": "https://postview.acme.com",
  "skillUrl": "https://postview.acme.com/skill/SKILL.md",
  "skillZipUrl": "https://postview.acme.com/skill/skill.zip",
  "skillName": "postview",
  "pluginUrl": "https://postview.acme.com/plugin/plugin.zip",
  "marketplaceUrl": "https://postview.acme.com/plugin/marketplace.json",
  "lastSeen": { "at": "…", "tool": "publish" }
}
```

`lastSeen` is the caller's most recent MCP tool call since the server started, if any; poll it to confirm a new
connection works.

## OAuth clients and consent

MCP clients register themselves and get tokens through the [OAuth endpoints](#other-endpoints). When a client
sends a person to `/oauth/authorize` and they are signed in, the server redirects to the dashboard's
`/oauth/consent` page with the same query string (`client_id`, `redirect_uri`, `response_type`, `state`,
`code_challenge`, `code_challenge_method`, `scope`, `resource`). Signed-out people go to `/login?next=…` first.

### `GET /api/v1/oauth/consent`

**Required for a dashboard.** Validates an authorization request for the consent page. Signed-in user.

Query: the authorize query string, passed through unchanged.

Responses (all `200` except the first):

- `400 invalid` `this app isn't registered here, or its redirect address doesn't match` — show the message; don't
  redirect.
- `{"error": {"error": "invalid_request", "error_description": "…"}, "redirect": "https://client/cb?error=…"}` —
  the request is malformed (no PKCE `S256`, `response_type` not `code`, unknown `resource`). Navigate to
  `redirect`.
- `{"client": {"name": "Claude", "redirectHost": "claude.ai"}}` — ask the person to allow or deny.

### `POST /api/v1/oauth/consent`

**Required for a dashboard.** Records the person's decision. Signed-in user. Body limit 16 KB.

Body:

| Field | Type | Notes |
|---|---|---|
| `query` | string | The authorize query string without the leading `?`. |
| `approve` | bool | `true` to allow, `false` to deny. |

Response: `{"redirect": "https://client/cb?code=…&state=…&iss=…"}`. Navigate to it. On deny, or when the request
is malformed, `redirect` carries `error` and `error_description` instead (`access_denied` for a denial).

Errors: `400` unknown client or redirect URI, or an unparsable `query`.

### `GET /api/v1/oauth/clients`

Registered OAuth clients, newest first. Admins only.

Response: `{"clients": [{"clientId": "…", "name": "Claude", "redirectUris": ["…"], "createdAt": "…"}]}`.
`clients` may be `null` when there are none.

### `DELETE /api/v1/oauth/clients/{id}`

Removes a client registration. Admins only. Succeeds even if the ID is unknown.

Path: `id` — the `clientId`. Response: `204`. Errors: `403`.

## CLI sign-in

`postview login` shows a code and opens `/cli/login?code=<code>&device=<device>`. The person approves it on that
page; the CLI polls until it receives an API key.

### `POST /api/v1/cli/approve`

**Required for a dashboard.** Approves a CLI login. Creates an API key for the caller labelled `CLI on <device>`
(or `CLI`) and holds it for the CLI to collect for 10 minutes. Signed-in user. Body limit 4 KB.

Body: `{"code": "<code from the query>", "device": "<device from the query>"}`. `device` is optional.

Response: `204`.

Errors: `400` `invalid login code` (codes are at least 16 characters).

### `GET /api/v1/cli/poll`

Used by the CLI, not the dashboard. No authentication; the code is the secret.

Query: `code`.

Response: `202 {"status": "pending"}` until approved (also for unknown or expired codes), then once
`200 {"apiKey": "pvk_…", "user": User}`. The key is handed out only once.

## Upload links

An assistant that can't upload files itself creates an upload link (MCP tool) and gives the person
`/upload/{id}`. The person drops files there and they are published with the options the assistant chose. Links
live in server memory for 24 hours and are lost on restart.

### `GET /api/v1/upload-links/{id}`

**Required for a dashboard.** The link and its publish options. Only the person the link was created for.

Response:

```json
{
  "id": "…",
  "options": { "title": "Q3 report", "artifact": "q3-report", "mode": "overwrite", "access": "internal_view", "files": null },
  "expiresAt": "…",
  "result": { "…": "publish result, once published" }
}
```

`options` has the fields of the [publish body](#post-apiv1artifactspublish) the assistant set (empty ones
omitted); `password` is never returned. If `options.artifact` is set the upload updates that artifact; otherwise it
creates one with `options.access` (or the instance default).

Errors: `403` `this upload link was created for someone else`; `404` `this upload link has expired; ask your
assistant for a new one`.

### `POST /api/v1/upload-links/{id}`

**Required for a dashboard.** Publishes files with the link's options. Upload them first with
[`negotiate`](#post-apiv1artifactsnegotiate) and [`PUT /api/v1/blobs/{hash}`](#put-apiv1blobshash). Only the
person the link was created for. Body limit 4 MB.

Body: `{"files": [{"path": "index.html", "hash": "…", "size": 1234}]}`.

Response: `200` with the publish result (see [publish](#post-apiv1artifactspublish)). Send the person to
`/a/{result.artifact.slug}`.

Errors: as for `GET` on the link, plus any publish error.

### `PUT /api/v1/uploads/{sig}`

Used by assistants, not the dashboard. Receives one file at a signed URL handed out by the MCP `begin_upload`
tool. No authentication or same-origin check; the signature in the path authorizes it. Body: the raw file, up to
512 MB.

Response: `{"bytes": 1234}`.

Errors: `403` `this upload URL is invalid or has expired`; `404` the upload expired (2 hours); `413` over 512 MB.

## Admin

All routes here are for admins only; members get `403`.

### `GET /api/v1/admin/overview`

Response:

```json
{
  "version": "1.4.0",
  "devLogin": false,
  "deckPreviews": true,
  "dataDir": "/data",
  "users": 12,
  "artifacts": 87,
  "trashed": 3,
  "disk": { "total": 107374182400, "free": 53687091200, "low": false },
  "backup": { "running": false, "lastRun": "…", "ok": true, "snapshot": "…", "durationMs": 5120, "newFiles": 4 },
  "backupsEnabled": true
}
```

`backup` is the backup status object (see [`GET /api/v1/admin/backups`](#get-apiv1adminbackups)).

### `GET /api/v1/admin/settings`

Response:

```json
{
  "allowedDomains": ["acme.com"],
  "domainsPinned": false,
  "defaultAccess": "private",
  "sessionDays": 30,
  "limits": { "maxUploadMb": 100, "dataMbPerArtifact": 50, "docsPerCollection": 10000, "docKb": 256, "writesPerSecond": 20 },
  "backup": {
    "enabled": false, "intervalHours": 24, "retain": 14,
    "target": { "kind": "dir", "path": "/backups" }
  },
  "googleConfigured": true,
  "s3KeysSet": false
}
```

`target` may also carry `endpoint`, `region`, `bucket`, `prefix` and `pathStyle` (S3); empty ones are omitted. Secrets (Google client secret, S3 keys) come from the environment and are never
returned; `googleConfigured` and `s3KeysSet` report whether they are set.

### `PATCH /api/v1/admin/settings`

Updates the sections present in the body; each section is replaced whole. Body limit 64 KB.

| Field | Notes |
|---|---|
| `allowedDomains` | string[]. Domains whose people may join without an invite. Can't change when pinned by `POSTVIEW_ALLOWED_DOMAINS`. |
| `defaultAccess` | `private`, `internal_view`, `internal_write` or `public` (not `public_password`). |
| `sessionDays` | 1–365. Applies to new sessions. |
| `limits` | Full `limits` object; every field must be at least 1. |
| `backup` | Full `backup` object. `intervalHours` and `retain` at least 1. `target.kind` is `dir` (with `path`) or `s3` (with `bucket`, and S3 keys in the environment). |

Response: the settings object, as for `GET`.

Errors: `400` with the reason; `403`.

### `GET /api/v1/admin/artifacts`

Every live artifact with its storage use.

Response: `{"artifacts": [ArtifactView + {"fileBytes": 123, "dataBytes": 456}, …]}`, most recently updated first.

### `GET /api/v1/admin/backups`

Backup status and the snapshots at the configured target.

Response:

```json
{
  "status": { "running": false, "lastRun": "…", "ok": false, "error": "…", "snapshot": "…", "durationMs": 0, "newFiles": 0 },
  "snapshots": ["…"],
  "targetError": "couldn't read the backup target: …"
}
```

`status` fields other than `running` and `ok` are omitted when empty. When the target can't be read the response
is still `200`, with `targetError` set and `snapshots` `null`.

### `POST /api/v1/admin/backups`

Starts a backup in the background. No body.

Response: `202` with the backup status object (`running: true`). Poll
[`GET /api/v1/admin/backups`](#get-apiv1adminbackups) for the result.

Errors: `403`; `409` `a backup is already running`.

## Audit

### `GET /api/v1/audit`

The audit log, newest first. Admins only.

Query:

| Param | Notes |
|---|---|
| `actor` | User ID. |
| `action` | Exact action, such as `artifact.publish`, `artifact.update`, `user.sign_in`, `api_key.create`, `settings.update`. |
| `target` | Target ID (artifact ID, user ID, tag name, invite email, …). |
| `before` | Entry ID; returns older entries. Pass the last `id` you have to page. |
| `limit` | 1–500, default 100. |

Response:

```json
{
  "entries": [
    { "id": 812, "at": "…", "actorId": "…", "actorEmail": "ada@acme.com", "action": "artifact.publish", "targetType": "artifact", "targetId": "…", "detail": { "slug": "q3-report", "version": 3, "mode": "new", "kind": "html" } }
  ]
}
```

`actorId`, `actorEmail`, `targetType`, `targetId` and `detail` are omitted when empty. `detail` is free-form JSON
that depends on the action.

Errors: `403`.

---

## Sign-in routes

These routes sit outside `/api/v1`. The browser navigates to them; they answer with redirects, not JSON (except
logout).

The flow:

1. The dashboard links to `startUrl` from [`GET /api/v1/session`](#get-apiv1session), adding `next` (where to go
   afterwards) and, during setup, `setup=<token>`: `/auth/google/start?next=%2Fa%2Fq3-report`.
2. The server redirects to the provider, which returns to `/auth/{provider}/callback`.
3. On success the server sets the session cookie and redirects to `next`. On failure it redirects to
   `/login?error=<message>`; show `error` on the login page.

`next` must be a path on the app origin (starting with `/`, not `//`, no backslashes); anything else becomes `/`.
People who aren't invited, whose domain isn't allowed, or who are disabled get a sign-in error, not an account.

### `GET /auth/{provider}/start`

**Required for a dashboard.** Starts sign-in with a provider.

Path: `provider` — a provider `id` from the session (`google`, or `dev` when `POSTVIEW_DEV_LOGIN` is on).

Query:

| Param | Notes |
|---|---|
| `next` | Path to return to after signing in. Default `/`. |
| `setup` | The setup token, when finishing first-run setup. The first person to sign in with it becomes an admin. |

Response: `302` to the provider, setting a short-lived (10 minute) state cookie. An unknown or disabled provider is
a plain-text `404`. A provider error redirects to `/login?error=…`.

### `GET /auth/{provider}/callback`

The provider's redirect target; not called by the dashboard. Completes sign-in and redirects to `next` (`302`).
Errors (expired sign-in state, an unverified email, not invited, disabled account, invalid setup token) redirect
to `/login?error=<message>`.

### `GET /auth/handoff`

Signs a dashboard user in to an artifact's content origin. Artifact origins send signed-out visitors here; you
don't normally link to it yourself.

Query: `to` — the full artifact URL to open, which must be on `<slug>.<content domain>` with the base URL's
scheme.

Response: `302` to `<artifact origin>/_pv/session?ott=…&to=<path>`, which sets the artifact origin's own cookie
and continues to the page. Signed-out callers are redirected to `/login?next=<this URL>`. A bad `to` is a
plain-text `400 invalid destination`. Only the session cookie counts here, not API keys.

### `POST /auth/logout`

Signs out: deletes the session and clears the cookie. Subject to the
[same-origin rule](#same-origin-rule-for-state-changing-requests). No body.

Response: `{"ok": true}`, also when not signed in. Errors: `403` for a cross-site request.

---

## Other endpoints

These are not part of the dashboard API, but share the app origin:

- `/mcp` — the MCP server for assistants. Takes `Authorization: Bearer` with an OAuth access token (`pva_…`) or an
  API key (`pvk_…`).
- `/oauth/register` (`POST`, dynamic client registration), `/oauth/authorize` (`GET`, redirects to
  `/oauth/consent` or `/login`), `/oauth/token` (`POST`, form-encoded; `authorization_code` with PKCE and
  `refresh_token` grants) — the OAuth 2.1 server for MCP clients, in `internal/oauth/http.go`. Errors use the
  OAuth shape `{"error": "…", "error_description": "…"}`.
- `/.well-known/oauth-authorization-server` and `/.well-known/oauth-protected-resource[/…]` — OAuth discovery
  metadata. The OAuth and discovery endpoints send `Access-Control-Allow-Origin: *`.
- `/skill/SKILL.md` — the assistant skill file, as a Markdown download. `/skill/skill.zip` is the same skill
  in a `<skillName>/SKILL.md` folder, the layout Claude's skill upload expects.
- `/plugin/plugin.zip` — a Claude plugin bundling the skill and this server's MCP connector, for upload in
  Claude's organisation or personal plugin settings. `/plugin/marketplace.json` is a Claude Code marketplace
  listing it (`claude plugin marketplace add <url>`). The plugin's version is the server release plus a hash of
  its contents, so it changes when the skill, name or URL does. No sign-in needed for any of these.
- `/healthz` — `{"status": "ok", "version": "…"}`. Answers on any host.
- `/readyz` — `{"status": "ready"}`, or `503 {"status": "unavailable", "error": "…"}`. Answers on any host.
- `/_pv/*` on each artifact origin (`<slug>.<content domain>`) — the SDK, viewers, password unlock, the handoff
  landing (`/_pv/session`) and the live data endpoints (`/_pv/data/*`, `/_pv/me`, `/_pv/people`). See
  [data.md](data.md).
