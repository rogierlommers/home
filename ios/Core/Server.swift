import Foundation

/// The two calls the app makes to home's token-authenticated `/api/external` API.
struct Server: Sendable {
    let base: URL
    let token: String

    /// Returns nil unless there is a token and an HTTPS URL. Plain HTTP would expose
    /// the token, so it is only accepted for this machine (the simulator).
    init?(baseURL: String, token: String) {
        var text = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        while text.hasSuffix("/") { text.removeLast() }
        guard !token.isEmpty, let url = URL(string: text), let host = url.host(), !host.isEmpty,
              url.scheme == "https"
                || (url.scheme == "http" && ["localhost", "127.0.0.1"].contains(host))
        else { return nil }
        base = url
        self.token = token
    }

    func mailRequest(boundary: String) -> URLRequest {
        var request = request("api/external/mail/send")
        request.httpMethod = "POST"
        request.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        return request
    }

    /// Checks URL and token with a read-only call, so testing never sends an email.
    func check() async throws {
        var request = request("api/external/bookmarks")
        request.timeoutInterval = 15
        let (_, response) = try await URLSession.shared.data(for: request)
        let http = response as? HTTPURLResponse
        guard let http, http.statusCode == 200, http.mimeType == "application/json" else {
            throw CheckFailure(message: Self.explain(status: http?.statusCode ?? 0, body: ""))
        }
    }

    struct CheckFailure: LocalizedError {
        let message: String
        var errorDescription: String? { message }
    }

    private func request(_ path: String) -> URLRequest {
        var request = URLRequest(url: base.appending(path: path))
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        return request
    }

    static func explain(status: Int, body: String) -> String {
        switch status {
        case 401: return "The server rejected the API token."
        case 413: return "The server says this is too large."
        // A login page answers 200 after a redirect, so only 202 counts as accepted.
        case 200..<400, 404, 405:
            return "Unexpected answer (\(status)). Check the URL, and that your ingress lets /api/external through without a login page."
        default:
            let detail = body.trimmingCharacters(in: .whitespacesAndNewlines).prefix(200)
            return detail.isEmpty || detail.hasPrefix("<") ? "The server answered \(status)." : "\(status): \(detail)"
        }
    }
}
