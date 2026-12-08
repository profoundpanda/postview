# Building your own dashboard

Postview ships with a dashboard, but you can replace it with your own: a different design, your own pages, or a dashboard built into another tool. Set `POSTVIEW_DASHBOARD_DIR` to a folder holding a static build, and Postview serves it in place of the built-in one.

Everything a dashboard does goes through the HTTP API at `/api/v1`, documented in [api.md](api.md). Nothing in the dashboard is privileged: it is a client like the CLI.

## Serving it

```sh
POSTVIEW_DASHBOARD_DIR=/srv/my-dashboard postview serve
```

- The folder must contain `index.html`. Postview refuses to start without it.
- Files are served by path: `/app.js` is `<dir>/app.js`. Files under `assets/` get a one-year immutable cache header, so put fingerprinted builds there.
- **Any other path gets `index.html`.** Your dashboard reads `location.pathname` and routes in the browser, like any single-page app.
- These paths belong to the server, so don't use them for pages: `/api/`, `/auth/`, `/oauth/authorize`, `/oauth/register`, `/oauth/token`, `/.well-known/`, `/mcp`, `/skill/`, `/plugin/`, `/healthz`, `/readyz`. `/api` and any unknown path under `/api/` get a JSON 404, never `index.html`.
- In Docker, mount the folder and set the variable:
  ```yaml
  volumes:
    - ./my-dashboard:/dashboard:ro
  environment:
    POSTVIEW_DASHBOARD_DIR: /dashboard
  ```
- Postview reads the folder on each request, so you can deploy a new build, or swap the folder, without restarting.
- **Everything in the folder is public**, served to anyone who can reach the server, signed in or not. Put only the build there. Postview never serves hidden files or folders (any path segment starting with `.`, such as `.env` or `.git/`), and doesn't follow symlinks, so copy files in rather than linking them.

[`examples/dashboard/`](../examples/dashboard) is a working dashboard in about 130 lines of plain JavaScript with no build step. It covers every required page below. Start from it, or from the built-in dashboard in [`web/`](../web).

## Required pages

The server, the CLI and assistants send people to these paths. If your dashboard doesn't handle one, the flow that leads there breaks. For example, without `/oauth/consent` nobody can connect an assistant.

| Page | Who sends people here | What it must do |
|---|---|---|
| `/login?next=…&error=…` | Any page that needs sign-in, the OAuth flow, invites, failed sign-ins (`error`) | Show `error` if present. List `providers` from [`GET /api/v1/session`](api.md) and link each to `startUrl` with `?next=` passed on. If `setupNeeded`, say so instead. If already signed in, go to `next`. |
| `/setup?token=…` | The setup link printed in the server log on first start | Show the checks from `GET /api/v1/setup?token=…`, optionally save allowed domains with `POST /api/v1/setup`, then link each provider's `startUrl` with `?setup=<token>&next=…`. The first person to sign in that way becomes the administrator. |
| `/oauth/consent?<query>` | `GET /oauth/authorize`, when an assistant connects | Needs a signed-in user. Call `GET /api/v1/oauth/consent?<query>` with the page's query string. If it returns `redirect`, go there. Otherwise show `client.name` and `client.redirectHost`, and on Allow or Cancel `POST /api/v1/oauth/consent` with `{"query": "<query without ?>", "approve": true|false}`, then go to the returned `redirect`. |
| `/cli/login?code=…&device=…` | `postview login` | Needs a signed-in user. Show the code and device so the person can check them, then `POST /api/v1/cli/approve` with `{"code", "device"}`. |
| `/upload/{id}` | `create_upload_link` (MCP), when an assistant asks someone to drop files | Needs a signed-in user. Show the link from `GET /api/v1/upload-links/{id}`, then upload: hash each file (SHA-256, hex), `POST /api/v1/artifacts/negotiate` with the hashes, `PUT /api/v1/blobs/{hash}` each missing file's bytes, and `POST /api/v1/upload-links/{id}` with `{"files": [{"path", "hash", "size"}]}`. |
| `/a/{slug}` | Assistants' publish results (`dashboardUrl` from the MCP tools) | Needs a signed-in user. Show the artifact from `GET /api/v1/artifacts/{slug}` with a link to its `url`. |
| `/` | After sign-in and setup, by default | Anything. The built-in dashboard lists artifacts from `GET /api/v1/artifacts`. |

"Needs a signed-in user" means: if `GET /api/v1/session` returns `"user": null`, send the person to `/login?next=<this page's path and query>`. Keep the query string, because the consent and CLI pages need it after sign-in.

## Optional pages

The built-in dashboard also has these. Nothing outside the dashboard links to them, so leave them out or build your own:

- `/tags`: the shared tag list.
- `/connect`: how to connect assistants, API keys, connected apps. Its data comes from `GET /api/v1/connect`, `/api/v1/keys` and `/api/v1/oauth/clients`.
- `/admin/*`: people, settings, backups, audit log, all artifacts.

## Calling the API from a dashboard

- **Same origin.** The dashboard is served from the base URL, so `fetch('/api/v1/…', { credentials: 'same-origin' })` sends the session cookie. Don't host the dashboard elsewhere: the session cookie is first-party only, and state-changing requests from another origin are refused.
- **JSON in and out.** Errors come back as `{"error": "<code>", "message": "<readable message>"}` with a 4xx or 5xx status.
- **Signing out** is `POST /auth/logout`.
- **The instance's name** is `appName` in `GET /api/v1/session`, for page titles and headers, along with `appSlug` for connector snippets.

### A typed client

The built-in dashboard's client is two dependency-free files you can copy into a TypeScript project:

- [`web/src/lib/api.ts`](../web/src/lib/api.ts): `api.get/post/put/patch/del` with JSON handling and an `ApiError` carrying `status`, `code` and `message`.
- [`web/src/lib/types.ts`](../web/src/lib/types.ts): the response types (`SessionView`, `Artifact`, `Version`, `PublishResult` and the rest).

[`web/src/lib/upload.ts`](../web/src/lib/upload.ts) has the full publishing flow (hashing, negotiation, parallel blob uploads) if your dashboard publishes files.

## Compatibility

`/api/v1` keeps its shape: routes and fields aren't removed or renamed within v1, and new fields may appear, so ignore fields you don't know. A breaking change comes as `/api/v2`, alongside v1 for a while. The pages above are part of the same contract: the server keeps sending people to the same paths with the same parameters.
