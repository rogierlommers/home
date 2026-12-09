# home

A personal browser homepage for your favorite links, quick notes, shared files,
reading list, and on-call calendar. A quiet, responsive interface with a clear
separation between a Go API and an independently built Vite/React frontend.
The GUI uses functional section headings, compact bookmark lists, and a single
Notify form without the introductory bookmark banner or sidebar/footer slogans.

## Features

- **Bookmarks:** named links grouped by category. Each bookmark belongs to zero
  or one category; unassigned links appear under Uncategorized. Create categories,
  add/edit/delete links, delete categories, reorder links within a category, and hide them from the
  normal homepage. Compact category columns sit side by side where space allows,
  with bookmarks listed vertically inside each column and columns wrapping on
  smaller screens. Rows show bookmark names only, not URLs. Use the grip handle
  for mouse/touch drag-and-drop within a category; keyboard users can pick up with
  Space or Enter, move with arrow keys, drop with Space or Enter, or cancel with
  Escape. The former up/down buttons are removed. URLs remain available when
  editing and as link destinations. “Show hidden” lets you manage hidden links. No tags or bookmark
  search.
  The trash icon beside each category count opens a confirmation. Deleting the
  category moves all its bookmarks, including hidden links, to Uncategorized;
  their names, URLs, IDs, hidden flags, creation times, and order are preserved.
  The synthetic Uncategorized column has no category-delete button.
  Reordering saves through the existing API, preserves hidden flags, and keeps
  other categories and hidden-but-not-shown links in their existing global slots.
  Cross-category drops cancel rather than changing assignments; use Edit to change
  a category. Failed saves reconcile with the server and show an error.
- **Alfred:** `GET /api/bookmarks/alfred` returns Alfred workflow `items` with
  the bookmark name as `title` and URL as `arg`. `?include_hidden=true` includes
  hidden links. **Edit CSV** in the Bookmarks toolbar edits the complete additional
  Alfred-only CSV in a wide, plain-text dialog. It loads the current contents on
  opening, retains edits after save errors, and does not change category bookmarks.
  Saving an empty editor clears the CSV; Cancel discards unsaved edits.
- **Notify:** a single-panel form with private/work email destinations, attachments through picker or
  drag/drop, duplicate detection, 10 MiB per-file limit, and asynchronous delivery.
  Failed requests retain the draft and attachments; accepted requests clear them.
  Drafts also survive switching dashboard sections while the page remains open.
- **Storage:** multi-file uploads with per-file results, image previews, download
  links, persistent bounded download history, and scheduled cleanup.
- **Reading list:** secure review-and-save bookmarklet, title scraping, RSS feed,
  request diagnostics, and scheduled cleanup.
- **Incident manager:** a read-only 14-day iCalendar overview and scheduled emails
  for the following day's duties, using Europe/Amsterdam time.

## Architecture

```text
backend/                  Go module: API, application services, SQLite, workers
  cmd/home/               Configuration, process lifecycle, graceful shutdown
  internal/httpapi/       API handlers and secure bookmarklet compatibility flow
  internal/service/       Application behavior, SMTP/calendar/scraper workers
  internal/repository/    Persistence and versioned SQLite migrations
  swagger-docs/           Generated API contract
  web/                    Static bundle delivery only; generated dist/ is ignored
frontend/                 Standalone Vite + React project
  src/components/         Bookmarks, Notify, Storage, Reading List, Incident Manager
  src/api.js              Same-origin API client, request states, safe URL helpers
  tests/                  Chromium browser flows
docs/api.md               API contracts, configuration, and security details
tests/smoke.py            Disposable runtime image smoke test
```

The frontend owns dashboard rendering and UI state. Vite builds static files into
`backend/web/dist/`. The Go binary embeds that bundle through a small static
adapter, as well as running the API. **One image, one Go process, one port.**
Production does not run Node, Vite, or a separate frontend server.

The backend has no server-rendered dashboard. The secure bookmarklet review form
and confirmation are retained as isolated server-rendered compatibility endpoints
to preserve same-origin CSRF handling. Swagger is also delivered by Go.
Unknown API paths stay `404`; there is no catch-all HTML fallback. The entrypoint
revalidates on navigation; fingerprinted assets have immutable caching. Styling,
icons, and fonts require no external CDN.

## Run

```sh
cp .env.example .env
docker compose up --build -d
```

