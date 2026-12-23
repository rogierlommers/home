import Foundation

/// Sends captures from the share extension, which iOS may stop at any moment. So each one
/// is stored first, and whatever was not accepted is left for the app.
struct Courier: Sendable {
    typealias Upload = @Sendable (URLRequest, Data) async throws -> (status: Int, body: String)

    let inbox: Inbox
    let server: Server
    var upload: Upload = Self.upload

    /// Throws only when a capture could not be stored; nothing was sent then.
    func send(_ mails: [(capture: Capture, files: [Mail.File])]) async throws -> Notice {
        do {
            for mail in mails { try inbox.put(mail.capture, files: mail.files) }
        } catch {
            for mail in mails { inbox.remove(mail.capture.id) }
            throw error
        }
        for (index, mail) in mails.enumerated() {
            let rest = mails[index...].map(\.capture.id)
            // Keeps the app from taking over what is still waiting for its turn here.
            for id in rest { inbox.mark(id, .sending) }
            if let problem = await problem(sending: mail.capture, mail.files) {
                for id in rest { inbox.mark(id, .queued) }
                return Notice(kind: .waiting, message: "\(problem) Open Home Capture to send it.")
            }
            inbox.mark(mail.capture.id, .sent)
        }
        return Notice(kind: .sent, message: "Accepted by your home app")
    }

    /// Nil when home accepted it.
    private func problem(sending capture: Capture, _ files: [Mail.File]) async -> String? {
        let boundary = "home-\(UUID().uuidString)"
        let form = Mail.form(boundary: boundary, fields: capture.fields, files: files)
        do {
            let answer = try await upload(server.mailRequest(boundary: boundary), form)
            return answer.status == 202 ? nil : Server.explain(status: answer.status, body: answer.body)
        } catch {
            return error.localizedDescription
        }
    }

    private static func upload(_ request: URLRequest, _ form: Data) async throws -> (status: Int, body: String) {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = 30
        configuration.timeoutIntervalForResource = 120 // Must stay below Inbox.stale.
        let session = URLSession(configuration: configuration)
        defer { session.finishTasksAndInvalidate() }
        let (data, response) = try await session.upload(for: request, from: form)
        return ((response as? HTTPURLResponse)?.statusCode ?? 0, String(decoding: data.prefix(2000), as: UTF8.self))
    }
}
