import SwiftUI

/// What is still on this phone and what home has accepted.
struct MessagesView: View {
    @State private var outbox = Outbox.shared
    @State private var connection = Connection.shared
    @Environment(\.dismiss) private var dismiss
    @State private var deleting: Capture?
    @State private var confirmClear = false
    @State private var path: [SentCapture]

    init(opened: SentCapture? = nil) {
        _path = State(initialValue: opened.map { [$0] } ?? [])
    }

    var body: some View {
        NavigationStack(path: $path) {
            // Refreshes so that "Sending" can turn into "waiting".
            TimelineView(.periodic(from: .now, by: 5)) { _ in list }
                .overlay {
                    if outbox.captures.isEmpty && outbox.sent.isEmpty {
                        ContentUnavailableView("No messages yet", systemImage: "tray",
                                               description: Text("Notes, photos and voice memos you send appear here."))
                    }
                }
                .navigationTitle("Messages")
                .navigationBarTitleDisplayMode(.inline)
                .navigationDestination(for: SentCapture.self) { SentDetailView(capture: $0) }
                .toolbar {
                    ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
                }
                .confirmationDialog("Delete without sending?",
                                    isPresented: .init(get: { deleting != nil }, set: { if !$0 { deleting = nil } }),
                                    titleVisibility: .visible, presenting: deleting) { capture in
                    Button("Delete", role: .destructive) { outbox.delete(capture.id) }
                }
        }
    }

    private var list: some View {
        List {
            if !outbox.captures.isEmpty {
                Section {
                    ForEach(outbox.captures) { queuedRow($0) }
                } header: {
                    HStack {
                        Text("Queued")
                        Spacer()
                        Button("Retry now", action: retryAll).font(.subheadline).disabled(!connection.online)
                    }
                } footer: {
                    if !connection.online {
                        Label("No internet connection. These are sent automatically once there is.", systemImage: "wifi.slash")
                    }
                }
            }
            if !outbox.sent.isEmpty {
                Section {
                    ForEach(outbox.sent) { sentRow($0) }
                } header: {
                    HStack {
                        Text("Sent")
                        Spacer()
                        Button("Clear") { confirmClear = true }.font(.subheadline)
                            .confirmationDialog("Clear the Sent list? The mails themselves are not affected.",
                                                isPresented: $confirmClear, titleVisibility: .visible) {
                                Button("Clear list", role: .destructive) { outbox.clearSent() }
                            }
                    }
                }
            }
        }
    }

    private func queuedRow(_ capture: Capture) -> some View {
        row(.queued(capture), capture.kind, status(capture), capture.blocked ? .red : .secondary)
            .swipeActions {
                Button("Delete", systemImage: "trash") { deleting = capture }.tint(.red)
                if capture.lastError != nil {
                    Button("Retry", systemImage: "arrow.clockwise") { outbox.retry(capture.id) }
                }
            }
    }

    private func sentRow(_ capture: SentCapture) -> some View {
        NavigationLink(value: capture) {
            row(.sent(capture), capture.kind,
                "\(capture.recipient.label), \(capture.sent.formatted(.relative(presentation: .named)))", .secondary)
        }
        .swipeActions {
            Button("Remove", systemImage: "trash", role: .destructive) { outbox.removeSent(capture.id) }
        }
    }

    private func row(_ message: Message, _ kind: Capture.Kind, _ detail: String, _ color: Color) -> some View {
        Label {
            VStack(alignment: .leading, spacing: 4) {
                Text(message.text).lineLimit(2)
                Text(detail).font(.footnote).foregroundStyle(color)
                ThumbnailStrip(id: message.id, names: message.thumbnails, size: 48, limit: 4)
                    .padding(.top, 4)
            }
        } icon: {
            Image(systemName: kind.icon)
        }
    }

    private func retryAll() {
        for capture in outbox.captures where capture.blocked { outbox.retry(capture.id) }
        Task { await outbox.resume() }
    }

    private func status(_ capture: Capture) -> String {
        if capture.blocked { return capture.lastError ?? "Not sent" }
        if Settings.shared.server == nil { return "Waiting for the server settings" }
        if capture.needsTranscript { return "Transcribing" }
        if !connection.online { return "Waiting for an internet connection" }
        if let error = capture.lastError { return "Will retry. \(error)" }
        return capture.isWaiting ? "Waiting for your home app to be reachable" : "Sending"
    }
}

private struct SentDetailView: View {
    let capture: SentCapture

    var body: some View {
        List {
            Section { Text(capture.text).textSelection(.enabled) }
            if let names = capture.thumbnails {
                Section {
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 96), spacing: 8)], spacing: 8) {
                        ForEach(names, id: \.self) { name in
                            Thumbnail(url: Outbox.shared.thumbnail(capture.id, name))
                                .aspectRatio(1, contentMode: .fit)
                                .clipShape(.rect(cornerRadius: 10))
                        }
                    }
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel("^[\(names.count) photo](inflect: true)")
                }
            }
            Section {
                LabeledContent("Sent", value: capture.sent.formatted(date: .abbreviated, time: .shortened))
                LabeledContent("To", value: capture.recipient.label)
                if capture.fileCount > 0 { LabeledContent("Attachments", value: capture.fileCount.formatted()) }
            }
        }
        .navigationTitle(capture.kind.title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            Button("Copy text", systemImage: "doc.on.doc") { UIPasteboard.general.string = capture.text }
        }
    }
}

private extension Capture.Kind {
    var icon: String {
        switch self {
        case .note: "note.text"
        case .photo: "photo"
        case .voice: "waveform"
        }
    }

    var title: String {
        switch self {
        case .note: "Note"
        case .photo: "Photo"
        case .voice: "Voice memo"
        }
    }
}
