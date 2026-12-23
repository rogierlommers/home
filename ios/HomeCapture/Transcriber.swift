import AVFoundation
import Speech
import UIKit

/// On-device transcription. Every failure just means a memo without a transcript.
@MainActor
enum Transcriber {
    static let languageKey = "memoLanguage"
    static let off = "off"

    /// Empty follows the iPhone's language.
    private static var language: String { UserDefaults.standard.string(forKey: languageKey) ?? "" }

    /// Nil when transcripts are off or the language is not supported.
    static func module(_ preset: DictationTranscriber.Preset = .longDictation) async -> DictationTranscriber? {
        guard language != off else { return nil }
        let wanted = language.isEmpty ? Locale.current : Locale(identifier: language)
        guard let locale = await DictationTranscriber.supportedLocale(equivalentTo: wanted) else { return nil }
        return DictationTranscriber(locale: locale, preset: preset)
    }

    /// Downloads the language model ahead of the first memo.
    static func prepare() async {
        guard let module = await module() else { return }
        try? await AssetInventory.assetInstallationRequest(supporting: [module])?.downloadAndInstall()
    }

    /// Returns nil after two minutes at most, so a memo is never held up for long.
    static func transcribe(_ file: URL) async -> String? {
        let background = UIApplication.shared.beginBackgroundTask()
        defer { UIApplication.shared.endBackgroundTask(background) }
        let (results, continuation) = AsyncStream.makeStream(of: String?.self)
        let work = Task { continuation.yield(try? await run(file)) }
        let timeout = Task {
            try await Task.sleep(for: .seconds(120))
            continuation.yield(nil)
        }
        defer { work.cancel(); timeout.cancel() }
        for await result in results { return result }
        return nil
    }

    private static func run(_ file: URL) async throws -> String? {
        guard let module = await module() else { return nil }
        try await AssetInventory.assetInstallationRequest(supporting: [module])?.downloadAndInstall()
        let analyzer = SpeechAnalyzer(modules: [module])
        let text = Task {
            var text = ""
            for try await result in module.results where result.isFinal {
                text += String(result.text.characters)
            }
            return text
        }
        if let end = try await analyzer.analyzeSequence(from: AVAudioFile(forReading: file)) {
            try await analyzer.finalizeAndFinish(through: end)
        } else {
            await analyzer.cancelAndFinishNow()
        }
        return try await text.value.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
