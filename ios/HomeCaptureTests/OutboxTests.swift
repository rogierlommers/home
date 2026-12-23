import Foundation
import Testing
@testable import HomeCapture

@MainActor
private final class FakeUploader: Uploader {
    var onFinish: ((UploadID, UploadResult) -> Void)?
    var uploads: [(id: UploadID, request: URLRequest, form: String, delay: TimeInterval)] = []
    var held: [UploadID: Bool] = [:]
    var cancelled: [UploadID] = []
    private(set) var checks = 0

    func upload(_ id: UploadID, request: URLRequest, file: URL, after delay: TimeInterval) {
        uploads.append((id, request, String(decoding: (try? Data(contentsOf: file)) ?? Data(), as: UTF8.self), delay))
        held[id] = false
    }
    func active() async -> [UploadID: Bool] {
        checks += 1
        return held
    }
    func cancel(_ id: UploadID) { cancelled.append(id); held[id] = nil }
    func answer(_ status: Int, _ body: String = "") {
        let id = uploads.last!.id
        held[id] = nil
        onFinish?(id, .answered(status: status, body: body))
    }
}

@MainActor
struct OutboxTests {
    private let uploader = FakeUploader()
    private let directory = URL.temporaryDirectory.appending(path: UUID().uuidString)

    private func outbox(configured: Bool = true, transcript: String? = nil, online: Bool = true) -> Outbox {
        Outbox(directory: directory, uploader: uploader,
               server: { configured ? Server(baseURL: "https://home.test", token: "secret") : nil },
               transcribe: { _ in transcript }, online: { online }, answerGrace: .zero, waitingAfter: .milliseconds(20))
    }

    private var stored: Int { (try? FileManager.default.contentsOfDirectory(atPath: directory.path).count) ?? 0 }
    private let note = Capture(kind: .note, recipient: .work, body: "Buy milk")

    @Test func sendsNoteAndForgetsItOnceAccepted() throws {
        let outbox = outbox()
        try outbox.add(note)
        let upload = try #require(uploader.uploads.first)
        #expect(upload.request.url?.absoluteString == "https://home.test/api/external/mail/send")
        #expect(upload.request.value(forHTTPHeaderField: "Authorization") == "Bearer secret")
        #expect(upload.form.contains("name=\"body\"\r\n\r\nBuy milk\r\n"))
        #expect(upload.form.contains("name=\"recipient\"\r\n\r\nwork\r\n"))
        #expect(stored == 1)
        uploader.answer(202)
        #expect(outbox.captures.isEmpty && outbox.notice?.kind == .sent && stored == 0)
    }

    @Test func retriesServerErrorsWithGrowingDelay() throws {
        let outbox = outbox()
        try outbox.add(note)
        uploader.answer(503, "mail service temporarily unavailable")
        uploader.answer(503)
        #expect(uploader.uploads.map(\.delay) == [0, 30, 60])
        #expect(outbox.captures.first?.blocked == false)
        #expect(Outbox.delay(failures: 50) == 3600)
    }

    @Test(arguments: [200, 302, 400, 401, 413]) func keepsRefusedCaptureUntilRetried(status: Int) throws {
        let outbox = outbox()
        try outbox.add(note)
        uploader.answer(status)
        #expect(outbox.captures.first?.blocked == true && uploader.uploads.count == 1)
        outbox.retry(note.id)
        #expect(uploader.uploads.count == 2 && outbox.captures.first?.blocked == false)
    }

    @Test func saysImmediatelyThatThereIsNoInternet() throws {
        let outbox = outbox(online: false)
        try outbox.add(note)
        #expect(outbox.notice?.kind == .waiting)
        #expect(outbox.captures.count == 1 && uploader.uploads.count == 1)
    }

    @Test func remembersSentCapturesAcrossRelaunch() throws {
        let first = outbox()
        try first.add(note, files: [Mail.File(name: "a.jpg", data: Data("pixels".utf8))])
        #expect(first.sent.isEmpty)
        uploader.answer(202)
        try first.add(Capture(kind: .note, recipient: .private, body: "Second"))
        uploader.answer(202)
        let relaunched = outbox()
        #expect(relaunched.sent.map(\.text) == ["Second", "Buy milk"])
        #expect(relaunched.sent.last?.recipient == .work && relaunched.sent.last?.fileCount == 1)
        #expect(stored == 0)
        relaunched.removeSent(note.id)
        #expect(outbox().sent.map(\.text) == ["Second"])
        relaunched.clearSent()
        #expect(outbox().sent.isEmpty)
    }

