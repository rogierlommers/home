import Speech
import SwiftUI

struct SettingsView: View {
    @Environment(\.dismiss) private var dismiss
    @State private var url = Settings.shared.baseURL
    @State private var token = Settings.shared.token
    @AppStorage(Transcriber.languageKey) private var language = ""
    @State private var languages: [Locale] = []
    @State private var checking = false
    @State private var result: (ok: Bool, text: String)?
    @State private var error: String?

    private var server: Server? {
        Server(baseURL: url, token: token.trimmingCharacters(in: .whitespacesAndNewlines))
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("https://home.example.com", text: $url)
                        .keyboardType(.URL).textContentType(.URL)
                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                        .accessibilityLabel("Home URL")
                    // Not a login: this content type stops iOS from offering to save a password.
                    SecureField("API token", text: $token)
                        .textContentType(.oneTimeCode)
                        .accessibilityLabel("API token")
                } header: {
                    Text("Server")
                } footer: {
                    Text("The token is the API_TOKEN of your home app. It is kept in the Keychain. The URL must start with https.")
                }
                Section {
                    Button(checking ? "Testing…" : "Test connection", action: check)
                        .disabled(server == nil || checking)
                    if let result {
                        Label(result.text, systemImage: result.ok ? "checkmark.circle" : "exclamationmark.triangle")
                            .foregroundStyle(result.ok ? .green : .red)
                    }
                }
                Section {
                    Picker("Transcript", selection: $language) {
                        Text("iPhone language").tag("")
                        Text("Off").tag(Transcriber.off)
                        ForEach(languages, id: \.identifier) {
                            Text(Locale.current.localizedString(forIdentifier: $0.identifier) ?? $0.identifier).tag($0.identifier)
                        }
                    }
                } header: {
                    Text("Voice memos")
                } footer: {
                    Text("Memos are transcribed on this iPhone. The recording is always attached.")
                }
            }
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) { Button("Save", action: save).disabled(server == nil) }
            }
            .alert("Not saved", isPresented: .init(get: { error != nil }, set: { if !$0 { error = nil } })) {
            } message: { Text(error ?? "") }
            .onChange(of: url) { result = nil }
            .onChange(of: token) { result = nil }
            .onChange(of: language) { Task { await Transcriber.prepare() } }
            .task {
                let name = { (locale: Locale) in Locale.current.localizedString(forIdentifier: locale.identifier) ?? "" }
                languages = await DictationTranscriber.supportedLocales.sorted { name($0) < name($1) }
            }
        }
    }

    private func check() {
        guard let server else { return }
        checking = true
        result = nil
        Task {
            do {
                try await server.check()
                result = (true, "Connected, and the token is accepted.")
            } catch {
                result = (false, error.localizedDescription)
            }
            checking = false
        }
    }

    private func save() {
        do {
            try Settings.shared.save(baseURL: url, token: token)
            Task { await Outbox.shared.settingsChanged() }
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }
}
