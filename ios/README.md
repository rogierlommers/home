# Home Capture for iOS

Sends notes, photos and voice memos from an iPhone to the `home` app, which mails
them. It uses the existing `POST /api/external/mail/send`; no backend changes needed.

| Capture | What arrives |
| --- | --- |
| Note | The text. Its first line is the subject. |
| Photo | Up to 10 photos per pick as JPEG, with an optional caption. Large sets are split over several mails of at most about 20 MB. Location and other metadata are removed. |
| Voice memo | An `.m4a` of at most 20 minutes. When the language is supported, the text appears while you speak and an on-device transcript of the recording becomes the mail's text. |

Ways in: the app itself, the share sheet of other apps (photos, text and web pages),
Home Screen and Lock Screen widgets, Control Center, the Action button (choose Controls or Shortcut in iPhone Settings), Siri and Shortcuts.
"Send Note" in Shortcuts sends text without opening the app.

## Install on your iPhone

Needs Xcode 26 or later and iOS 26 or later.

1. Create `ios/Config/Local.xcconfig` (ignored by git) with your team ID, which is
   shown in Xcode under Settings > Accounts or on developer.apple.com:

   ```text
   DEVELOPMENT_TEAM = ABCDE12345
   ```

   Add `BUNDLE_PREFIX = something.unique` if Apple refuses `org.lommers.home`.
2. Open `ios/HomeCapture.xcodeproj`, pick your iPhone and press Run.
3. In the app, enter the URL of your home app and its `API_TOKEN`, then
   **Test connection**. The test reads the bookmarks endpoint and sends no mail.

With a free Apple account the app stops working after 7 days and must be run from
Xcode again. A paid developer account extends that to a year.

The ingress must let `POST /api/external/mail/send` and `GET /api/external/bookmarks`
through without the VoidAuth login; see [the API docs](../docs/api.md#authentication-and-ingress).

## How sending works

The app briefly shows the outcome: green when home accepted the capture, orange when
it will be retried, red when you need to do something.

The main screen shows the last 5 captures with their state. The tray button lists what is **Queued** and the last 100 captures that were **Sent**.
The Sent list is kept on the phone only and holds the text and small thumbnails of
photos, not the full photos or recordings. Deleting from it does not affect the mails.

Every capture is written to an outbox on the phone first, then handed to iOS as a
background upload, and deleted only when home answers `202`.

- No connection: iOS sends it once the server can be reached, even with the app closed.
- `5xx`, `408`, `429`: retried after 30 seconds, then with doubling delays up to an hour.
- Other answers, such as a wrong token or a login page: kept in the outbox with the
  reason, until you fix the cause and retry.
- Force-quitting the app stops uploads until you open it again.

The share sheet sends straight away, without opening the app. If that fails, it says
why and keeps the capture; it is sent the next time you open Home Capture.

Known limits, both on the server side: `202` means home queued the mail, so a later
SMTP failure is only visible in home's log. And if the connection breaks after home
received a capture but before the phone got the answer, the retry arrives as a
second mail.

The token is stored in the Keychain, shared with the share sheet through the app
group `group.<BUNDLE_PREFIX>.capture`. It does not leave this device in backups. It
gives access to all of `/api/external`, so rotate `API_TOKEN` if the phone is lost.

## Tests

```sh
xcodebuild test -project ios/HomeCapture.xcodeproj -scheme HomeCapture \
  -destination 'platform=iOS Simulator,name=iPhone 18 Pro'
```

The transcription test is skipped in the simulator, which has no speech analysis.
To try the app against a local backend, use `http://localhost:3000`; plain HTTP is
refused for every other host. CI builds the app and runs these
tests when something in `ios/` changes.
