import SwiftUI

/// Starts recording as soon as it appears; stopping sends.
struct VoiceView: View {
    let recorder: Recorder
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var confirmDiscard = false

    var body: some View {
        VStack(spacing: 28) {
            switch recorder.state {
            case .denied:
                ContentUnavailableView {
                    Label("No microphone access", systemImage: "mic.slash")
                } description: {
                    Text("Allow the microphone for Home Capture to record voice memos.")
                } actions: {
                    Button("Open iPhone Settings") { openURL(URL(string: UIApplication.openSettingsURLString)!) }
                }
            case .failed(let message):
                ContentUnavailableView("Memo not saved", systemImage: "exclamationmark.triangle",
                                       description: Text(message))
                Button("Close") { recorder.discard(); dismiss() }
            case .idle, .starting, .recording, .queued:
                recording
            }
        }
        .padding()
        .padding(.top, 16)
        .presentationDetents([.medium, .large])
        .interactiveDismissDisabled(recorder.state == .recording)
        .task { await recorder.start(recipient: Settings.shared.recipient) }
        .onChange(of: recorder.state) { if recorder.state == .queued { dismiss() } }
        .onDisappear { recorder.discard() }
    }

    private var recording: some View {
        VStack(spacing: 24) {
            TimelineView(.animation(minimumInterval: 0.05, paused: recorder.state != .recording)) { context in
                VStack(spacing: 24) {
                    let elapsed = recorder.state == .recording ? context.date.timeIntervalSince(recorder.started) : 0
                    Text(Duration.seconds(max(0, elapsed)), format: .time(pattern: .minuteSecond))
                        .font(.system(size: 56, weight: .light)).monospacedDigit()
                        .accessibilityLabel("Recording time")
                    Capsule().fill(.tint)
                        .frame(width: 24 + 200 * (reduceMotion ? 0 : recorder.level), height: 6)
                        .accessibilityHidden(true)
                }
            }
            LiveTextView(live: recorder.live)
            Button { recorder.stop() } label: {
                Label("Stop and send", systemImage: "stop.fill").padding(.horizontal, 12).padding(.vertical, 6)
            }
            .buttonStyle(.glassProminent)
            .disabled(recorder.state != .recording)
            Button(recorder.state == .recording ? "Discard" : "Cancel", role: .destructive) {
                if recorder.state == .recording { confirmDiscard = true } else { recorder.discard(); dismiss() }
            }
                .confirmationDialog("Discard this recording?", isPresented: $confirmDiscard, titleVisibility: .visible) {
                    Button("Discard", role: .destructive) { recorder.discard(); dismiss() }
                }
        }
    }
}

/// What is being said, with the part that may still change in grey. Follows the last line.
private struct LiveTextView: View {
    let live: LiveTranscript
    @State private var position = ScrollPosition(edge: .bottom)

    var body: some View {
        if live.isListening || !live.text.isEmpty {
            ScrollView {
                Group {
                    if live.text.isEmpty {
                        Text("Listening").foregroundStyle(.secondary)
                    } else {
                        Text("\(Text(live.text.settled))\(Text(live.text.provisional).foregroundStyle(.secondary))")
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .scrollPosition($position)
            .onChange(of: live.text) { position.scrollTo(edge: .bottom) }
            .scrollBounceBehavior(.basedOnSize)
            .frame(maxHeight: .infinity)
        }
    }
}
