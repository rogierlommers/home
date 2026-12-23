import Foundation
import Observation

/// One mail waiting to be accepted by home.
struct Capture: Codable, Identifiable, Sendable {
    enum Kind: String, Codable, Sendable { case note, photo, voice }

    var id = UUID()
    var kind: Kind
    var created = Date()
    var recipient: Recipient
    var subject: String?
    var body: String
    /// File names inside this capture's own directory.
    var files: [String] = []
    /// Files that have a thumbnail. Optional: absent in data from before thumbnails.
    var thumbnails: [String]?
    var needsTranscript = false

    /// Goes up with every upload, so late answers for a replaced upload are recognised.
    var attempt = 0
    /// Handed to the system and not answered yet.
    var submitted = false
    var submittedAt: Date?
    var failures = 0
    var lastError: String?
    /// Retrying cannot help until the user changes something.
    var blocked = false
}

/// What the Sent list remembers. Of photos only a thumbnail is kept, of recordings nothing.
struct SentCapture: Codable, Identifiable, Hashable, Sendable {
    let id: UUID
    let kind: Capture.Kind
    let recipient: Recipient
    let text: String
    let fileCount: Int
    var thumbnails: [String]?
    let sent: Date
}

/// A queued or sent capture, for lists that show both.
enum Message: Identifiable {
    case queued(Capture)
    case sent(SentCapture)

    var id: UUID {
        switch self {
        case .queued(let capture): capture.id
        case .sent(let capture): capture.id
        }
    }

    var text: String {
        switch self {
        case .queued(let capture): capture.body
        case .sent(let capture): capture.text
        }
    }

    var thumbnails: [String] {
        switch self {
        case .queued(let capture): capture.thumbnails ?? []
        case .sent(let capture): capture.thumbnails ?? []
        }
    }

    var date: Date {
        switch self {
        case .queued(let capture): capture.created
        case .sent(let capture): capture.sent
        }
    }
}

struct UploadID: Hashable, Sendable {
    let capture: UUID
    let attempt: Int

    var text: String { "\(capture.uuidString)|\(attempt)" }

    init(capture: UUID, attempt: Int) {
        self.capture = capture
        self.attempt = attempt
    }

    init?(text: String?) {
        guard let parts = text?.split(separator: "|"), parts.count == 2,
              let capture = UUID(uuidString: String(parts[0])), let attempt = Int(parts[1])
        else { return nil }
        self.init(capture: capture, attempt: attempt)
    }
}

enum UploadResult: Sendable {
    case answered(status: Int, body: String)
    case failed(String)
}

@MainActor
protocol Uploader: AnyObject {
    var onFinish: ((UploadID, UploadResult) -> Void)? { get set }
    func upload(_ id: UploadID, request: URLRequest, file: URL, after delay: TimeInterval)
    /// Uploads the system still holds; true when bytes have already left the phone.
    func active() async -> [UploadID: Bool]
    func cancel(_ id: UploadID)
}

/// The outcome of a send, for the UI to show briefly.
struct Notice: Identifiable, Equatable {
    enum Kind { case sent, waiting, failed }

    let id = UUID()
    let kind: Kind
    let message: String
}

/// Stores every capture on disk first and removes it only once home answers 202.
@MainActor @Observable
final class Outbox {
    static let shared = Outbox(
        directory: URL.applicationSupportDirectory.appending(path: "Outbox"),
        uploader: BackgroundUploader.shared,
        server: { Settings.shared.server },
        transcribe: { await Transcriber.transcribe($0) },
        online: { Connection.shared.online })

    static let sentLimit = 100

    private(set) var captures: [Capture] = []
    /// The latest accepted captures, newest first.
    private(set) var sent: [SentCapture] = []
    private(set) var notice: Notice?

    private let directory: URL
    private let uploader: any Uploader
    private let server: () -> Server?
    private let transcribe: (URL) async -> String?
    private let online: () -> Bool
    private let answerGrace: Duration
    private let waitingAfter: Duration
    @ObservationIgnored private var resuming = false
    @ObservationIgnored private var transcribing: Set<UUID> = []

    init(directory: URL, uploader: any Uploader, server: @escaping () -> Server?,
         transcribe: @escaping (URL) async -> String?,
         online: @escaping () -> Bool = { true }, answerGrace: Duration = .seconds(3),
         waitingAfter: Duration = .seconds(6)) {
        self.directory = directory
        self.uploader = uploader
        self.server = server
        self.transcribe = transcribe
        self.online = online
        self.answerGrace = answerGrace
        self.waitingAfter = waitingAfter
        load()
        uploader.onFinish = { [weak self] in self?.finish($0, $1) }
    }

    /// The newest messages, whether or not they have been sent yet.
    func recent(_ count: Int) -> [Message] {
        let all = captures.map(Message.queued) + sent.prefix(count).map(Message.sent)
        return Array(all.sorted { $0.date > $1.date }.prefix(count))
    }

    // MARK: Adding

