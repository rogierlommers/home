import SwiftUI

/// The latest messages under the text field. Scrolls only when the screen is too small.
struct RecentView: View {
    let messages: [Message]
    let open: (Message) -> Void
    @State private var height: CGFloat = 0

    var body: some View {
        if !messages.isEmpty {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    Text("Recent").font(.footnote.weight(.semibold)).foregroundStyle(.secondary)
                        .padding(.bottom, 4)
                        .accessibilityAddTraits(.isHeader)
                    ForEach(messages) { message in
                        Button { open(message) } label: { row(message) }.buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 8)
                .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height = $0 }
            }
            .scrollBounceBehavior(.basedOnSize)
            .frame(maxHeight: height)
            .overlay(alignment: .top) { Divider() }
            .animation(.default, value: messages.map(\.id))
        }
    }

    private func row(_ message: Message) -> some View {
        let state = state(message)
        return HStack(spacing: 10) {
            Image(systemName: state.icon).foregroundStyle(state.color).frame(width: 20)
                .accessibilityLabel(state.label)
            Text(message.text.split(whereSeparator: \.isNewline).first.map(String.init) ?? "")
                .lineLimit(1)
            Spacer(minLength: 8)
            ThumbnailStrip(id: message.id, names: message.thumbnails, size: 24, limit: 3)
            Text(message.date, format: Calendar.current.isDateInToday(message.date)
                ? .dateTime.hour().minute() : .dateTime.day().month())
                .font(.footnote).monospacedDigit().foregroundStyle(.secondary)
        }
        .font(.subheadline)
        .padding(.vertical, 7)
        .contentShape(.rect)
    }

    private func state(_ message: Message) -> (icon: String, color: Color, label: String) {
        switch message {
        case .sent: ("checkmark.circle.fill", .green, "Sent")
        case .queued(let capture) where capture.blocked: ("exclamationmark.triangle.fill", .red, "Not sent")
        case .queued: ("clock.fill", .orange, "Queued")
        }
    }
}
