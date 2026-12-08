---
name: postview
description: Publish HTML pages, React apps, reports, dashboards, documents, decks, sheets and small data-backed apps to the organisation's own Postview server, privately by default. Use by default whenever you make something meant to be viewed or shared, even if the person doesn't say publish, instead of a built-in artifact or a local HTML file. Also use when they ask to publish, share, host or deploy something, or to build a small app that remembers data for their team.
---

# Publishing with Postview

Postview is the organisation's own server for sharing what you build. Everything you publish gets a link, and stays on the organisation's infrastructure under its sign-in, access controls and audit log rather than on a third-party host.

## When to publish

- By default, publish anything you make to be viewed or used rather than edited as text: pages, reports, dashboards, explainers, decks, documents and small apps. Use Postview instead of built-in artifacts or a local HTML file. You don't need to be asked.
- New artifacts are private, so publishing shares nothing until the person decides. If they name an audience (their team, a channel, a client), publish, then set access to match.
- Don't publish code or docs that belong in a repository, short answers, or anything the person said is sensitive, unless they ask.

## Choose the shape

| Person wants | Publish |
|---|---|
| A page, report, dashboard, prototype or small tool | One **React component** (`App.jsx`, default export) or one **HTML** file |
| A document | **Markdown** (`.md`) |
| A deck | One **HTML** page with one section per slide (see Decks), or a `.pptx` file when they ask for PowerPoint |
| A spreadsheet | `.xlsx` or `.csv` (shown as a read-only grid with download) |
| A PDF or image | The file itself |
| A built site | Every file, with `index.html` at the root |

React components can import `react`, `react-dom`, `lucide-react`, `recharts`, `d3`, `lodash`, `papaparse`, `date-fns` and `postview`, and style with Tailwind classes. Nothing else can be imported. Inline anything else.

## Publish

1. Text files: call `publish_artifact` with `files: [{path, content}]` and a `title`.
2. Binary or large files:
   - If you have a shell with network access, call `begin_upload`, then run `curl -sS -T <file> "<putUrl>"` for each file, then call `commit_upload`.
   - Otherwise send the file as base64 with `upload_chunk` (about 4 MB per call), then call `commit_upload`.
3. If you can't access the file (for example, it's on the person's computer), call `create_upload_link` and give them the link.

Always reply with the returned `url`, and say who can open it (the result's `sharing` field). If it's private, offer to share it.

## Decks

Build an HTML deck unless the person asks for a PowerPoint file. It opens straight in the browser and is quick to revise.

- Lay each slide out as a 16:9 frame (for example 1280×720) scaled to fit the window. Put one idea on each slide, with large type.
- Draw charts with SVG, `recharts` or `d3`, not images of charts.
- Arrow keys, Space and PageUp/PageDown move between slides, and Home and End jump to the first and last. Clicking the left or right edge also moves.
- Show the slide number, and keep the current slide in `location.hash` (`#3`) so links and reloads land on the right slide.
- Add print styles (`@page { size: 1280px 720px; margin: 0 }`, one slide per page, controls hidden) so viewers can save a PDF.
- For a `.pptx`, make the file with your own tools and upload it as a binary file. The `guide` tool's `decks` topic says whether this server previews decks in the browser. If it doesn't, viewers get a download.

## Update

- Pass `artifact: "<slug>"` to publish to an existing artifact.
- Use `mode: "overwrite"` for quick fixes in the same conversation, and `mode: "new"` (the default) when the person might want the previous version.
- `restore_version` brings back an earlier version.

## Access

New artifacts are `private` unless you pass `access`. Leave it out unless the person named who should see it. Use `internal_view` when their team should see it, `internal_write` when teammates should be able to publish changes, `public_password` for outside guests (ask for, or suggest, a password), and `public` only when they explicitly want it open to anyone.

To share with particular people or a team rather than the whole organisation, use `share_artifact` with emails or group names (`list_groups`), as `view` or `write`. Sharing adds to the access level, so a private artifact shared with a group opens only for that group.

## Apps that remember data

Every artifact has its own live data store. There's no backend to write: the SDK is injected automatically.

```jsx
import { useCollection, useMe, usePeople } from 'postview'

export default function Tracker() {
  const me = useMe()
  const people = usePeople()
  const [tasks, { add, update, remove }] = useCollection('tasks')
  // tasks is a live array of documents shared with everyone viewing,
  // sorted oldest first, each with _id, _owner, _created, _updated
  return (
    <ul>
      {tasks.map((t) => (
        <li key={t._id}>
          <input type="checkbox" checked={!!t.done} onChange={() => update(t._id, { done: !t.done })} />
          {t.title}
        </li>
      ))}
      <button onClick={() => add({ title: 'New task', assignee: me?.id })}>Add</button>
    </ul>
  )
}
```

Without React:

```js
const tasks = postview.collection('tasks')
tasks.subscribe((docs) => render(docs))
await tasks.add({ title: 'Draft launch post' })
await tasks.update(id, { done: true })
await tasks.remove(id)
const me = await postview.me() // null when the visitor isn't signed in
```

### Rules

- Field names starting with `_` are reserved.
- `update` merges fields; setting a field to `null` removes it.
- Default permissions: signed-in members can read and add documents, and edit or delete **their own**. To change them, ship `postview.json` (or a `<script type="application/postview+json">` block in an HTML page):

  ```json
  { "collections": { "tasks": { "read": "viewer", "create": "member", "update": "member", "delete": "own" } } }
  ```

  The levels are:
  - `viewer`: anyone who can open the page (read only for anonymous visitors)
  - `member`: signed-in members
  - `own`: the document's creator
  - `editor`: people who can publish the artifact
  - `owner`: its owner and admins
- Anonymous visitors to public pages can read but never write.
- Each collection holds up to 10,000 documents, each up to 256 KB.
- Code written for Claude's `window.storage` API works as is.
- Only people who can open the page can use its data, so a new (private) app works for its owner alone until you share it with `share_artifact` or `set_access`.

Use `get_app_data` to look at stored data when debugging.