    /// Throws when the capture could not be stored; the caller must then keep the draft.
    func add(_ capture: Capture, files: [Mail.File] = []) throws {
        var capture = capture
        capture.files = files.map(\.name)
        let small = files.filter { $0.thumbnail != nil }
        if !small.isEmpty { capture.thumbnails = small.map(\.name) }
        let folder = folder(capture.id)
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            if !small.isEmpty {
                try FileManager.default.createDirectory(at: thumbnailFolder(capture.id), withIntermediateDirectories: true)
                for file in small { try file.thumbnail!.write(to: thumbnail(capture.id, file.name)) }
            }
            for file in files { try file.data.write(to: folder.appending(path: file.name)) }
            try write(capture)
        } catch {
            try? FileManager.default.removeItem(at: folder)
            removeThumbnails(capture.id)
            throw error
        }
        captures.append(capture)
        process(capture.id)
    }

    /// Moves a finished recording in, so it is never held in memory or copied.
    func addRecording(_ recording: URL, recipient: Recipient, created: Date) throws {
        let capture = Capture(
            kind: .voice, created: created, recipient: recipient,
            subject: "Voice memo \(created.mailText)", body: "Voice memo \(created.mailText)",
            files: ["voice-\(created.fileText).m4a"], needsTranscript: true)
        let folder = folder(capture.id)
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            try write(capture)
            try FileManager.default.moveItem(at: recording, to: folder.appending(path: capture.files[0]))
        } catch {
            try? FileManager.default.removeItem(at: folder)
            throw error
        }
        captures.append(capture)
        process(capture.id)
    }

    // MARK: Sending

    /// Restarts whatever is not already on its way. Call at launch and on returning to the app.
    func resume() async {
        guard !resuming else { return }
        resuming = true
        defer { resuming = false }
        let before = await uploader.active()
        if captures.contains(where: { $0.submitted && before[$0.uploadID] == nil }) {
            // The answer may be on its way from the system. Resending now could mail it twice.
            try? await Task.sleep(for: answerGrace)
        }
        // Captures added or resubmitted while we wait are already being handled.
        let known = Set(captures.map(\.uploadID))
        let active = await uploader.active()
        for capture in captures where !capture.blocked && known.contains(capture.uploadID) {
            if let started = active[capture.uploadID] {
                // iOS retries an unreachable server at its own slow pace, so start those and
                // delayed retries afresh. Never interrupt a transfer: that could mail it twice.
                guard !started, capture.lastError != nil || capture.isWaiting else { continue }
                uploader.cancel(capture.uploadID)
            }
            process(capture.id)
        }
    }

    func retry(_ id: UUID) {
        guard let capture = self[id] else { return }
        uploader.cancel(capture.uploadID)
        change(id) { $0.blocked = false; $0.failures = 0; $0.lastError = nil }
        process(id)
    }

    /// After a settings change, uploads that never got an answer must use the new server.
    func settingsChanged() async {
        let active = await uploader.active()
        for capture in captures where active[capture.uploadID] != true { retry(capture.id) }
    }

    func delete(_ id: UUID) {
        guard let capture = self[id] else { return }
        uploader.cancel(capture.uploadID)
        remove(id)
        removeThumbnails(id)
    }

    /// Only forgets them on this phone; the mails are unaffected.
    func removeSent(_ id: UUID) {
        sent.removeAll { $0.id == id }
        removeThumbnails(id)
        writeSent()
    }

    func clearSent() {
        for capture in sent { removeThumbnails(capture.id) }
        sent = []
        writeSent()
    }

    private func process(_ id: UUID) {
        guard let capture = self[id] else { return }
        if capture.needsTranscript {
            guard transcribing.insert(id).inserted else { return }
            Task {
                let text = await transcribe(folder(id).appending(path: capture.files[0]))
                transcribing.remove(id)
                change(id) {
                    $0.needsTranscript = false
                    if let text, !text.isEmpty {
                        $0.subject = "Voice memo: \(text.prefix(60))"
                        $0.body = text
                    }
                }
                submit(id)
            }
        } else {
            submit(id)
        }
    }

    private func submit(_ id: UUID, after delay: TimeInterval = 0) {
        // Without settings the capture simply waits.
        guard let capture = self[id], let server = server() else { return }
        let boundary = "home-\(UUID().uuidString)"
        do {
            var fields = [("body", Mail.wrap(capture.body)), ("recipient", capture.recipient.rawValue)]
            if let subject = capture.subject { fields.append(("subject", subject)) }
            let folder = folder(id)
            let files = try capture.files.map {
                Mail.File(name: $0, data: try Data(contentsOf: folder.appending(path: $0)))
            }
            let form = folder.appending(path: "form")
            try Mail.form(boundary: boundary, fields: fields, files: files).write(to: form, options: .atomic)
            change(id) { $0.attempt += 1; $0.submitted = true; $0.submittedAt = Date() }
            uploader.upload(self[id]!.uploadID, request: server.mailRequest(boundary: boundary),
                            file: form, after: delay)
            if delay == 0 { noticeIfWaiting(self[id]!.uploadID) }
        } catch {
            change(id) { $0.blocked = true; $0.lastError = error.localizedDescription }
            notice = Notice(kind: .failed, message: error.localizedDescription)
        }
    }

    /// iOS does not report an unreachable server, it just keeps trying. So look for
    /// uploads that have not sent a byte after a few seconds.
    private func noticeIfWaiting(_ upload: UploadID) {
        guard online() else {
            notice = Notice(kind: .waiting, message: "No internet connection. This will be sent automatically once there is.")
            return
        }
        Task {
            try? await Task.sleep(for: waitingAfter)
            let started = await uploader.active()[upload]
            guard started == false, let capture = self[upload.capture],
                  capture.uploadID == upload, capture.submitted else { return }
            notice = Notice(kind: .waiting, message: "Your home app can't be reached. This will be sent automatically once it can.")
        }
    }

    private func finish(_ upload: UploadID, _ result: UploadResult) {
        guard let capture = self[upload.capture], capture.attempt == upload.attempt else { return }
        let message: String
        var blocked = false
        switch result {
        case .answered(202, _):
            notice = Notice(kind: .sent, message: "Accepted by your home app")
            sent.insert(SentCapture(id: capture.id, kind: capture.kind, recipient: capture.recipient,
                                    text: capture.body, fileCount: capture.files.count,
                                    thumbnails: capture.thumbnails, sent: Date()), at: 0)
            for old in sent.dropFirst(Self.sentLimit) { removeThumbnails(old.id) }
            sent = Array(sent.prefix(Self.sentLimit))
            writeSent()
            remove(capture.id)
            return
        case .answered(let status, let body):
            message = Server.explain(status: status, body: body)
            blocked = status < 500 && status != 408 && status != 429
        case .failed(let error):
            message = error
        }
        change(capture.id) {
            $0.submitted = false
            $0.failures += 1
            $0.lastError = message
            $0.blocked = blocked
        }
        if blocked {
            notice = Notice(kind: .failed, message: message)
        } else if capture.failures == 0 {
            // Automatic retries that fail again stay quiet; the outbox shows them.
            notice = Notice(kind: .waiting, message: "\(message) It is retried automatically.")
        }
        if !blocked { submit(capture.id, after: Self.delay(failures: capture.failures + 1)) }
    }

    /// 30 s, 1 min, 2 min, … up to an hour.
    static func delay(failures: Int) -> TimeInterval {
        min(3600, 30 * pow(2, Double(min(failures, 10) - 1)))
    }

    // MARK: Storage

    subscript(id: UUID) -> Capture? { captures.first { $0.id == id } }

    private func folder(_ id: UUID) -> URL { directory.appending(path: id.uuidString) }

    func thumbnail(_ id: UUID, _ name: String) -> URL { thumbnailFolder(id).appending(path: name) }

    /// Outside the capture's own folder, because they outlive it.
    private func thumbnailFolder(_ id: UUID) -> URL {
        directory.appendingPathExtension("thumbnails").appending(path: id.uuidString)
    }

    private func removeThumbnails(_ id: UUID) {
        try? FileManager.default.removeItem(at: thumbnailFolder(id))
    }

    private var sentFile: URL { directory.appendingPathExtension("sent.json") }

    private func writeSent() {
        try? JSONEncoder().encode(sent).write(to: sentFile, options: .atomic)
    }

    private func write(_ capture: Capture) throws {
        try JSONEncoder().encode(capture)
            .write(to: folder(capture.id).appending(path: "capture.json"), options: .atomic)
    }

    private func change(_ id: UUID, _ edit: (inout Capture) -> Void) {
        guard let index = captures.firstIndex(where: { $0.id == id }) else { return }
        edit(&captures[index])
        try? write(captures[index])
    }

    private func remove(_ id: UUID) {
        captures.removeAll { $0.id == id }
        try? FileManager.default.removeItem(at: folder(id))
    }

    private func load() {
        let folders = (try? FileManager.default.contentsOfDirectory(
            at: directory, includingPropertiesForKeys: nil)) ?? []
        captures = folders.compactMap {
            guard let data = try? Data(contentsOf: $0.appending(path: "capture.json")) else { return nil }
            return try? JSONDecoder().decode(Capture.self, from: data)
        }.sorted { $0.created < $1.created }
        sent = (try? JSONDecoder().decode([SentCapture].self, from: Data(contentsOf: sentFile))) ?? []
    }
}

extension Capture {
    var uploadID: UploadID { UploadID(capture: id, attempt: attempt) }

    /// Without an answer long enough that the server is probably unreachable.
    var isWaiting: Bool { submitted && Date().timeIntervalSince(submittedAt ?? .distantPast) > 10 }
}

extension Date {
    /// ASCII on purpose: home puts subjects in the mail header unencoded.
    var mailText: String { Self.format("d MMM yyyy HH:mm", self) }
    var fileText: String { Self.format("yyyyMMdd-HHmmss", self) }

    private static func format(_ pattern: String, _ date: Date) -> String {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = pattern
        return formatter.string(from: date)
    }
}
