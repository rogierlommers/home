@preconcurrency import AVFoundation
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

    // Feeds a recording the way the microphone would.
    @Test(.enabled("speech analysis is unavailable here") {
        let module = DictationTranscriber(locale: Locale(identifier: "en_US"), preset: .longDictation)
        return await SpeechAnalyzer.bestAvailableAudioFormat(compatibleWith: [module]) != nil
    }) func showsTextWhileListening() async throws {
        let module = DictationTranscriber(locale: Locale(identifier: "en_US"), preset: .progressiveLongDictation)
        let url = try #require(Bundle(for: BundleToken.self).url(forResource: "memo-en", withExtension: "m4a"))
        var text = LiveText(), provisional = 0
        try await LiveTranscript.transcribe(module) { feed in
            let file = try AVAudioFile(forReading: url)
            while file.framePosition < file.length {
                let buffer = try #require(AVAudioPCMBuffer(pcmFormat: file.processingFormat, frameCapacity: 4096))
                try file.read(into: buffer)
                feed.add(buffer)
            }
            feed.finish()
        } update: {
            text.add($0, isFinal: $1)
            if !$1 { provisional += 1 }
        }
        #expect(provisional > 0 && text.provisional.isEmpty)
        for word in ["plumber", "coffee"] { #expect(text.settled.localizedCaseInsensitiveContains(word), "\(text)") }
    }
}

struct LiveTextTests {
    @Test func replacesProvisionalTextUntilItIsFinal() {
        var text = LiveText()
        #expect(text.isEmpty)
        text.add("Call the", isFinal: false)
        text.add("Call the plumber", isFinal: false)
        #expect(text.settled.isEmpty && text.provisional == "Call the plumber")
        text.add("Call the plumber.", isFinal: true)
        text.add(" And buy", isFinal: false)
        #expect(text.settled == "Call the plumber." && text.provisional == " And buy")
    }
}
