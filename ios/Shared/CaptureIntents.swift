import AppIntents
import Observation

enum CaptureMode: String, Sendable {
    case note, photo, voice
}

/// Carries "open on this capture" from an intent to the UI. Intents that open the app
/// run in the app's process, so this needs no shared storage. There is deliberately no
/// URL scheme: a web page could otherwise start a recording.
@MainActor @Observable
final class CaptureRouter {
    static let shared = CaptureRouter()
    var requested: CaptureMode?
}

struct CaptureNoteIntent: AppIntent {
    static let title: LocalizedStringResource = "New Note"
    static let description = IntentDescription("Opens Home Capture, ready to type a note.")
    static let supportedModes: IntentModes = .foreground

    @MainActor func perform() async throws -> some IntentResult {
        CaptureRouter.shared.requested = .note
        return .result()
    }
}

struct CapturePhotoIntent: AppIntent {
    static let title: LocalizedStringResource = "Take Photo"
    static let description = IntentDescription("Opens Home Capture with the camera.")
    static let supportedModes: IntentModes = .foreground

    @MainActor func perform() async throws -> some IntentResult {
        CaptureRouter.shared.requested = .photo
        return .result()
    }
}

struct CaptureVoiceIntent: AppIntent {
    static let title: LocalizedStringResource = "Record Voice Memo"
    static let description = IntentDescription("Opens Home Capture and starts recording.")
    static let supportedModes: IntentModes = .foreground

    @MainActor func perform() async throws -> some IntentResult {
        CaptureRouter.shared.requested = .voice
        return .result()
    }
}
