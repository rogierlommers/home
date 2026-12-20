# home API and operations

## Authentication and ingress

VoidAuth authenticates dashboard requests at your ingress. home does not check
login credentials, session cookies, or identity headers for dashboard APIs. Any
client reaching the listening port directly has full read/write access. Keep it
private with private networks/firewalls or a loopback-only port binding. Use
HTTPS at ingress; this project does not configure or deploy your ingress.

Only these external method/path pairs validate the shared `API_TOKEN`:

| Method | Path | Purpose |
| --- | --- | --- |
| POST | `/api/external/reading-list/items` | Add a reading-list entry |
| POST | `/api/external/mail/send` | Queue an email |
| GET | `/api/external/reading-list/rss` | RSS |
| GET | `/api/external/bookmarks` | Bookmark JSON |
| GET | `/api/external/bookmarks/raycast` | Raycast extension output |

An empty/whitespace token disables these routes with `503`; missing/invalid
credentials return `401` with a `home-external-api` Bearer challenge. Use
`Authorization: Bearer <token>`. Only external RSS also accepts `?token=...` for
readers unable to set headers. An Authorization header takes precedence and an
invalid one never falls back to query credentials. Duplicate tokens are rejected.
External responses use `Cache-Control: no-store`; application access logs omit
query strings and handlers strip authenticated query tokens before downstream
processing. Redact query tokens at the ingress and in monitoring too.

All token holders share the same privileges, including sending mail to an
explicit address. There are no per-app accounts, revocation, scopes, or rate
limits. Rotating the token revokes all clients. Store it in server-side client
configuration, never in the frontend or bookmarklet. Query-token URLs are secrets
even when used only to fetch RSS: a leaked token also authorizes the other routes.

Ingress bypasses must be limited to those method/path pairs. Optionally expose
only `GET /api/storage/files/*` for public downloads; anyone who knows or guesses
a file URL can download it. Keep listing, uploads, download history, the original
mail/bookmark/reading-list APIs, Swagger, and both bookmarklet methods behind
VoidAuth. Making all of `/api/` public defeats that boundary.

Example Caddy matchers (replace the hostname, upstream, and existing VoidAuth
snippet for your private deployment; validate the merged configuration first):

```caddyfile
home.example.com {
    @external_get {
        method GET
        path /api/external/bookmarks /api/external/bookmarks/raycast /api/external/reading-list/rss
    }
    @external_post {
        method POST
        path /api/external/reading-list/items /api/external/mail/send
    }
    @public_files {
        method GET
        path /api/storage/files/*
    }
    handle @external_get {
        reverse_proxy 127.0.0.1:3000
    }
    handle @external_post {
        reverse_proxy 127.0.0.1:3000
    }
    handle @public_files {
        reverse_proxy 127.0.0.1:3000
    }
    handle {
        import voidauth
        reverse_proxy 127.0.0.1:3000
    }
}
```

Remove the optional public-files handler if you want all downloads protected.
Preserve Authorization, public Host, Origin, and forwarded HTTPS scheme headers.

## Bookmarks and categories

| Method | Path | Purpose |
| --- | --- | --- |
| GET, POST | `/api/categories` | List/create categories (`{"name":"Personal"}`) |
| DELETE | `/api/categories/{id}` | Delete a category and move its bookmarks to Uncategorized |
| GET, POST | `/api/bookmarks` | List/create bookmarks |
| PATCH, DELETE | `/api/bookmarks/{id}` | Edit/delete a bookmark |
| PATCH | `/api/bookmarks/{id}/hidden` | Set `{"hidden":true}` |
| PATCH | `/api/bookmarks/reorder` | Set `{"ids":[2,1]}` for all bookmarks |
| GET, PUT | `/api/bookmark-csv` | Separate Raycast-only CSV text |

