import SwiftUI

/// Shows each send result for a moment. It never blocks typing the next note.
struct NoticeView: View {
    let notice: Notice?
    @State private var shown: Notice?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        ZStack {
            if let shown {
                VStack(spacing: 8) {
                    Image(systemName: shown.kind.icon).font(.system(size: 44, weight: .semibold))
                    Text(shown.kind.title).font(.title3.bold())
                    Text(shown.message).font(.subheadline).multilineTextAlignment(.center)
                }
                .foregroundStyle(.white)
                .padding(24)
                .frame(maxWidth: 300)
                .background(shown.kind.color, in: .rect(cornerRadius: 24))
                .shadow(radius: 12, y: 4)
                .transition(reduceMotion ? .opacity : .scale(scale: 0.9).combined(with: .opacity))
                .accessibilityElement(children: .combine)
            }
        }
        .animation(.easeOut(duration: 0.15), value: shown)
        .allowsHitTesting(false)
        .sensoryFeedback(trigger: shown) { _, new in
            switch new?.kind {
            case .sent: .success
            case .waiting: .warning
            case .failed: .error
            case nil: nil
            }
        }
        .task(id: notice?.id) {
            guard let notice else { return }
            shown = notice
            AccessibilityNotification.Announcement("\(notice.kind.title). \(notice.message)").post()
            // A newer notice cancels this one and takes its place.
            guard (try? await Task.sleep(for: notice.kind.duration)) != nil else { return }
            shown = nil
        }
    }
}

private extension Notice.Kind {
    var title: String {
        switch self {
        case .sent: "Sent"
        case .waiting: "Not sent yet"
        case .failed: "Not sent"
        }
    }

    var icon: String {
        switch self {
        case .sent: "checkmark.circle.fill"
        case .waiting: "clock.fill"
        case .failed: "exclamationmark.triangle.fill"
        }
    }

    /// Dark enough for white text in both light and dark mode.
    var color: Color {
        switch self {
        case .sent: Color(red: 0.10, green: 0.48, blue: 0.24)
        case .waiting: Color(red: 0.62, green: 0.34, blue: 0.0)
        case .failed: Color(red: 0.70, green: 0.15, blue: 0.12)
        }
    }

}

extension Notice.Kind {
    /// Problems take longer to read than "Sent".
    var duration: Duration { self == .sent ? .seconds(1) : .seconds(4) }
}
