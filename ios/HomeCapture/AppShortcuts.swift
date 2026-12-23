import AppIntents

/// Sends text without opening the app, for Siri and the Shortcuts app.
struct SendNoteIntent: AppIntent {
    static let title: LocalizedStringResource = "Send Note"
    static let description = IntentDescription("Sends text to your home app without opening it.")

    @Parameter(title: "Note", inputOptions: String.IntentInputOptions(multiline: true), requestValueDialog: "What's the note?")
    var text: String

    @MainActor func perform() async throws -> some IntentResult & ProvidesDialog {
        let body = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !body.isEmpty else { throw $text.needsValueError("What's the note?") }
        try Outbox.shared.add(Capture(kind: .note, recipient: Settings.shared.recipient, body: body))
        return .result(dialog: Settings.shared.server == nil
            ? "Saved. Open Home Capture to finish the setup." : "Note queued.")
    }
}

struct HomeShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: CaptureNoteIntent(), phrases: ["New note in \(.applicationName)"],
                    shortTitle: "New Note", systemImageName: "square.and.pencil")
        AppShortcut(intent: CapturePhotoIntent(), phrases: ["Take a photo with \(.applicationName)"],
                    shortTitle: "Take Photo", systemImageName: "camera")
        AppShortcut(intent: CaptureVoiceIntent(), phrases: ["Record a memo with \(.applicationName)"],
                    shortTitle: "Record Voice Memo", systemImageName: "mic")
        AppShortcut(intent: SendNoteIntent(), phrases: ["Send a note to \(.applicationName)"],
                    shortTitle: "Send Note", systemImageName: "paperplane")
    }
}