Create/edit JSON uses `title` for the bookmark **name**, `url`, one optional
`category_id`, and `hidden` (default false). Names must be nonblank and URLs must
be absolute HTTP(S). Category `0`, omitted, or `null` means Uncategorized; a
positive ID must exist. Negative, array, or multiple category values are not a
supported model. Every edit sends the full fields, including `hidden`; the UI
does so to retain that flag. Tags are not part of the bookmark model or response.
Names/categories/URLs are trimmed; duplicate URLs and category names are rejected
case-insensitively. IDs, position, hidden, and creation time are returned.

Category deletion uses one transaction to set `category_id` to SQL `NULL` for all
its bookmarks, including hidden records, and then remove the category. The API
returns those unassigned bookmarks with `category_id: 0`. All other bookmark
fields, other categories, and additional CSV data are unchanged. No migration is
needed because the existing bookmark category foreign key is already nullable.
Success returns `204` with no body; invalid/nonpositive IDs return `400`, missing
categories return `404`, and store failures return `500`. If either database step
fails, neither unassignment nor deletion is committed. The GUI confirms before
deleting, keeps errors in the dialog, and refreshes bookmarks/categories after
success. This route remains behind the VoidAuth-protected ingress; there is no
external-token category-delete endpoint. Deploy the updated backend with the new
frontend; older backends do not register this DELETE route.

Normal listing excludes hidden links unless given
`?include_hidden=true`; hidden is a presentation flag, not authorization.
The dashboard uses that option for management and filters hidden entries from
normal display. Reorder payloads include all bookmarks exactly once, including
hidden entries; writes are transactional.
The GUI sends this full payload when a bookmark is dropped within its category.
It moves the visible category's IDs through only their own slots in the complete
order, preserving the placement of other categories and hidden-but-not-shown
links. Showing hidden links allows them to be dragged too. Uncategorized supports
the same reordering. Pointer/touch handles and keyboard sorting share this path;
cross-category/outside drops and Escape cancellations do not write. Order changes
are displayed optimistically and reconciled after saving; rejected/unconfirmed
saves discard the preview and reload server state. A confirmed save with a failed
refresh retains its preview until a successful refresh supplies canonical data.
The API still assigns dense numeric positions, so preserving a global slot does
not promise that an old numeric position with gaps stays unchanged. Bookmark
names, URLs, categories, and hidden flags are not rewritten by a reorder.

Example:

```json
{"title":"Calendar","url":"https://calendar.example.com","category_id":1,"hidden":false}
```

The additional CSV
API accepts/returns `{"content":"..."}`. Rows contain `"name","URL"` and appear
only in Raycast output; CSV is independent of normal bookmarks and not exposed
as another homepage organizing system. The Bookmarks toolbar's **Edit CSV** button
opens a full-content, non-wrapping text editor backed by these GET/PUT routes.
Editing and saving are unavailable until a valid text response has loaded; failed
loads offer a retry rather than an editable blank document. Save errors retain
the draft, and pending saves lock editing/closing to prevent duplicate writes.
The dialog closes only after a successful JSON response confirms the submitted
contents; an HTML login response or an invalid acknowledgment retains the draft.
Saving replaces the whole CSV, including clearing it when the editor is empty.
Cancel, Escape, or closing the dialog discards unsaved edits when no save is in
progress. CSV items omit `id`. Rows are parsed one line at a time: a malformed row, a row
without a URL, or an exact duplicate is skipped without hiding the rows after it.
A row with an unquoted comma in its name uses the last field as the URL, and
trailing empty fields (a trailing comma) are ignored. The
editor does not validate or rewrite the CSV format.

Raycast (`GET /api/external/bookmarks/raycast`, Bearer token only) returns the
category bookmarks in dashboard order, hidden ones always included and marked
`"hidden":true`, followed by the CSV links. It takes no query parameters:

```json
{"items":[{"id":"bookmark:1","title":"Calendar","url":"https://calendar.example.com","category":"Work","source":"bookmark","hidden":false},
          {"id":"csv:3f1c...","title":"Docs","url":"https://docs.example.com","source":"csv","hidden":false}],
 "csv_skipped":[{"line":7,"reason":"expected \"name\",\"URL\""}]}
```

