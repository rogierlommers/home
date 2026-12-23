import Foundation

/// Captures the share extension leaves for the app, in the folder they have in common.
struct Inbox: Sendable {
    enum State: String, Codable, Sendable { case sending, queued, sent }

    struct Parcel: Codable, Sendable {
        var capture: Capture
        var state: State
        var updated: Date
    }

    static var shared: Inbox? { AppGroup.folder.map { Inbox(directory: $0.appending(path: "Inbox")) } }

    /// Longer than one upload may take. After that the extension must have been stopped.
    static let stale: TimeInterval = 150

    let directory: URL

    func put(_ capture: Capture, files: [Mail.File]) throws {
        var capture = capture
        capture.files = files.map(\.name)
        capture.thumbnails = files.thumbnailNames
        let folder = folder(capture.id)
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            for file in files { try file.data.write(to: folder.appending(path: file.name)) }
            try files.writeThumbnails(to: folder.appending(path: "thumbnails"))
            // Last, because only a folder with this file counts.
            try write(Parcel(capture: capture, state: .sending, updated: Date()))
        } catch {
            remove(capture.id)
            throw error
        }
    }

    func mark(_ id: UUID, _ state: State, at date: Date = Date()) {
        guard var parcel = parcel(folder(id)) else { return }
        parcel.state = state
        parcel.updated = date
        try? write(parcel)
        guard state == .sent else { return }
        for name in parcel.capture.files { try? FileManager.default.removeItem(at: folder(id).appending(path: name)) }
    }

    /// Everything the extension is done with, oldest first.
    func ready(now: Date = Date()) -> [Parcel] {
        let folders = (try? FileManager.default.contentsOfDirectory(at: directory, includingPropertiesForKeys: nil)) ?? []
        return folders.compactMap(parcel)
            .filter { $0.state != .sending || now.timeIntervalSince($0.updated) > Self.stale }
            .sorted { $0.capture.created < $1.capture.created }
    }

    /// Of a sent capture only the thumbnails are left.
    func files(of parcel: Parcel) throws -> [Mail.File] {
        let folder = folder(parcel.capture.id)
        return try parcel.capture.files.map { name in
            Mail.File(name: name,
                      data: parcel.state == .sent ? Data() : try Data(contentsOf: folder.appending(path: name)),
                      thumbnail: try? Data(contentsOf: folder.appending(path: "thumbnails/\(name)")))
        }
    }

    func remove(_ id: UUID) { try? FileManager.default.removeItem(at: folder(id)) }

    private func folder(_ id: UUID) -> URL { directory.appending(path: id.uuidString) }

    private func parcel(_ folder: URL) -> Parcel? {
        (try? Data(contentsOf: folder.appending(path: "parcel.json")))
            .flatMap { try? JSONDecoder().decode(Parcel.self, from: $0) }
    }

    private func write(_ parcel: Parcel) throws {
        try JSONEncoder().encode(parcel)
            .write(to: folder(parcel.capture.id).appending(path: "parcel.json"), options: .atomic)
    }
}
