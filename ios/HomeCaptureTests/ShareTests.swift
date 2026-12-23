import Foundation
import Synchronization
import Testing
@testable import HomeCapture

@MainActor
private final class SilentUploader: Uploader {
    var onFinish: ((UploadID, UploadResult) -> Void)?
    var uploads: [UploadID] = []
    func upload(_ id: UploadID, request: URLRequest, file: URL, after delay: TimeInterval) { uploads.append(id) }
    func active() async -> [UploadID: Bool] { [:] }
    func cancel(_ id: UploadID) {}
}

@MainActor
struct ShareTests {
    private let inbox = Inbox(directory: URL.temporaryDirectory.appending(path: UUID().uuidString))
    private let uploader = SilentUploader()
    private let outboxFolder = URL.temporaryDirectory.appending(path: UUID().uuidString)
    private let server = Server(baseURL: "https://home.test", token: "secret")!
    private let photo = Mail.File(name: "a.jpg", data: Data("pixels".utf8), thumbnail: Data("small".utf8))
    private func note(_ text: String) -> (capture: Capture, files: [Mail.File]) {
        let created = Date(timeIntervalSince1970: Double(text) ?? 0)
        return (Capture(kind: .note, created: created, recipient: .work, body: text), [])
    }
    private func outbox() -> Outbox {
        Outbox(directory: outboxFolder, uploader: uploader, server: { [server] in server }, transcribe: { _ in nil })
    }

    @Test func sentShareOnlyJoinsTheHistory() async throws {
        let forms = Mutex<[String]>([])
        let courier = Courier(inbox: inbox, server: server) { request, form in
            #expect(request.value(forHTTPHeaderField: "Authorization") == "Bearer secret")
            forms.withLock { $0.append(String(decoding: form, as: UTF8.self)) }
            return (202, "")
        }
        let mails = Capture.photos([photo], caption: "Garden", recipient: .work)
        #expect(try await courier.send(mails).kind == .sent)
        #expect(forms.withLock { $0.count == 1 && $0[0].contains("pixels") && $0[0].contains("Garden") && !$0[0].contains("small") })
        let outbox = outbox()
        outbox.collect(inbox)
        outbox.collect(inbox)
        #expect(outbox.captures.isEmpty && uploader.uploads.isEmpty)
        #expect(outbox.sent.map(\.text) == ["Garden"] && outbox.sent.first?.recipient == .work)
        let thumbnail = outbox.thumbnail(mails[0].capture.id, "a.jpg")
        #expect(try Data(contentsOf: thumbnail) == Data("small".utf8))
        #expect(inbox.ready().isEmpty)
    }

    @Test(arguments: [0, 401, 503]) func unsentSharesGoToTheOutbox(status: Int) async throws {
        let count = Mutex(0)
        let courier = Courier(inbox: inbox, server: server) { _, _ in
            let number = count.withLock { $0 += 1; return $0 }
            if number == 1 { return (202, "") }
            if status == 0 { throw URLError(.notConnectedToInternet) }
            return (status, "")
        }
        let mails = [note("1"), (capture: note("2").capture, files: [photo]), note("3")]
        #expect(try await courier.send(mails).kind == .waiting)
        #expect(count.withLock { $0 } == 2)
        let outbox = outbox()
        outbox.collect(inbox)
        #expect(outbox.sent.map(\.text) == ["1"])
        #expect(outbox.captures.map(\.body) == ["2", "3"] && outbox.captures[0].files == ["a.jpg"])
        #expect(outbox.captures[0].thumbnails == ["a.jpg"])
        #expect(uploader.uploads.map(\.capture) == mails[1...].map(\.capture.id))
    }

    @Test func leavesRunningSharesAloneUntilTheyAreStale() throws {
        let running = note("Running").capture
        try inbox.put(running, files: [])
        #expect(inbox.ready().isEmpty)
        #expect(inbox.ready(now: Date() + Inbox.stale + 1).map(\.capture.id) == [running.id])
        inbox.mark(running.id, .sending, at: Date() - Inbox.stale - 1)
        let outbox = outbox()
        outbox.collect(inbox)
        #expect(outbox.captures.map(\.id) == [running.id])
    }

    @Test func movesSettingsToTheSharedStorageOnce() throws {
        let names = (0..<2).map { _ in UUID().uuidString }
        let old = try #require(UserDefaults(suiteName: names[0]))
        defer { for name in names { UserDefaults().removePersistentDomain(forName: name) } }
        old.set("https://mine.test", forKey: "baseURL")
        old.set("work", forKey: "recipient")
        let shared = AppGroup.defaults(movingFrom: old, to: names[1])
        #expect(shared.string(forKey: "baseURL") == "https://mine.test" && shared.string(forKey: "recipient") == "work")
        #expect(old.string(forKey: "baseURL") == nil)
        shared.set("https://new.test", forKey: "baseURL")
        #expect(AppGroup.defaults(movingFrom: old, to: names[1]).string(forKey: "baseURL") == "https://new.test")
    }

    @Test func joinsSharedTextWithoutRepeats() {
        #expect(Capture.join(["Title", "https://a.test"]) == "Title\nhttps://a.test")
        #expect(Capture.join(["Quote", " Quote ", ""]) == "Quote")
        #expect(Capture.join(["Start", "Start of a longer text"]) == "Start of a longer text")
    }

    @Test func splitsLargePhotoSetsWithNumberedSubjects() {
        let big = (1...3).map { Mail.File(name: "\($0).jpg", data: Data(count: 9_000_000)) }
        let mails = Capture.photos(big, caption: "Trip", recipient: .private)
        #expect(zip(mails, mails.dropFirst()).allSatisfy { $0.capture.created < $1.capture.created })
        #expect(mails.count == 3 && mails[1].capture.subject?.hasSuffix("(2/3)") == true)
        #expect(mails.allSatisfy { $0.capture.body == "Trip" })
        #expect(Capture.photos([photo], caption: "Trip", recipient: .private)[0].capture.subject == nil)
    }
}