`id` is stable per bookmark (database ID, or a hash of the CSV name and URL) so
clients can rank by usage. Uncategorized bookmarks report `"Uncategorized"`; CSV
links have no category. `csv_skipped` lists the CSV lines that were ignored.

## Notify

`POST /api/mail/send` and the token-protected external equivalent accept
**multipart/form-data**, including without attachments. Fields: required `body`,
optional `subject`, `recipient` (`private`/`work`), `to`, and repeated
`attachments`. JSON is not supported. `recipient` selects a configured server
destination; it cannot be combined with `to`. With neither, private is used.
Unknown recipients return `400`; an unconfigured selected destination returns
`503` without falling back. Message prefixes have no routing meaning.

When subject is absent, the first nonempty body line supplies it, limited to 80
characters. Each attachment is limited to 10 MiB; oversized files are rejected,
not truncated. External mail also enforces a 32 MiB total request limit (`413`),
multipart media type (`415`), and authenticates before parsing uploads. Accepted
calls return `202` (queued, not necessarily delivered). Disabled SMTP or full
queues return `503`. Later delivery failures are logged. There is no idempotency
key; retrying an ambiguous network failure may queue duplicates.

The UI defaults to Private email, supports picker/drop attachments, and detects
duplicates by name, size, and last-modified time. Sending locks the form. Failure
retains the draft/attachments; success clears them and restores Private email.

SMTP settings: `MAILER_SMTP_HOST`, `MAILER_SMTP_FROM`, optional username/password,
and `SMTP_PORT` (587). Destinations: `MAILER_EMAIL_PRIVATE`, `MAILER_EMAIL_WORK`.
If host or from is empty, the mailer is disabled. Credentials stay server-side.

## Storage

- `POST /api/storage/upload`: multipart `file`.
- `POST /api/storage/uploads`: repeated multipart `files`, at most 20 per request.
  Returns `201` for all success or `207` with individual results for partial/all
  failures. The UI keeps only failed files selected for retry.
- `GET /api/storage/files`: listing.
- `GET /api/storage/files/{filename}`: download/preview.
- `GET /api/storage/downloads`: private history.

Uploads do not overwrite existing names. Default maximum: 100 MiB per file.
`STORAGE_UPLOAD_DIR` defaults to `uploads`; Docker uses `/data/uploads`.
`STORAGE_CLEANUP_DAYS` defaults to 30; `0` disables scheduled cleanup. Startup
cleanup may remove expired uploads immediately. There is no GUI delete feature.

History is persisted in SQLite, newest recorded response first, capped by the
positive `STORAGE_DOWNLOAD_HISTORY_LIMIT` (1000). It includes filename, client
IP, UTC RFC3339 timestamp, and user agent. The UI formats time in the browser's
local timezone and escapes all metadata. Successful `200`, `206`, and `304` GETs
count; failures/listing/invalid ranges do not. Previews, range requests, and
revalidation count separately. Entries record server responses, not complete
receipt. File and history responses use `no-store`; older cache hits that never
reach the server cannot be tracked. Pruning live history does not remove backups.
Download metadata is sensitive: keep history and the SQLite file private.

`STORAGE_DOWNLOAD_EXCLUDED_CIDRS` optionally excludes new download history entries
whose resolved client IP belongs to a configured network. Set it to
`192.168.1.0/24` to omit that home subnet, or supply comma-separated IPv4/IPv6
CIDRs (for example `192.168.1.0/24,fd00::/8`). Empty/unset excludes nothing;
invalid CIDRs or empty entries in a nonempty list fail startup. Downloads and
existing history are unchanged, and excluded requests do not prune history.
Apply configuration changes by restarting the app (recreate the container when
changing its environment). This setting does not suppress HTTP access logs.

