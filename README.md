# Postview

**Self-hosted publishing for AI-made artifacts.** Tell your assistant "publish this" and get back a link that only the right people can open. Postview hosts slides, sheets, PDFs and static web apps, plus web apps that have their own live data store.

> **Status: early release (v0.1).** The core works end to end and is tested. Expect rough edges, and back up your data. The design and roadmap are in [`PLAN.md`](PLAN.md).

---

## Why

AI assistants now produce real working things: a team task tracker, a launch deck, a pricing sheet, a dashboard. Sharing them is the hard part. Pasting HTML into chat doesn't scale, public hosting isn't appropriate for internal work, and there's nowhere for a small app to keep its data.

Postview fills that gap, on your own infrastructure:

- **Works from the assistant you already use.** Claude (desktop, web, Cowork, Code), ChatGPT, Codex, Cursor and VS Code connect through one MCP URL, with sign-in through your company's Google accounts. Setup is one time and needs no terminal.
- **Small apps get their own live data.** Every artifact can keep shared data such as tasks, votes or form entries. Changes reach everyone viewing within a fraction of a second, and there's no backend to write.
- **Access is simple:** only me, internal view-only, internal with publish rights, public with password, or public.
- **Easy to find later.** Assistants add a one-line description and pick from your team's shared tags, such as engineering, gtm or customer. Anyone can add or rename a tag on the Tags page; only admins can delete one. The dashboard searches as you type and filters by tag.
- **It's cheap to run.** One container and one disk. No database server, no queue, no cloud lock-in.

## How it works

```
"Build a task tracker for the team and publish it"
        │
        ▼
 Your assistant ──MCP──► Postview ──► https://team-tasks.your-artifacts-domain.com
                                       • Google sign-in for your team
                                       • tasks sync live between everyone viewing
                                       • who changed what, and when
```

1. **Connect once.** On Claude Team or Enterprise, an owner uploads the plugin from the `/connect` page in Claude's organisation settings: it bundles the connector and the skill, so everyone gets both and only has to sign in with Google. Otherwise, an admin shares `https://artifacts.your-company.com/connect` and each person adds the plugin, or pastes the MCP URL into their assistant's connector settings.
2. **Publish.** Once connected, your assistant publishes what it makes to Postview by default (pages, reports, dashboards, decks, apps) instead of a third-party host. New artifacts are private until you share them. It picks the type, uploads it and hands you the link.
3. **Iterate.** "Make the chart a bar chart" either overwrites the current version or publishes a new one. Earlier versions stay available, an overwrite can be undone, and the app's data is kept either way.

People can also drag and drop files in the dashboard, and developers can use the CLI:

```sh
postview login --server https://artifacts.your-company.com
postview publish dist --title "Q3 dashboard"
postview publish report.html --artifact q3-dashboard --overwrite
```

## What you can publish

| Type | From | Shown as |
|---|---|---|
| Web app | One `.html`, a React component (`.jsx` / `.tsx`, compiled for you), or a folder with `index.html` | The app itself, with Tailwind and common libraries available |
| Web app with data | Any of the above, using the built-in SDK | The app, with live shared data |
| Slides | `.pptx`, `.ppt`, `.odp`, `.key` | A deck you can page through and present (requires LibreOffice on the server; otherwise a download) |
| Sheets | `.xlsx`, `.csv`, `.tsv` | Read-only tables with tabs, plus a download |
| Documents | PDF, Markdown | A reader |
| Images | PNG, JPEG, SVG, WebP, GIF | A viewer |

React components can import `react`, `lucide-react`, `recharts`, `d3`, `lodash`, `papaparse`, `date-fns` and `postview`.

## Apps with their own data

```jsx
import { useCollection, useMe } from 'postview'

export default function Tracker() {
  const me = useMe()
  const [tasks, { add, update }] = useCollection('tasks')
  return (
    <ul>
      {tasks.map((t) => (
        <li key={t._id} onClick={() => update(t._id, { done: !t.done })}>{t.title}</li>
      ))}
      <button onClick={() => add({ title: 'New task', owner: me?.id })}>Add</button>
    </ul>
  )
}
```

Each artifact's data lives in its own SQLite file, as an append-only change log plus the current state, so you get history and attribution for free. Who can read and write is set per collection. Artifacts written for Claude's `window.storage` API work unchanged. See [`docs/data.md`](docs/data.md) and [`examples/`](examples).

## Access levels

| Level | Anyone with the link | Signed-in members | Owner and admins |
|---|---|---|---|
| `private` (default) | – | – | manage |
| `public` | view | view | manage |
| `public_password` | view after password | view | manage |
| `internal_view` | – | view | manage |
| `internal_write` | – | view and publish | manage |

Admins can also put members into groups, and an artifact's owner can share it with particular groups or people, to view or to publish too. Sharing adds to the level: a `private` artifact shared with a group opens for that group and nobody else.

## Self-hosting

Postview is one Go binary, shipped as a Docker image. You need:

- a small VM (2 vCPU, 2–4 GB RAM) with an SSD block disk for `/data`
- two DNS names: one for the app (`postview.example.com`) and a wildcard on a separate domain for artifacts (`*.example-hub.com`), so each artifact runs on its own isolated origin
- a Google OAuth client for sign-in

```sh
cp deploy/docker-compose.yml deploy/Caddyfile .
cp deploy/.env.example .env      # fill in your domains
docker compose up -d
docker compose logs postview | grep "Finish setting up"
```

Open the setup link from the logs, then configure everything else in the admin panel: members, allowed domains, defaults, limits, backups and the audit log.

To make it your own, set `POSTVIEW_NAME` to rename it, or `POSTVIEW_DASHBOARD_DIR` to serve your own dashboard against the documented [`/api/v1`](docs/api.md). [`docs/dashboard.md`](docs/dashboard.md) lists the pages a dashboard must cover.

[`DEPLOY.md`](DEPLOY.md) lists the requirements and a reference setup. It's written so a coding agent can translate it into Terraform, Pulumi, CDK, Bicep, Helm or plain Compose.

## Development

```sh
make web runtime   # build the dashboard and the browser runtime once
make dev           # http://localhost:8080 with a development sign-in
make test
```

See [`AGENTS.md`](AGENTS.md) for how the code is organised, and [`CONTRIBUTING.md`](CONTRIBUTING.md) to contribute.

## License

[Apache-2.0](LICENSE)
