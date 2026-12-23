import Foundation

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

extension Capture {
    /// The form fields of this capture's mail.
    var fields: [(String, String)] {
        let fields = [("body", Mail.wrap(body)), ("recipient", recipient.rawValue)]
        return subject.map { fields + [("subject", $0)] } ?? fields
    }

    /// Apps often give the same text twice, as the title and as the content.
    static func join(_ parts: [String]) -> String {
        var result: [String] = []
        for part in parts.map({ $0.trimmingCharacters(in: .whitespacesAndNewlines) }) where !part.isEmpty {
            if result.contains(where: { $0.contains(part) }) { continue }
            result.removeAll { part.contains($0) }
            result.append(part)
        }
        return result.joined(separator: "\n")
    }

    /// Photos with an optional caption, as one or more mails.
    static func photos(_ files: [Mail.File], caption: String, recipient: Recipient,
                       now: Date = Date()) -> [(capture: Capture, files: [Mail.File])] {
        let batches = Mail.batches(files)
        let title = "Photo \(now.mailText)"
        return batches.enumerated().map { index, batch in
            let part = batches.count > 1 ? " (\(index + 1)/\(batches.count))" : ""
            // Without a subject home uses the caption's first line.
            let subject = caption.isEmpty || !part.isEmpty ? title + part : nil
            // A moment apart, because the parts are sorted by this date later on.
            return (Capture(kind: .photo, created: now + Double(index) / 1000, recipient: recipient, subject: subject,
                            body: caption.isEmpty ? title : caption), batch)
        }
    }
}

/// The outcome of a send, for the UI to show briefly.
struct Notice: Identifiable, Equatable {
    enum Kind { case sent, waiting, failed }

    let id = UUID()
    let kind: Kind
    let message: String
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
