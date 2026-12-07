# Deploying Postview

This guide is written so that you, or a coding agent working for you, can deploy Postview with whatever infrastructure tooling you already use: Docker Compose, Terraform, Pulumi, CDK, Bicep, Helm and so on. It states the **requirements** first, then gives a **reference setup** to translate.

## 1. Requirements

These hold on any platform. A deployment that breaks one of them will lose data or fail in confusing ways.

1. **Exactly one Postview process per data directory.** Postview locks `/data/postview.lock` on start and refuses to run if another process holds it. Don't run replicas. On Kubernetes, use a StatefulSet with `replicas: 1` and the `Recreate` update strategy.
2. **`/data` is a local or block disk.** Examples are AWS EBS, Google Persistent Disk, Azure Managed Disk, a local SSD, or a Kubernetes `ReadWriteOnce` volume backed by one of those. **Never** use a network filesystem: NFS, SMB, AWS EFS, Azure Files and Cloud Storage FUSE can all corrupt SQLite.
3. **Two public hostnames with TLS** (see "Choosing your domains" below):
   - `POSTVIEW_BASE_URL`, for example `https://postview.example.com`, serves the dashboard, API and MCP endpoint.
   - `*.POSTVIEW_CONTENT_DOMAIN`, for example `*.example-hub.com`, serves each artifact on its own subdomain.

   Both must be reachable from the internet. AI assistants connect to Postview from their vendors' clouds.
4. **The reverse proxy:**
   - passes the original `Host` header
   - sets `X-Forwarded-For` and `X-Forwarded-Proto`
   - does **not** buffer responses, so live updates (server-sent events) stream
   - allows request bodies of at least 100 MB, for uploads
5. **Backups go somewhere that doesn't share the disk's failure domain,** such as an object-storage bucket in another zone or region. Configure them in **Admin → Backups**.

### Choosing your domains

- **Dashboard:** a subdomain of your company's own domain, such as `postview.example.com`. This is the trusted app people sign in to.
- **Artifacts:** a separate registrable domain that you buy only for Postview, such as `example-hub.com`. Each artifact is served at `<slug>.example-hub.com`.

Don't serve artifacts from a subdomain of your company's domain, such as `*.pv.example.com`. Artifacts are pages that anyone in the company can publish, including scripts. On a subdomain of your domain they could set cookies for your other sites, and a page that copies your login screen would sit on a trusted-looking address. On their own domain they can do neither. Postview refuses to start if the dashboard host is a subdomain of the content domain. Leave the bare content domain unused, or redirect it to the dashboard.

## 2. Configuration

Only a few settings are environment variables: the hostnames and every secret. Secrets are read only from the environment. They are never entered in the UI, stored in the database or included in backups. Everything else is configured in the admin panel after first start.

| Variable | Required | Example | Notes |
|---|---|---|---|
| `POSTVIEW_BASE_URL` | yes | `https://postview.example.com` | No path |
| `POSTVIEW_CONTENT_DOMAIN` | yes | `example-hub.com` | Bare domain; artifacts live at `<slug>.example-hub.com` |
| `POSTVIEW_DATA_DIR` | no | `/data` | Default `/data` in the Docker image |
| `POSTVIEW_LISTEN` | no | `:8080` | Public HTTP listener (behind your proxy) |
| `POSTVIEW_INTERNAL_LISTEN` | no | `:8081` | Endpoints for the proxy only (on-demand TLS check). Never expose it publicly |
| `POSTVIEW_SECRET` | no | 64 random hex chars | Signs sessions and encrypts artifact passwords so members can look them up. If unset, one is generated in the data directory. Changing it signs everyone out, and existing passwords can no longer be shown |
| `POSTVIEW_GOOGLE_CLIENT_ID` / `POSTVIEW_GOOGLE_CLIENT_SECRET` | yes, outside local development | | Google OAuth client for sign-in (§4) |
| `POSTVIEW_ALLOWED_DOMAINS` | no | `example.com` | Comma-separated. Only these email domains can sign in, even with an invite, and they join without one. Existing sessions and keys for other addresses stop working. Unset, the domains are managed in Admin → Settings and invites can admit anyone |
| `POSTVIEW_S3_ACCESS_KEY_ID` / `POSTVIEW_S3_SECRET_ACCESS_KEY` | for S3 backups | | Keys for the backup bucket chosen in Admin → Backups. Also used by `postview backup` and `postview restore` |
| `POSTVIEW_NAME` | no | `Artifact Hub` | What people and assistants see this instance called: the dashboard, sign-in and connect pages, the MCP server's title and instructions, and the skill. Up to 30 characters, default `Postview`. Connector snippets use it as a slug (`artifact-hub`). The CLI, the `postview` SDK import and the `POSTVIEW_*` variables keep their names |
| `POSTVIEW_DASHBOARD_DIR` | no | `/dashboard` | Serve your own dashboard build from this folder instead of the built-in one. It must contain `index.html`, and it must handle the pages in [docs/dashboard.md](docs/dashboard.md) |
| `POSTVIEW_OFFICE_CONVERTER` | no | `/usr/bin/soffice` | LibreOffice binary for deck previews. Found on `PATH` automatically; `off` disables previews |

## 3. Reference setup: one VM with Docker Compose

This is the cheapest and simplest setup.

**Machine:**
- 2 vCPU and 2–4 GB RAM, which is plenty for hundreds of users.
- A separate SSD block disk of 30 GB or more, mounted at `/srv/postview/data`. Keep it apart from the boot disk so it survives rebuilding the VM.
- A static public IP.
- Inbound TCP 80 and 443 open.