Open <http://localhost:3000>. Configure SMTP and calendar settings in `.env` to
enable those integrations. An empty `API_TOKEN` disables external integrations.

**This app trusts VoidAuth at the upstream ingress. It has no application login.**
Keep its listening port private. The Compose binding is loopback-only for a
same-host ingress. If your ingress is remote or containerized, deliberately
configure private networking rather than opening the port publicly. Only the
documented external routes validate `API_TOKEN`; exposing all of `/api/` would
give unauthenticated clients full read/write access. See [API and ingress
guidance](docs/api.md#authentication-and-ingress).

### Single Docker image

```sh
docker build -t home:local .
docker run --rm --name home --publish 127.0.0.1:3000:3000 \
  --env-file .env --env SQLITE_PATH=/data/home.db \
  --env STORAGE_UPLOAD_DIR=/data/uploads \
  --mount type=volume,source=home-data,target=/data home:local
```

The runtime uses UID/GID `10001`, includes CA certificates/timezone data, and has
neither Go nor Node tooling. Named volumes initialize writable data directories.
If using a bind mount, make its directory writable by `10001:10001` first.

### Persistence and backups

Compose mounts the `home-data` named volume at `/data`. SQLite lives at
`/data/home.db` and uploads at `/data/uploads`; these paths override local `.env`
paths in Compose. Container recreation preserves both. Do not use
`docker compose down -v` unless you intend to delete that data.

Use a fresh home database. No live data is imported or modified by this source
project. The versioned migration sequence includes a category-only migration
that removes the legacy bookmark tag column while preserving IDs, URLs, titles,
positions, categories, and hidden flags. It allows a nullable category foreign
key. That schema change is not reversible by running an older binary: take a
consistent backup before upgrading a database, and restore it to roll back.
Back up SQLite and uploaded files together with the application stopped, or use
a consistent SQLite backup method that includes committed WAL data. Verify a
restore on a separate private instance. Never share a live database or upload
directory between instances with independent cleanup workers.

## Local development

Requirements: Go 1.26.2+ and Node.js 22.12+ (container builds use Node.js 24).

From the repository root:

```sh
npm ci --prefix frontend
npm --prefix frontend run build
cp .env.example backend/.env
```

Build the frontend **before compiling Go** because its generated bundle is
embedded. From `backend/`, run:

```sh
go run ./cmd/home
```

In a second terminal, from the repository root:

```sh
npm --prefix frontend run dev
```

Open Vite's printed URL. Its development proxy forwards `/api`, `/docs`, and
`/openapi.yaml` to `http://127.0.0.1:3000`; `API_PROXY_TARGET` changes that target.
It preserves Host for same-origin validation. Ordinary dashboard development
works over HTTP; the secure bookmarklet flow requires HTTPS in real deployments.
Vite's dev and preview commands bind to loopback by default because their API
proxy has no application-level login either.
Environment variables take precedence over an optional backend `.env` file.
The API spec is served relative to `backend/`, so run the backend from there.

## Validation

```sh
npm --prefix frontend test
npm --prefix frontend run build
```

From `backend/`:

```sh
gofmt -w cmd internal web
go vet ./...
go test ./...
go test -race ./...
```

The normal Docker build runs frontend tests, builds the bundle, then runs Go vet
and Go tests. An optional race target installs a C compiler only in its test stage:

```sh
docker build --target backend-race-test .
```

Run the smoke and browser flows against a **disposable** container. They create
test bookmarks/categories, reading-list entries, and files; never use a real
data volume for them. The Notify browser test intercepts mail requests rather
than sending real emails. Live SMTP/calendar-provider access is not proven by
mocked integration tests.

```sh
docker run -d --name home-check --publish 127.0.0.1:3302:3000 home:local
python3 tests/smoke.py http://127.0.0.1:3302
npx --prefix frontend playwright install chromium
npm --prefix frontend run test:browser
docker stop home-check
docker rm home-check
```

Alternatively build `browser-test-runner` and run it with `HOME_TEST_URL` pointing
at the disposable instance. This is a test-only image, not a production service.
If dependency downloads fail because Docker bridge DNS cannot reach your host's
resolver, `docker build --network=host ...` can work around build networking only.
Do not use runtime host networking as a dependency-download workaround. Outbound
SMTP, calendar retrieval, and scraping also need working container DNS, including
private service names where relevant.

## GitHub Actions and publishing

[`.github/workflows/build-application.yml`](.github/workflows/build-application.yml)
runs on pull requests, pushes to `main`, and manual dispatch. It:

1. Installs Node.js 24 and the Go version from `backend/go.mod`, with lockfile-aware
   dependency caching for both project directories.
2. Tests the frontend and builds its bundle **before** compiling Go.
3. Checks Go formatting, runs vet and race-enabled tests with coverage, and uploads
   function-level/HTML coverage reports as `coverage-report` for 14 days.
4. Runs the built embedded application with disposable data, then executes the
   smoke test and Chromium browser flows. Failure traces and backend logs are
   retained in `test-diagnostics` for 7 days. No real mail or calendar is configured.
5. Builds the Docker image after all tests pass. Pull requests and manual runs
   build without publishing; pushes to `main` publish `rogierlommers/home:latest`
   and `rogierlommers/home:sha-<full-commit-SHA>` to Docker Hub.

Configure repository secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` with write
access to `rogierlommers/home`. The token should be a Docker Hub access token, not
an account password. Pull-request code never runs in a secret-bearing deployment
job; the workflow uses `pull_request`, not `pull_request_target`.

### Optional production deployment

Deployment is **disabled by default**. Once publishing and the remote service are
configured, set these GitHub Actions repository variables:

| Variable | Value |
| --- | --- |
| `DEPLOY_ENABLED` | Repository variable `true` to enable deployment on pushes to `main` |
| `DEPLOY_HOST` | Tailscale DNS name or IPv4 address of the production host |
| `DEPLOY_DIRECTORY` | Absolute remote directory containing its Compose configuration, e.g. `/srv/local` |

The host name and remote directory must contain no spaces or shell metacharacters.
The `DEPLOY_ENABLED` gate must be a **repository variable** so it is available
before the deployment job enters the `production` environment. Configure that
environment's required reviewers/branch restrictions if you want deployment approval.

Add secrets `TS_OAUTH_CLIENT_ID`, `TS_OAUTH_SECRET`, `SSH_USER`, `SSH_PRIVATE_KEY`,
and `SSH_KNOWN_HOSTS` at repository level or in `production`. The Tailscale OAuth
client needs permission to use `tag:ci` and reach the host's SSH port. The SSH
account needs permission to run Docker Compose and pull the image. Private Docker
Hub repositories also require registry credentials on that host.

`SSH_KNOWN_HOSTS` must contain the host's verified OpenSSH host-key entry for the
exact configured `DEPLOY_HOST`. Obtain and verify it through a trusted channel;
do not accept an unverified key discovered during the deployment itself. Host-key
checking stays enabled. Temporary SSH credentials are removed even on failure;
the Tailscale action manages its ephemeral runner connection and cleanup.

The remote Compose service must be named `home` and use
`image: ${HOME_IMAGE:-home:local}`, as this repository's `compose.yaml` does. The
workflow verifies image interpolation, pulls the immutable SHA tag from that
tested commit, and recreates only `home` using `--no-deps --no-build --wait`.
It does not kill other services, prune Docker data, copy configuration/secrets to
the server, or delete volumes. Compose waiting checks container running/health
state; it is not proof of live SMTP or calendar-provider delivery.

Keep production configuration, networking, data volumes, and backups on the host.
There is no automatic rollback: restore the previous image/configuration and a
compatible database backup when necessary. To manually run an already-published
image, set `HOME_IMAGE=rogierlommers/home:latest` in `.env`, then use
`docker compose pull home` and `docker compose up -d --no-build home`.

[Dependabot](.github/dependabot.yml) checks Go, npm, Docker, and GitHub Actions
weekly, grouped by ecosystem, using the correct backend/frontend directories.

## API reference

Open `/docs/index.html` for the interactive reference, or `/openapi.yaml` for the
contract in `backend/swagger-docs/swagger.yaml`. Regenerate after handler changes
from `backend/`:

```sh
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init \
  -g cmd/home/main.go --output swagger-docs --outputTypes yaml --parseInternal
```

The app is named **home** throughout. Calendar fields such as `start` and normal
programming lifecycle terms describe time and execution, not application branding.

## Maintenance knowledge

Reusable implementation lessons live in [docs/solutions/](docs/solutions/).

## License

Apache-2.0; see [LICENSE](LICENSE). Modifications include the home branding,
category-only bookmark contract/schema, independent frontend, and image packaging.