Set `TRUSTED_PROXIES` to comma-separated ingress peer IPs/CIDRs **as home sees
them**, not the auth server's address. Empty trusts no forwarded headers; invalid
entries fail initialization. Only `X-Forwarded-For` from trusted peers informs
download/log client IPs, walking from the rightmost peer to the first untrusted
address. Avoid shared/broad NAT subnets. Verify each hop if a CDN precedes Caddy.
Download exclusions use this same resolved IP: if NAT or a proxy masks an external
client with an excluded address, its download history is also skipped. Exclusions
do not grant trust to proxies or inspect untrusted forwarded headers.

## Reading list

- `POST /api/reading-list/items`: JSON `url`, optional `title`; requires JSON media
  type (`415` otherwise). An absent title is scraped from the page.
- `GET /api/reading-list/items`: private listing with request provenance.
- `GET /api/reading-list/rss`: personal RSS feed.
- `GET /api/reading-list/bookmarklet-input?url=...&title=...`: review form only.
- `POST /api/reading-list/bookmarklet-input`: explicit, CSRF-protected save.

Dragging “Save to home” into your bookmarks bar creates a credential-free
bookmarklet pointing at the current origin. Opening/refreshing its form never
writes data. The review card has a red background and a prominent “Nothing has
been saved yet” message. Only a successful save shows the green “Saved to your
reading list” confirmation card. Both states remain distinct in dark mode and
use text as well as color to communicate whether the page has been saved.
Saving requires an exact same-origin Origin header and a matching
hidden nonce/host-only `__Host-home_reading_list_csrf` cookie: Secure, HttpOnly,
SameSite=Strict, 15-minute browser lifetime. Form bodies are capped at 16 KiB.
Opening another form replaces the cookie; saving clears it. Expired/superseded
forms must be reopened. Invalid CSRF returns `403` without writing. Confirmation
provides a link to the saved page, never an automatic redirect. `return_to` is
ignored. Use HTTPS so the secure cookie works; protect both methods at ingress.

The form uses `Referrer-Policy: same-origin` to retain browser Origin on POST;
do not override it to `no-referrer` at ingress. Confirmation uses `no-referrer`.
The JSON external API remains available for non-browser clients with Bearer auth.

Private item JSON includes `client_ip`, `user_agent`, and `referer` (origin only,
without path/query). These are not in RSS or confirmation pages. Browser-save
metadata describes the save POST, not the original source-page navigation.
Reading-list IP extraction retains its distinct behavior: first valid forwarded
IP if provided, otherwise the connection IP. It does not authenticate forwarded
headers, so direct clients can forge it. Keep the port private and regard request
metadata as client-supplied, not verified identity. Old entries can have no details.

`READING_LIST_CLEANUP_DAYS` defaults to 30; `0` disables cleanup. Startup cleanup
can immediately remove expired entries.

## Incident manager

`GET /api/incident-manager` returns today's duties and the next 13 days, with
`timezone`, `range_start`, `range_end`, and `duties`. Each duty includes summary,
description, location, start/end timestamps, and `all_day`. Disabled configuration
returns `503`; a failed calendar load returns `502`; an empty successful feed
has an explicit empty UI state. Calendar text is rendered as text, never HTML.

`INCIDENT_MANAGER_ICAL_URL` enables the worker and overview. Treat token-bearing
URLs as secrets. It requires `INCIDENT_MANAGER_NOTIFICATION_EMAILS`, a
comma-separated recipient list. `INCIDENT_MANAGER_NOTIFICATION_TIME` defaults to
`17:00`. Scheduling and target days use **Europe/Amsterdam**, including DST.
The daily worker fetches an iCalendar feed and emails next-day overlapping duties
to each recipient separately. All-day, timed, recurring RRULE/EXDATE, and
cancelled events are handled. Opening the dashboard does not send notifications.

## Services

The Services section shows the Docker containers on the host home runs on. All
three routes are dashboard routes behind VoidAuth; none is public or token-based.

