import ImageIO
import UIKit
import UniformTypeIdentifiers

struct Photo: Identifiable, Sendable {
    let id = UUID()
    let jpeg: Data
    let thumbnail: UIImage

    /// Any photo as an upright JPEG below home's 10 MiB per file. Redrawing it also
    /// drops metadata such as the location.
    static func make(from data: Data, limit: Int = 9 * 1024 * 1024) async -> Photo? {
        await Task.detached(priority: .userInitiated) { () -> Photo? in
            guard let source = CGImageSourceCreateWithData(data as CFData, nil),
                  let small = scaled(source, 360) else { return nil }
            for (size, quality) in [(4032, 0.85), (4032, 0.7), (3024, 0.7), (2048, 0.6)] {
                guard let image = scaled(source, size), let jpeg = encode(image, quality) else { return nil }
                if jpeg.count <= limit { return Photo(jpeg: jpeg, thumbnail: UIImage(cgImage: small)) }
            }
            return nil
        }.value
    }

    private static func scaled(_ source: CGImageSource, _ size: Int) -> CGImage? {
        CGImageSourceCreateThumbnailAtIndex(source, 0, [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: size,
        ] as CFDictionary)
    }

    private static func encode(_ image: CGImage, _ quality: Double) -> Data? {
        let data = NSMutableData()
        guard let target = CGImageDestinationCreateWithData(data, UTType.jpeg.identifier as CFString, 1, nil)
        else { return nil }
        CGImageDestinationAddImage(target, image, [kCGImageDestinationLossyCompressionQuality: quality] as CFDictionary)
        return CGImageDestinationFinalize(target) ? data as Data : nil
    }
}
