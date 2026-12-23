import Foundation
import Speech
import Testing
@testable import HomeCapture

private final class BundleToken {}

/// Needs a real iPhone: the simulator offers no audio format for speech analysis (iOS 27.2).
@Suite(.serialized) @MainActor
struct TranscriberTests {
    // The pause in each recording checks that text before it is not lost.
    @Test(.enabled("speech analysis is unavailable here") {
        let module = DictationTranscriber(locale: Locale(identifier: "en_US"), preset: .longDictation)
        return await SpeechAnalyzer.bestAvailableAudioFormat(compatibleWith: [module]) != nil
    }, arguments: [("en-US", "memo-en", ["plumber", "coffee"]), ("nl-NL", "memo-nl", ["loodgieter", "koffie"])])
    func transcribesWholeMemo(language: String, name: String, words: [String]) async throws {
        let before = UserDefaults.standard.string(forKey: Transcriber.languageKey)
        defer { UserDefaults.standard.set(before, forKey: Transcriber.languageKey) }
        UserDefaults.standard.set(language, forKey: Transcriber.languageKey)
        let file = try #require(Bundle(for: BundleToken.self).url(forResource: name, withExtension: "m4a"))
        let text = try #require(await Transcriber.transcribe(file))
        for word in words { #expect(text.localizedCaseInsensitiveContains(word), "\(text)") }
    }
}
