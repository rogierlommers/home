# Home Raycast extension

Raycast commands for the `home` app's token-authenticated `/api/external` API.

| Command | Endpoint | What it does |
| --- | --- | --- |
| Search Bookmarks | `GET /api/external/bookmarks/raycast` | Lists all bookmarks (DB, hidden ones included, + CSV links) with their category, ranked by how often you open them. Cached between launches; `⌘R` reloads. Warns when CSV rows were skipped. |
| Send Note | `POST /api/external/mail/send` | Form with note, optional subject, recipient (private/work) and attachments. |
| Quick Note | `POST /api/external/mail/send` | No-view command: type the note as an argument and it is mailed immediately. |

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
