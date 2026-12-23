import PhotosUI
import SwiftUI

/// The one screen: type and send, or attach photos, or switch to recording.
struct ComposerView: View {
    private enum Sheet: Identifiable {
        case voice, settings
        /// With a sent message to open directly, or nil for the list.
        case messages(SentCapture?)

        var id: String {
            switch self {
            case .voice: "voice"
            case .settings: "settings"
            case .messages: "messages"
            }
        }
    }

    @State private var settings = Settings.shared
    @State private var outbox = Outbox.shared
    @State private var router = CaptureRouter.shared
    @State private var recorder = Recorder()

    /// Survives the app being closed before sending.
    @AppStorage("draft") private var text = ""
    @State private var photos: [Photo] = []
    @State private var picked: [PhotosPickerItem] = []
    @State private var loading = 0
    @State private var sheet: Sheet?
    @State private var showCamera = false
    @State private var error: String?
    @FocusState private var typing: Bool

    private var note: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var canSend: Bool { loading == 0 && (!note.isEmpty || !photos.isEmpty) }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                TextEditor(text: $text)
                    .focused($typing)
                    .scrollContentBackground(.hidden)
                    .overlay(alignment: .topLeading) {
                        if text.isEmpty {
                            Text(photos.isEmpty ? "Type a note" : "Add a caption")
                                .foregroundStyle(.secondary)
                                .padding(.top, 8).padding(.leading, 5)
                                .allowsHitTesting(false)
                                .accessibilityHidden(true)
                        }
                    }
                    .accessibilityLabel("Note")
                    .padding(.horizontal)
                    .frame(minHeight: 72)
                RecentView(messages: outbox.recent(5)) { message in
                    if case .sent(let capture) = message { sheet = .messages(capture) } else { sheet = .messages(nil) }
                }
                .layoutPriority(1)
                if !photos.isEmpty || loading > 0 { photoStrip }
                actions
            }
            .navigationTitle("Home Capture")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { messagesButton }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Settings", systemImage: "gearshape") { sheet = .settings }
                }
            }
        }
        .sheet(item: $sheet, onDismiss: { typing = true }) { sheet in
            switch sheet {
            case .voice: VoiceView(recorder: recorder)
            case .settings: SettingsView()
            case .messages(let opened): MessagesView(opened: opened)
            }
        }
        .fullScreenCover(isPresented: $showCamera, onDismiss: { typing = true }) {
            CameraView { data in
                showCamera = false
                if let data { attach([{ data }]) }
            }
            .ignoresSafeArea()
        }
        .alert("Something went wrong", isPresented: .init(get: { error != nil }, set: { if !$0 { error = nil } })) {
        } message: { Text(error ?? "") }
        .overlay { NoticeView(notice: outbox.notice) }
        .onChange(of: picked) {
            guard !picked.isEmpty else { return }
            attach(picked.map { item in { try? await item.loadTransferable(type: Data.self) } })
            picked = []
        }
        .onChange(of: router.requested, initial: true) { open(router.requested) }
        .task {
            if settings.server == nil, sheet == nil { sheet = .settings } else if sheet == nil { typing = true }
        }
    }

    // MARK: Parts

    private var messagesButton: some View {
        Button { sheet = .messages(nil) } label: {
            if outbox.captures.isEmpty {
                Label("Messages, none queued", systemImage: "tray").labelStyle(.iconOnly)
            } else {
                // Not a Label: toolbars reduce those to their icon.
                HStack(spacing: 6) {
                    Image(systemName: outbox.captures.contains(where: \.blocked) ? "exclamationmark.triangle" : "tray.full")
                    Text("\(outbox.captures.count)").monospacedDigit()
                }
                .padding(.horizontal, 6)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Messages, \(outbox.captures.count) queued")
            }
        }
    }

    private var photoStrip: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 10) {
                ForEach(photos) { photo in
                    Image(uiImage: photo.thumbnail)
                        .resizable().scaledToFill()
                        .frame(width: 84, height: 84)
                        .clipShape(.rect(cornerRadius: 12))
                        .accessibilityLabel("Attached photo")
                        .overlay(alignment: .topTrailing) {
                            Button("Remove photo", systemImage: "xmark.circle.fill") {
                                photos.removeAll { $0.id == photo.id }
                            }
                            .labelStyle(.iconOnly)
                            .symbolRenderingMode(.palette)
                            .foregroundStyle(.white, .black.opacity(0.6))
                            .font(.title3)
                            .padding(4)
                        }
                }
                if loading > 0 { ProgressView().frame(width: 84, height: 84) }
            }
            .padding(.horizontal)
        }
        .scrollIndicators(.hidden)
        .padding(.vertical, 8)
    }

    private var actions: some View {
        HStack(spacing: 20) {
            if CameraView.isAvailable {
                Button("Take photo", systemImage: "camera") { showCamera = true }
            }
            PhotosPicker(selection: $picked, maxSelectionCount: 10, matching: .images) {
                Label("Choose photos", systemImage: "photo.on.rectangle")
            }
            Button("Record voice memo", systemImage: "mic") { sheet = .voice }
            Spacer()
            Picker("Send to", selection: $settings.recipient) {
                ForEach(Recipient.allCases) { Text($0.label).tag($0) }
            }
            .pickerStyle(.menu)
            .fixedSize()
            Button("Send", systemImage: "arrow.up", action: send)
                .buttonStyle(.glassProminent)
                .buttonBorderShape(.circle)
                .fontWeight(.semibold)
                .disabled(!canSend)
        }
        .labelStyle(.iconOnly)
        .font(.title3)
        .padding(.horizontal)
        .padding(.vertical, 10)
    }

    // MARK: Actions

    private func open(_ mode: CaptureMode?) {
        guard let mode else { return }
        router.requested = nil
        // A running recording wins from whatever else was asked for.
        guard recorder.state != .recording else { return }
        showCamera = false
        switch mode {
        case .note: sheet = nil; typing = true
        case .voice: sheet = .voice
        case .photo:
            sheet = nil
            if CameraView.isAvailable { showCamera = true } else { typing = true }
        }
    }

    /// One after the other, which keeps the order they were picked in.
    private func attach(_ loads: [() async -> Data?]) {
        loading += 1
        Task {
            for load in loads {
                if let data = await load(), let photo = await Photo.make(from: data) {
                    photos.append(photo)
                } else {
                    error = "A photo could not be read."
                }
            }
            loading -= 1
        }
    }

    private func send() {
        let now = Date()
        do {
            if photos.isEmpty {
                try outbox.add(Capture(kind: .note, recipient: settings.recipient, body: note))
            } else {
                let files = photos.enumerated().map {
                    Mail.File(name: "photo-\(now.fileText)-\($0.offset + 1).jpg", data: $0.element.jpeg,
                              thumbnail: $0.element.thumbnail.jpegData(compressionQuality: 0.7))
                }
                let batches = Mail.batches(files)
                let title = "Photo \(now.mailText)"
                for (index, batch) in batches.enumerated() {
                    let part = batches.count > 1 ? " (\(index + 1)/\(batches.count))" : ""
                    // Without a subject home uses the caption's first line.
                    let subject = note.isEmpty || !part.isEmpty ? title + part : nil
                    try outbox.add(Capture(kind: .photo, recipient: settings.recipient, subject: subject,
                                           body: note.isEmpty ? title : note), files: batch)
                    // Already stored, so a failure further on must not send these again.
                    photos.removeFirst(batch.count)
                }
            }
            text = ""
            if settings.server == nil { sheet = .settings }
        } catch {
            self.error = "This could not be saved: \(error.localizedDescription)"
        }
    }
}
