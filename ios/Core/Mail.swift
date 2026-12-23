import Foundation

/// Builds the multipart form that home's mail endpoint expects.
enum Mail {
    struct File: Sendable {
        let name: String
        let data: Data
        /// Small JPEG for the lists in the app; never mailed.
        var thumbnail: Data?
    }

    static func form(boundary: String, fields: [(String, String)], files: [File]) -> Data {
        var form = Data()
        func add(_ text: String) { form.append(Data(text.utf8)) }
        for (name, value) in fields {
            add("--\(boundary)\r\nContent-Disposition: form-data; name=\"\(name)\"\r\n\r\n\(value)\r\n")
        }
        for file in files {
            add("--\(boundary)\r\nContent-Disposition: form-data; name=\"attachments\"; filename=\"\(file.name)\"\r\n")
            add("Content-Type: application/octet-stream\r\n\r\n")
            form.append(file.data)
            add("\r\n")
        }
        add("--\(boundary)--\r\n")
        return form
    }

    /// Mail lines may not exceed 998 bytes and home sends bodies unencoded, so long
    /// paragraphs (transcripts, mostly) are broken at a space.
    static func wrap(_ text: String, limit: Int = 900) -> String {
        text.split(separator: "\n", omittingEmptySubsequences: false).map { line -> String in
            guard line.utf8.count > limit else { return String(line) }
            var lines: [String] = [], current = "", size = 0
            var lastSpace: Int?
            for character in line {
                let bytes = character.utf8.count
                if size + bytes > limit, !current.isEmpty {
                    if let space = lastSpace {
                        lines.append(String(current.prefix(space)))
                        current = String(current.dropFirst(space + 1))
                    } else {
                        lines.append(current)
                        current = ""
                    }
                    size = current.utf8.count
                    lastSpace = nil
                }
                current.append(character)
                size += bytes
                if character == " " { lastSpace = current.count - 1 }
            }
            lines.append(current)
            return lines.joined(separator: "\n")
        }.joined(separator: "\n")
    }

    /// Splits files over several mails. Mail encoding adds 37%, so the default keeps
    /// each mail below 20 MB; many providers refuse mails above about 25 MB, which
    /// the app would never hear about.
    static func batches(_ files: [File], limit: Int = 14_000_000) -> [[File]] {
        var batches: [[File]] = [], current: [File] = [], size = 0
        for file in files {
            if !current.isEmpty, size + file.data.count > limit {
                batches.append(current)
                current = []
                size = 0
            }
            current.append(file)
            size += file.data.count
        }
        if !current.isEmpty { batches.append(current) }
        return batches
    }
}

extension [Mail.File] {
    var thumbnailNames: [String]? {
        let names = filter { $0.thumbnail != nil }.map(\.name)
        return names.isEmpty ? nil : names
    }

    func writeThumbnails(to folder: URL) throws {
        guard thumbnailNames != nil else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        for file in self { try file.thumbnail?.write(to: folder.appending(path: file.name)) }
    }
}
