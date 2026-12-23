import SwiftUI

/// A row of small previews, with a count for those that do not fit.
struct ThumbnailStrip: View {
    let id: UUID
    let names: [String]
    let size: CGFloat
    let limit: Int

    var body: some View {
        if !names.isEmpty {
            HStack(spacing: size / 8) {
                ForEach(names.prefix(limit), id: \.self) { name in
                    Thumbnail(url: Outbox.shared.thumbnail(id, name))
                        .frame(width: size, height: size)
                        .clipShape(.rect(cornerRadius: size / 6))
                }
                if names.count > limit {
                    Text("+\(names.count - limit)").font(.footnote).foregroundStyle(.secondary)
                }
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("^[\(names.count) photo](inflect: true)")
        }
    }
}

struct Thumbnail: View {
    let url: URL
    @State private var image: UIImage?

    var body: some View {
        Rectangle().fill(.fill.tertiary)
            .overlay { if let image { Image(uiImage: image).resizable().scaledToFill() } }
            .clipped()
            .task(id: url) { image = UIImage(contentsOfFile: url.path) }
    }
}
