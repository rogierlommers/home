import SwiftUI

/// Shows what is about to be mailed, with room for a caption.
struct ShareView: View {
    let items: [NSExtensionItem]
    let close: (_ sent: Bool) -> Void

    @State private var settings = Settings()
    @State private var text = ""
    @State private var photos: [Photo] = []
    @State private var recipient = Recipient.private
    @State private var loading = true
    @State private var sending = false
    @State private var notice: Notice?
    @State private var error: String?
    @FocusState private var typing: Bool

    private var note: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var canSend: Bool { !loading && !sending && notice == nil && !(note.isEmpty && photos.isEmpty) }

    var body: some View {
        NavigationStack {
            content
                .navigationTitle("Home Capture")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { close(false) }.disabled(sending || notice != nil)
                    }
                    if settings.server != nil {
                        ToolbarItem(placement: .confirmationAction) {
                            if sending {
                                ProgressView().accessibilityLabel("Sending")
                            } else {
                                Button("Send", systemImage: "arrow.up", action: send).disabled(!canSend)
                            }
                        }
                    }
                }
        }
        // By name: the general accent colour is that of the sharing app.
        .tint(Color("AccentColor"))
        .overlay { NoticeView(notice: notice) }
        // Swiping away would stop an upload halfway.
        .interactiveDismissDisabled(sending)
        .alert("Not saved", isPresented: .init(get: { error != nil }, set: { if !$0 { error = nil } })) {
            Button("OK") {}
        } message: { Text(error ?? "") }
        .task {
            recipient = settings.recipient
            guard settings.server != nil else { return }
            let shared = await SharedItems(items)
            text = shared.text
            photos = shared.photos
            loading = false
            if shared.failed { error = "Not everything could be read. Check what is shown before you send it." }
        }
    }

    @ViewBuilder private var content: some View {
        if settings.server == nil {
            ContentUnavailableView("Set up Home Capture first", systemImage: "gearshape",
                                   description: Text("Open the Home Capture app and enter the URL and API token of your home app."))
        } else {
            VStack(spacing: 0) {
                TextField(photos.isEmpty ? "Note" : "Add a caption", text: $text, axis: .vertical)
                    .focused($typing)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                    .padding()
                    .contentShape(.rect)
                    .onTapGesture { typing = true }
                    .disabled(loading || sending)
                if loading {
                    ProgressView().padding()
                } else if !photos.isEmpty {
                    thumbnails
                }
                Picker("Send to", selection: $recipient) {
                    ForEach(Recipient.allCases) { Text($0.label).tag($0) }
                }
                .pickerStyle(.segmented)
                .disabled(sending)
                .padding()
            }
        }
    }

    private var thumbnails: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 10) {
                ForEach(photos) { photo in
                    Image(uiImage: photo.thumbnail)
                        .resizable().scaledToFill()
                        .frame(width: 84, height: 84)
                        .clipShape(.rect(cornerRadius: 12))
                        .accessibilityLabel("Photo")
                }
            }
            .padding(.horizontal)
        }
        .scrollIndicators(.hidden)
        .fixedSize(horizontal: false, vertical: true)
    }

    private func send() {
        guard let server = settings.server, let inbox = Inbox.shared else {
            error = "The storage shared with the app is not available."
            return
        }
        typing = false
        sending = true
        let now = Date()
        let mails = photos.isEmpty
            ? [(capture: Capture(kind: .note, recipient: recipient, body: note), files: [Mail.File]())]
            : Capture.photos(photos.enumerated().map { $0.element.file(number: $0.offset + 1, now: now) },
                             caption: note, recipient: recipient, now: now)
        Task {
            do {
                let result = try await Courier(inbox: inbox, server: server).send(mails)
                notice = result
                sending = false
                try? await Task.sleep(for: result.kind.duration)
                close(true)
            } catch {
                sending = false
                self.error = "This could not be saved: \(error.localizedDescription)"
            }
        }
    }
}
