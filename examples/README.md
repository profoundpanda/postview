# Examples

| Example | Shows | Publish with |
|---|---|---|
| [`task-tracker/`](task-tracker) | A React app with a live, shared collection, assignees from `usePeople()`, and rules in `postview.json` that let any member edit any task | `postview publish examples/task-tracker --title "Team tasks"` |
| [`dashboard/`](dashboard) | A replacement dashboard in plain JavaScript with no build step, covering every page the server sends people to (see [docs/dashboard.md](../docs/dashboard.md)) | Not published: serve it with `POSTVIEW_DASHBOARD_DIR=examples/dashboard` |
| [`lunch-poll/`](lunch-poll) | A plain HTML page written against Claude's `window.storage` API, running unchanged | `postview publish examples/lunch-poll/index.html` |

You can also hand these files to your assistant and ask it to publish them.
