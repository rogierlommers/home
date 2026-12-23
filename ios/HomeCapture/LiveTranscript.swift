@preconcurrency import AVFoundation
import Observation
import Speech

/// Text so far: settled text, and a last part that may still change.
struct LiveText: Equatable, Sendable {
    private(set) var settled = ""
    private(set) var provisional = ""

    var isEmpty: Bool { settled.isEmpty && provisional.isEmpty }

    mutating func add(_ text: String, isFinal: Bool) {
        if isFinal { settled += text }
        provisional = isFinal ? "" : text
    }
}

/// Shows what is being said during a recording. Listens next to the recorder and never
/// touches it, so a failure here only means no live text. The mail gets the transcript
/// that is made from the finished recording.
@MainActor @Observable
final class LiveTranscript {
    private(set) var text = LiveText()
    private(set) var isListening = false

    private var microphone: Microphone?
    private var work: Task<Void, Never>?

    func start() {
        stop()
        text = LiveText()
        work = Task { [weak self] in
            guard let module = await Transcriber.module(.progressiveLongDictation) else { return }
            try? await Self.transcribe(module) { feed in
                let microphone = try await Microphone.open(feed)
                guard let self, !Task.isCancelled else { microphone.close(); return }
                self.microphone = microphone
                self.isListening = true
            } update: { text, isFinal in
                if !Task.isCancelled { self?.text.add(text, isFinal: isFinal) }
            }
            if !Task.isCancelled { self?.close() }
        }
    }

    /// Releases the microphone at once.
    func stop() {
        work?.cancel()
        work = nil
        close()
    }

    private func close() {
        microphone?.close()
        microphone = nil
        isListening = false
    }

    /// Runs until the feed is finished or the task is cancelled.
    static func transcribe(_ module: DictationTranscriber, listen: (SpeechFeed) async throws -> Void,
                           update: (String, Bool) -> Void) async throws {
        try await AssetInventory.assetInstallationRequest(supporting: [module])?.downloadAndInstall()
        guard let format = await SpeechAnalyzer.bestAvailableAudioFormat(compatibleWith: [module]) else { return }
        let analyzer = SpeechAnalyzer(modules: [module])
        let (inputs, continuation) = AsyncStream.makeStream(of: AnalyzerInput.self)
        try await withTaskCancellationHandler {
            do {
                try await analyzer.start(inputSequence: inputs)
                try Task.checkCancellation()
                try await listen(SpeechFeed(format: format, output: continuation))
                let end = Task {
                    // Returns once the input has ended.
                    try await analyzer.finalizeAndFinishThroughEndOfInput()
                }
                defer { end.cancel() }
                for try await result in module.results {
                    update(String(result.text.characters), result.isFinal)
                }
            } catch {
                await analyzer.cancelAndFinishNow()
                throw error
            }
        } onCancel: {
            continuation.finish()
            Task { await analyzer.cancelAndFinishNow() }
        }
    }
}

/// Converts microphone audio to what the analyzer wants. Used by one audio thread at a time.
nonisolated final class SpeechFeed: @unchecked Sendable {
    private let format: AVAudioFormat
    private let output: AsyncStream<AnalyzerInput>.Continuation
    private var converter: AVAudioConverter?

    init(format: AVAudioFormat, output: AsyncStream<AnalyzerInput>.Continuation) {
        self.format = format
        self.output = output
    }

    func add(_ buffer: AVAudioPCMBuffer) {
        // The input format changes when, say, AirPods connect.
        if converter?.inputFormat != buffer.format {
            converter = AVAudioConverter(from: buffer.format, to: format)
            converter?.primeMethod = .none
        }
        let ratio = format.sampleRate / buffer.format.sampleRate
        guard let converter, buffer.frameLength > 0,
              let converted = AVAudioPCMBuffer(pcmFormat: format,
                                               frameCapacity: AVAudioFrameCount(Double(buffer.frameLength) * ratio) + 16)
        else { return }
        nonisolated(unsafe) var pending: AVAudioPCMBuffer? = buffer
        let status = converter.convert(to: converted, error: nil) { _, status in
            defer { pending = nil }
            status.pointee = pending == nil ? .noDataNow : .haveData
            return pending
        }
        if status != .error, converted.frameLength > 0 { output.yield(AnalyzerInput(buffer: converted)) }
    }

    func finish() { output.finish() }
}

/// The microphone as a stream of buffers, alongside the recorder.
private nonisolated final class Microphone: @unchecked Sendable {
    private let engine = AVAudioEngine()
    private let feed: SpeechFeed
    private let lock = NSLock()
    private var closed = false
    private var change: (any NSObjectProtocol)?

    private init(_ feed: SpeechFeed) { self.feed = feed }

    /// Like the recorder, opening can take a while and must not run on the main thread.
    @concurrent static func open(_ feed: SpeechFeed) async throws -> Microphone {
        let microphone = Microphone(feed)
        // The engine stops itself when the audio route changes.
        microphone.change = NotificationCenter.default.addObserver(
            forName: .AVAudioEngineConfigurationChange, object: microphone.engine, queue: nil
        ) { [weak microphone] _ in
            guard let microphone else { return }
            // Not in the notification itself: that would deadlock the engine.
            DispatchQueue.global().async { try? microphone.listen() }
        }
        do { try microphone.listen() } catch { microphone.close(); throw error }
        return microphone
    }

    private func listen() throws {
        try lock.withLock {
            guard !closed else { return }
            engine.stop()
            engine.inputNode.removeTap(onBus: 0)
            let format = engine.inputNode.outputFormat(forBus: 0)
            // Installing a tap without an input would crash.
            guard format.sampleRate > 0, format.channelCount > 0 else { throw CocoaError(.featureUnsupported) }
            engine.inputNode.installTap(onBus: 0, bufferSize: 4096, format: nil) { [feed] buffer, _ in feed.add(buffer) }
            engine.prepare()
            try engine.start()
        }
    }

    func close() {
        lock.withLock {
            guard !closed else { return }
            closed = true
            if let change { NotificationCenter.default.removeObserver(change) }
            engine.stop()
            engine.inputNode.removeTap(onBus: 0)
            feed.finish()
        }
    }
}
