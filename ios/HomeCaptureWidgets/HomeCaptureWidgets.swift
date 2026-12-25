import AppIntents
import SwiftUI
import WidgetKit

@main
struct HomeCaptureWidgets: WidgetBundle {
    var body: some Widget {
        QuickCaptureWidget()
        NoteWidget()
        PhotoWidget()
        VoiceWidget()
        NoteControl()
        PhotoControl()
        VoiceControl()
    }
}

struct StaticEntry: TimelineEntry { let date = Date() }

struct StaticProvider: TimelineProvider {
    func placeholder(in context: Context) -> StaticEntry { StaticEntry() }
    func getSnapshot(in context: Context, completion: @escaping (StaticEntry) -> Void) { completion(StaticEntry()) }
    func getTimeline(in context: Context, completion: @escaping (Timeline<StaticEntry>) -> Void) {
        completion(Timeline(entries: [StaticEntry()], policy: .never))
    }
}

// MARK: Home Screen

struct QuickCaptureWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "quick-capture", provider: StaticProvider()) { _ in
            QuickCaptureView()
                .containerBackground(.background, for: .widget)
        }
        .configurationDisplayName("Quick Capture")
        .description("Note, photo or voice memo to your home app.")
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}

private struct QuickCaptureView: View {
    @Environment(\.widgetFamily) private var family

    var body: some View {
        if family == .systemSmall {
            VStack(spacing: 8) {
                note
                HStack(spacing: 8) {
                    photo
                    voice
                }
            }
        } else {
            HStack(spacing: 10) {
                note
                photo
                voice
            }
        }
    }

    private var note: some View { button("Note", "square.and.pencil", CaptureNoteIntent()) }
    private var photo: some View { button("Photo", "camera", CapturePhotoIntent(), titled: family != .systemSmall) }
    private var voice: some View { button("Voice", "mic", CaptureVoiceIntent(), titled: family != .systemSmall) }

    private func button(_ title: LocalizedStringKey, _ image: String, _ intent: some AppIntent,
                        titled: Bool = true) -> some View {
        Button(intent: intent) {
            VStack(spacing: family == .systemSmall ? 4 : 8) {
                Image(systemName: image).font(.title2)
                if titled { Text(title).font(.subheadline) }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(.fill.tertiary, in: .rect(cornerRadius: 16))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(title)
    }
}

// MARK: Lock Screen

@MainActor
private func lockScreen(_ kind: String, _ title: LocalizedStringResource, _ image: String,
                        _ intent: some AppIntent) -> some WidgetConfiguration {
    StaticConfiguration(kind: kind, provider: StaticProvider()) { _ in
        Button(intent: intent) {
            ZStack {
                AccessoryWidgetBackground()
                Image(systemName: image).font(.title2)
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text(title))
        .containerBackground(.clear, for: .widget)
    }
    .configurationDisplayName(title)
    .supportedFamilies([.accessoryCircular])
}

struct NoteWidget: Widget {
    var body: some WidgetConfiguration { lockScreen("note", "New Note", "square.and.pencil", CaptureNoteIntent()) }
}

struct PhotoWidget: Widget {
    var body: some WidgetConfiguration { lockScreen("photo", "Take Photo", "camera", CapturePhotoIntent()) }
}

struct VoiceWidget: Widget {
    var body: some WidgetConfiguration { lockScreen("voice", "Record Voice Memo", "mic", CaptureVoiceIntent()) }
}

// MARK: Control Center and Action button

struct NoteControl: ControlWidget {
    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: "control-note") {
            ControlWidgetButton(action: CaptureNoteIntent()) { Label("New Note", systemImage: "square.and.pencil") }
        }
        .displayName("New Note")
    }
}

struct PhotoControl: ControlWidget {
    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: "control-photo") {
            ControlWidgetButton(action: CapturePhotoIntent()) { Label("Take Photo", systemImage: "camera") }
        }
        .displayName("Take Photo")
    }
}

struct VoiceControl: ControlWidget {
    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: "control-voice") {
            ControlWidgetButton(action: CaptureVoiceIntent()) { Label("Record Voice Memo", systemImage: "mic") }
        }
        .displayName("Record Voice Memo")
    }
}
