import UIKit
import UniformTypeIdentifiers

/// What another app shared, as text and photos.
@MainActor
struct SharedItems {
    private(set) var text = ""
    private(set) var photos: [Photo] = []
    private(set) var failed = false

    /// One at a time: photos are large and extensions have little memory.
    init(_ items: [NSExtensionItem]) async {
        var parts: [String] = []
        for item in items {
            if let title = item.attributedContentText?.string { parts.append(title) }
            for provider in item.attachments ?? [] {
                if provider.hasItemConformingToTypeIdentifier(UTType.image.identifier) {
                    if let photo = await Self.photo(provider)?.onDisk { photos.append(photo) } else { failed = true }
                } else if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier) {
                    if let url = await Self.object(provider, URL.self) { parts.append(url.absoluteString) } else { failed = true }
                } else if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier) {
                    if let text = await Self.object(provider, String.self) { parts.append(text) } else { failed = true }
                }
            }
        }
        text = Capture.join(parts)
    }

    private static func photo(_ provider: NSItemProvider) async -> Photo? {
        let copy = URL.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: copy) }
        let copied = await withCheckedContinuation { done in
            // The file is gone once this callback returns.
            _ = provider.loadFileRepresentation(forTypeIdentifier: UTType.image.identifier) { file, _ in
                done.resume(returning: file.map { (try? FileManager.default.copyItem(at: $0, to: copy)) != nil } ?? false)
            }
        }
        if copied, let photo = await Photo.make(contentsOf: copy) { return photo }
        // Some apps, such as the screenshot editor, share an image that is not a file.
        guard let image = await image(provider), let data = image.jpegData(compressionQuality: 0.95) else { return nil }
        return await Photo.make(from: data)
    }

    private static func image(_ provider: NSItemProvider) async -> UIImage? {
        guard provider.canLoadObject(ofClass: UIImage.self) else { return nil }
        return await withCheckedContinuation { done in
            _ = provider.loadObject(ofClass: UIImage.self) { image, _ in done.resume(returning: image as? UIImage) }
        }
    }

    private static func object<T: _ObjectiveCBridgeable & Sendable>(_ provider: NSItemProvider, _ type: T.Type) async -> T?
    where T._ObjectiveCType: NSItemProviderReading {
        await withCheckedContinuation { done in
            _ = provider.loadObject(ofClass: type) { value, _ in done.resume(returning: value) }
        }
    }
}

private extension Photo {
    /// The same photo with its data read from disk when needed, instead of kept in memory.
    var onDisk: Photo {
        let file = URL.temporaryDirectory.appending(path: UUID().uuidString)
        // The mapping stays valid after the file is removed.
        defer { try? FileManager.default.removeItem(at: file) }
        guard (try? jpeg.write(to: file)) != nil,
              let mapped = try? Data(contentsOf: file, options: .alwaysMapped) else { return self }
        return Photo(jpeg: mapped, thumbnail: thumbnail)
    }
}