    @Test func recentMixesQueuedAndSentNewestFirst() throws {
        let outbox = outbox()
        for text in ["1", "2", "3"] {
            try outbox.add(Capture(kind: .note, recipient: .private, body: text))
            uploader.answer(202)
        }
        try outbox.add(Capture(kind: .note, recipient: .private, body: "4"))
        #expect(outbox.recent(5).map(\.text) == ["4", "3", "2", "1"])
        #expect(outbox.recent(2).map(\.text) == ["4", "3"])
        guard case .queued = outbox.recent(1)[0] else { Issue.record("4 is still queued"); return }
    }

    @Test func thumbnailsLiveAsLongAsTheirMessage() throws {
        let outbox = outbox()
        let photo = Mail.File(name: "a.jpg", data: Data("pixels".utf8), thumbnail: Data("small".utf8))
        let exists = { (id: UUID) in FileManager.default.fileExists(atPath: outbox.thumbnail(id, "a.jpg").path) }
        let ids = (0..<3).map { _ in UUID() }
        for id in ids {
            try outbox.add(Capture(id: id, kind: .photo, recipient: .private, body: "Photo"), files: [photo])
            #expect(!uploader.uploads.last!.form.contains("small"))
            if id != ids[2] { uploader.answer(202) }
        }
        #expect(ids.allSatisfy(exists))
        #expect(outbox.sent.first?.thumbnails == ["a.jpg"])
        outbox.delete(ids[2])
        outbox.removeSent(ids[1])
        #expect(ids.map(exists) == [true, false, false])
        outbox.clearSent()
        #expect(!exists(ids[0]))
    }

    @Test func readsHistoryFromBeforeThumbnails() throws {
        let old = """
        [{"id":"\(UUID().uuidString)","kind":"photo","recipient":"work","text":"Old","fileCount":2,"sent":0}]
        """
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try Data(old.utf8).write(to: directory.appendingPathExtension("sent.json"))
        #expect(outbox().sent.first?.text == "Old")
    }

    @Test func limitsSentList() throws {
        let outbox = outbox()
        for index in 0...Outbox.sentLimit {
            try outbox.add(Capture(kind: .note, recipient: .private, body: "\(index)"))
            uploader.answer(202)
        }
        #expect(outbox.sent.count == Outbox.sentLimit && outbox.sent.last?.text == "1")
    }

    @Test func announcesFirstFailureButNotEveryRetry() throws {
        let outbox = outbox()
        try outbox.add(note)
        uploader.answer(503)
        let first = try #require(outbox.notice)
        #expect(first.kind == .waiting)
        uploader.answer(503)
        #expect(outbox.notice == first)
        uploader.answer(401)
        #expect(outbox.notice?.kind == .failed)
        #expect(outbox.notice?.message == "The server rejected the API token.")
    }

    @Test(.timeLimit(.minutes(2)), arguments: [false, true]) func announcesUnreachableServer(started: Bool) async throws {
        let outbox = outbox()
        try outbox.add(note)
        uploader.held[uploader.uploads[0].id] = started
        // Wait for the check itself; how long that takes depends on the machine.
        while uploader.checks == 0 { try await Task.sleep(for: .milliseconds(5)) }
        try await Task.sleep(for: .milliseconds(50))
        #expect(outbox.notice?.kind == (started ? nil : .waiting))
    }

    @Test func ignoresAnswerForReplacedUpload() throws {
        let outbox = outbox()
        try outbox.add(note)
        let old = uploader.uploads[0].id
        outbox.retry(note.id)
        uploader.onFinish?(old, .failed("cancelled"))
        #expect(outbox.captures.first?.lastError == nil && uploader.uploads.count == 2)
    }

    @Test func waitsForSettingsAndSurvivesRelaunch() async throws {
        try outbox(configured: false).add(note, files: [Mail.File(name: "a.jpg", data: Data("pixels".utf8))])
        #expect(uploader.uploads.isEmpty)
        let relaunched = outbox()
        #expect(relaunched.captures.map(\.body) == ["Buy milk"])
        await relaunched.resume()
        #expect(uploader.uploads.count == 1)
        #expect(uploader.uploads[0].form.contains("filename=\"a.jpg\""))
        #expect(uploader.uploads[0].form.contains("pixels"))
    }