**DNS:** both records point at the static IP.

```
postview.example.com   A   <ip>
*.example-hub.com      A   <ip>
```

**Files:** copy `deploy/docker-compose.yml`, `deploy/Caddyfile` and `deploy/.env.example` (renamed to `.env`) into `/srv/postview/`, then fill in `.env` and make it readable only by root: `chmod 600 .env`.

**Folder ownership:** the container runs as user ID 10001. Create the data and backup folders and give them to that user before the first start, or Postview can't write to them:

```sh
cd /srv/postview && mkdir -p data backups && sudo chown 10001:10001 data backups
```

**Start:**

```sh
cd /srv/postview && docker compose up -d
docker compose logs postview | grep setup
```

The log prints a one-time **setup URL**. Open it to finish setup (§4).

**TLS:** the reference `Caddyfile` issues a certificate for the base host, and an on-demand certificate per artifact subdomain the first time it's visited. Caddy asks Postview's internal endpoint whether a subdomain is a real artifact before issuing, so strangers can't make it request certificates for arbitrary names.

If you expect more than about 50 new artifacts a week, use a wildcard certificate instead to stay inside Let's Encrypt's rate limits. Build Caddy with your DNS provider's plugin (Route 53, Cloud DNS, Azure DNS, Cloudflare and others) and replace `on_demand` with a `dns` challenge. Alternatively, terminate TLS at a cloud load balancer with a managed wildcard certificate (AWS ALB with ACM, a GCP HTTPS load balancer with Certificate Manager) and forward plain HTTP to port 8080.

**Disk snapshots:** turn on your cloud's scheduled snapshots for the data disk, daily is fine, as a second line of defence alongside Postview's own backups.

**Deck previews (optional):** `.pptx` decks are shown as slides when LibreOffice is installed. Build the image with `docker build --build-arg WITH_OFFICE=true .`, which adds about 500 MB. Without it, decks publish as a download with a thumbnail.

**Upgrades:**

```sh
docker compose pull && docker compose up -d
```

Expect a few seconds of downtime. Migrations run automatically on start.

## 4. First-run setup

1. Open the setup URL from the logs. It contains a one-time token, so nobody else can claim a fresh instance.
2. The wizard checks that both hostnames resolve and serve TLS, and that the data directory is writable.
3. **Google sign-in**, done before the first start:
   - In Google Cloud Console → APIs & Services → Credentials, create an **OAuth client ID** of type **Web application**.
   - Add the authorised redirect URI `https://postview.example.com/auth/google/callback`, using your base URL.
   - If you use Google Workspace, set the OAuth consent screen's user type to **Internal**, so only your organization's accounts can sign in.
   - Put the client ID and secret in `.env` as `POSTVIEW_GOOGLE_CLIENT_ID` and `POSTVIEW_GOOGLE_CLIENT_SECRET`. If you add them later, restart Postview.
4. Optionally enter the email domains whose members may sign in without an invite, for example `example.com`. If `POSTVIEW_ALLOWED_DOMAINS` is set, the wizard shows it instead, and only those addresses can sign in.
5. Sign in with Google. The first account to sign in through the wizard becomes the admin.
6. Share `https://postview.example.com/connect` with your team. It explains how to add Postview to Claude, ChatGPT, Codex and other assistants.
7. Check the default access in Admin → Settings. It starts at **private**, and the dashboard, CLI and upload links use it. Anything an assistant publishes without choosing an access level is private whatever this setting says.

## 5. Platform notes

Use any VM or container service that satisfies §1.

| Platform | Use | Avoid |
|---|---|---|
| AWS | EC2 with an EBS gp3 volume; optional ALB with an ACM wildcard certificate; S3 for backups | App Runner, EFS, Fargate task-scoped storage |
| Google Cloud | Compute Engine with a Persistent Disk (balanced); optional HTTPS load balancer with Certificate Manager; Cloud Storage for backups (S3-compatible endpoint with HMAC keys) | Cloud Run, Filestore, Cloud Storage FUSE |
| Azure | A VM with a Managed Disk (Premium or Standard SSD); back up to a second managed disk mounted at `/backups`, or to an S3-compatible bucket (Azure Blob Storage isn't S3-compatible) | Container Apps and Container Instances volumes (Azure Files), App Service storage |
| Kubernetes | StatefulSet, `replicas: 1`, `Recreate`, a `ReadWriteOnce` volume on block storage; ingress with buffering off | `ReadWriteMany` / NFS volumes, more than one replica |
| Fly.io, Railway, Render | One machine with a persistent volume | Horizontal scaling |

## 6. Operating

- **Health:** `GET /healthz` (process up) and `GET /readyz` (database reachable).
- **Logs:** JSON on stderr.
- **Backups:** Admin → Backups sets a schedule and a target: a directory such as the `/backups` volume in the reference compose file, or any S3-compatible bucket (AWS S3, Cloudflare R2, MinIO, Backblaze B2, or Google Cloud Storage with HMAC keys). A bucket's keys go in `.env`, never in the admin panel. **Back up now** runs one immediately. With the server stopped, `postview backup` does the same from the command line.
- **Restore:** with the server stopped, run `postview restore --from <target> --data /data`, then start it again. Rehearse this once.
- **Disk space:** Postview refuses new uploads and data writes when free space on `/data` runs low, and shows a warning in the admin panel. Grow the disk before that happens.