| Method | Path | Returns |
| --- | --- | --- |
| GET | `/api/services` | `containers` (running first, then by name) and optional `host` facts |
| GET | `/api/services/stats` | `stats` keyed by container ID, running containers only |
| GET | `/api/services/{id}/logs?tail=200&since=…` | `lines` of stdout/stderr, oldest first |

Each container has `id`, `name`, `image`, `state`, Docker's human-readable
`status`, `health` when it has a health check, `created_at`, published `ports`,
and its Compose `project`/`service` when started by Compose. Statistics are
`cpu_percent` (100 is one full core, as in `docker stats`), `memory_usage_bytes`
excluding reclaimable page cache, `memory_limit_bytes`, cumulative
`network_rx_bytes`/`network_tx_bytes`, their rates
`network_rx_bytes_per_second`/`network_tx_bytes_per_second`, and `pids`. CPU usage
and the network rates are measured between two requests for statistics, with
nothing sampling in the background, so they are absent on a container's first
reading and after more than a minute without requests; the dashboard then reads
once more a second later. A container that fails mid-reading is left out. The
container list is reused for two seconds and the host facts for ten minutes, so
one dashboard refresh asks Docker for each only once. Log lines carry `stream`, `text`, and a `timestamp` when
Docker supplied one. `tail` accepts 1–2000 and at most 4 MiB is read. `since` is
an optional RFC 3339 time that limits the result to lines written at or after it;
a line stamped exactly `since` is returned again, so the live log view drops the
ones it already shows. Terminal
escape sequences are removed, and container names, images and log text are
rendered as text, never HTML. The dashboard refreshes the list every 15 seconds
while the section is visible; the log viewer's Live mode re-reads every 3 seconds.

`DOCKER_HOST` selects the daemon (default `unix:///var/run/docker.sock`;
`tcp://host:port` and `http(s)://host:port` also work). When Docker cannot be
reached the routes return `503` with the reason: no socket at that path, or
permission denied because the container user lacks the socket's group (the image
adds that group automatically at startup unless you override its user). Other
Docker failures return `502`, an unknown container `404`, and a malformed ID or
`tail` `400`.

home only ever sends `GET` requests to Docker: it cannot start, stop, exec into
or change containers. That is a property of this code, not of the mount. **Access
to the Docker socket is root-equivalent on the host**, and a `:ro` bind mount does
not restrict the API. If that is more than you want to grant, run a socket proxy
that allows only `GET /containers/*` (and optionally `/info`) and set
`DOCKER_HOST=tcp://<proxy>:2375`. Logs and image names can also reveal secrets
and internal details to anyone who reaches the dashboard, so keep these routes
behind VoidAuth and do not add them to an ingress bypass.

## General configuration and health

| Setting | Default | Meaning |
| --- | --- | --- |
| `HTTP_BIND_ADDR` | `0.0.0.0:3000` | Listen address |
| `SQLITE_PATH` | `home.db` locally | Database; Docker uses `/data/home.db` |
| `LOG_LEVEL` | info logging | `debug`, `info`, `warn` or `error` (log/slog level) |
| `ENABLE_ACCESS_LOGS` | false | Method/path logs with queries omitted |
| `TRUSTED_PROXIES` | empty | Narrow trusted ingress peers |
| `DOCKER_HOST` | `unix:///var/run/docker.sock` | Docker Engine API for Services |

Use `.env.example` for the complete settings inventory. Existing process
variables take precedence over an optional `.env`. Invalid numeric limits and
enabled-calendar settings fail configuration loading. `/api/health` returns
`{"status":"ok"}`; it is a liveness check, not provider-delivery verification.
Ingress policy controls external health access. `/api/uptime` returns
`{"started_at":"…","uptime_seconds":12345}` for the dashboard footer ("up 3 days,
4 hours"); unlike health it stays behind the authenticated ingress. The footer
counts on from `uptime_seconds`, so the browser's clock does not matter, and hides
the value if the request fails. The API specification lives at
`/openapi.yaml`, and the interactive UI at `/docs/index.html`.
