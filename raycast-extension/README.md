# Home Raycast extension

Raycast commands for the `home` app's token-authenticated `/api/external` API.

| Command | Endpoint | What it does |
| --- | --- | --- |
| Search Bookmarks | `GET /api/external/bookmarks/raycast` | Lists all bookmarks (DB, hidden ones included, + CSV links) with their category, ranked by how often you open them. Cached between launches; `⌘R` reloads. Warns when CSV rows were skipped. |
| Send Note | `POST /api/external/mail/send` | Form with note, optional subject, recipient (private/work) and attachments. |
| Quick Note | `POST /api/external/mail/send` | No-view command: type the note as an argument and it is mailed immediately. |

## Searching from Raycast's root search

Raycast does not let extensions add results to its root search, so there are three ways to get there quickly:

- **Argument:** give Search Bookmarks an alias such as `bm` (Raycast Settings → Extensions → Home). `bm jira` then `↵` opens the list already filtered on "jira".
- **Fallback command:** add Search Bookmarks with Raycast's **Manage Fallback Commands** command. When root search finds nothing, pick it and the list opens filtered on what you typed.
- **Quicklinks:** in the list, `⌘⇧L` (Create Quicklink) saves the selected bookmark as a Raycast Quicklink, which does appear directly in root search. Quicklinks are copies: they do not update when the bookmark changes.

## Preferences

- **Home URL**: defaults to `https://home.lommers.org`.
- **API Token**: the `API_TOKEN` (`HOME_API_TOKEN` in services-compose) value. Stored in Raycast's encrypted preferences; never commit it.
- **Default Recipient**: `private` or `work`.

## Install locally

```bash
cd raycast-extension
npm install
npm run dev   # imports the extension into Raycast; stop with Ctrl+C, it stays installed
```

`npm run build` type-checks and bundles; `npm run lint` also validates `author`
against the Raycast Store, which only matters for publishing.