    @Test func resumeLeavesRunningUploadAlone() async throws {
        let outbox = outbox()
        try outbox.add(note)
        await outbox.resume()
        #expect(uploader.uploads.count == 1)
        // A delayed retry is pulled forward, unless its bytes are already moving.
        uploader.answer(503)
        await outbox.resume()
        #expect(uploader.uploads.map(\.delay) == [0, 30, 0])
        uploader.held[uploader.uploads.last!.id] = true
        await outbox.resume()
        #expect(uploader.uploads.count == 3)
    }

    @Test func resumeRestartsUploadStuckOnUnreachableServer() async throws {
        var stuck = note
        try outbox().add(stuck)
        stuck.attempt = 1
        stuck.submitted = true
        stuck.submittedAt = Date(timeIntervalSinceNow: -60)
        try JSONEncoder().encode(stuck).write(to: directory.appending(path: "\(note.id)/capture.json"))
        uploader.held[stuck.uploadID] = true
        await outbox().resume()
        #expect(uploader.uploads.count == 1)
        uploader.held[stuck.uploadID] = false
        let relaunched = outbox()
        await relaunched.resume()
        #expect(uploader.uploads.count == 2 && uploader.cancelled == [stuck.uploadID])
        #expect(relaunched.captures.first?.attempt == 2)
    }

    @Test func resumeAcceptsLateAnswerInsteadOfResending() async throws {
        try outbox().add(note)
        uploader.held = [:]
        let relaunched = Outbox(directory: directory, uploader: uploader,
                                server: { Server(baseURL: "https://home.test", token: "secret") },
                                transcribe: { _ in nil }, answerGrace: .seconds(2))
        let resume = Task { await relaunched.resume() }
        try await Task.sleep(for: .milliseconds(50))
        uploader.answer(202)
        await resume.value
        #expect(relaunched.captures.isEmpty && uploader.uploads.count == 1)
    }

    @Test(arguments: ["Call the plumber", nil]) func sendsRecordingWithOrWithoutTranscript(text: String?) async throws {
        let recording = URL.temporaryDirectory.appending(path: "\(UUID().uuidString).m4a")
        try Data("audio".utf8).write(to: recording)
        let outbox = outbox(transcript: text)
        try outbox.addRecording(recording, recipient: .private, created: Date())
        #expect(!FileManager.default.fileExists(atPath: recording.path))
        while uploader.uploads.isEmpty { await Task.yield() }
        let form = uploader.uploads[0].form
        #expect(form.contains("audio") && form.contains(".m4a\""))
        #expect(form.contains(text.map { "Voice memo: \($0)" } ?? "Voice memo "))
    }
}

struct MailTests {
    @Test func wrapsLongLinesAtSpaces() {
        let text = Array(repeating: "één woord", count: 400).joined(separator: " ")
        let wrapped = Mail.wrap(text)
        #expect(wrapped.split(separator: "\n").allSatisfy { $0.utf8.count <= 900 })
        #expect(wrapped.replacingOccurrences(of: "\n", with: " ") == text)
        #expect(Mail.wrap("short\n\nlines") == "short\n\nlines")
        #expect(Mail.wrap(String(repeating: "x", count: 2000)).split(separator: "\n").map(\.count) == [900, 900, 200])
    }

    @Test func splitsLargeSelections() {
        let files = (0..<5).map { Mail.File(name: "\($0)", data: Data(count: 4)) }
        #expect(Mail.batches(files, limit: 10).map(\.count) == [2, 2, 1])
        #expect(Mail.batches([], limit: 10).isEmpty)
    }

    @Test func keepsEncodedMailsBelow20MB() {
        let files = [4_585_813, 1_773_779, 2_807_752, 2_292_276, 1_962_924, 9_000_000, 9_000_000]
            .enumerated().map { Mail.File(name: "\($0.offset).jpg", data: Data(count: $0.element)) }
        let batches = Mail.batches(files)
        #expect(batches.map(\.count) == [5, 1, 1])
        #expect(batches.flatMap { $0 }.map(\.name) == files.map(\.name))
        for batch in batches {
            let encoded = batch.reduce(0) { $0 + $1.data.base64EncodedData(options: [.lineLength76Characters]).count }
            #expect(encoded < 20_000_000)
        }
    }
}

struct ServerTests {
    @Test func acceptsOnlySafeURLs() {
        #expect(Server(baseURL: " https://home.test/ ", token: "t")?.base.absoluteString == "https://home.test")
        #expect(Server(baseURL: "http://localhost:3000", token: "t") != nil)
        for url in ["http://home.test", "home.test", "", "ftp://home.test"] {
            #expect(Server(baseURL: url, token: "t") == nil)
        }
        #expect(Server(baseURL: "https://home.test", token: "") == nil)
    }
}
