import AVFoundation
import Observation

@MainActor @Observable
final class Recorder: NSObject {
    enum State: Equatable {
        case idle, starting, recording, denied, queued
        case failed(String)
    }

    /// 64 kbit/s for 20 minutes is about 9.6 MB, just under home's 10 MiB per file.
    nonisolated static let maximum: TimeInterval = 20 * 60

    private(set) var state = State.idle
    private(set) var started = Date()
    let live = LiveTranscript()
    /// Loudness from 0 to 1.
    var level: Double {
        guard let recorder, recorder.isRecording else { return 0 }
        recorder.updateMeters()
        return Double(max(0, (recorder.averagePower(forChannel: 0) + 50) / 50))
    }

    private var recorder: AVAudioRecorder?
    private var recipient = Recipient.private
    private var interruption: (any NSObjectProtocol)?
    private var file = URL.temporaryDirectory
    private var attempt = 0
    private var closing: Task<Void, Never>?

    func start(recipient: Recipient) async {
        guard state == .idle else { return }
        guard await AVAudioApplication.requestRecordPermission() else { state = .denied; return }
        guard state == .idle, !Task.isCancelled else { return }
        self.recipient = recipient
        state = .starting
        attempt += 1
        let attempt = attempt
        // A name of its own, so a cancelled start cannot touch the next recording.
        let file = URL.temporaryDirectory.appending(path: "\(UUID().uuidString).m4a")
        self.file = file
        do {
            // Otherwise the end of the previous recording could silence this one.
            await closing?.value
            let recorder = try await Self.open(file)
            // Cancelled in the meantime, and perhaps started again.
            guard state == .starting, attempt == self.attempt else {
                recorder.stop()
                recorder.deleteRecording()
                if attempt == self.attempt { release() }
                return
            }
            recorder.delegate = self
            self.recorder = recorder
            started = Date()
            state = .recording
            live.start()
            // A phone call ends the memo; what was said so far is kept.
            interruption = NotificationCenter.default.addObserver(
                forName: AVAudioSession.interruptionNotification, object: nil, queue: .main
            ) { [weak self] note in
                let began = note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
                    == AVAudioSession.InterruptionType.began.rawValue
                MainActor.assumeIsolated { if began { self?.stop() } }
            }
        } catch {
            guard attempt == self.attempt, state == .starting else { return }
            release()
            state = .failed("Recording could not start: \(error.localizedDescription)")
        }
    }

    /// Opening the microphone can take a while, so it must not run on the main thread.
    @concurrent private nonisolated static func open(_ file: URL) async throws -> sending AVAudioRecorder {
        let audio = AVAudioSession.sharedInstance()
        try audio.setCategory(.record)
        try audio.setActive(true)
        let recorder = try AVAudioRecorder(url: file, settings: [
            AVFormatIDKey: kAudioFormatMPEG4AAC, AVSampleRateKey: 44_100,
            AVNumberOfChannelsKey: 1, AVEncoderBitRateKey: 64_000,
        ])
        recorder.isMeteringEnabled = true
        guard recorder.record(forDuration: maximum) else { throw CocoaError(.fileWriteUnknown) }
        return recorder
    }

    /// The delegate call that follows puts the memo in the outbox.
    func stop() { recorder?.stop() }

    func discard() {
        recorder?.delegate = nil
        recorder?.stop()
        recorder?.deleteRecording()
        release()
        state = .idle
    }

    private func finished(_ success: Bool) {
        guard state == .recording else { return }
        release()
        guard success else { state = .failed("The recording could not be saved."); return }
        do {
            try Outbox.shared.addRecording(file, recipient: recipient, created: started)
            state = .queued
        } catch {
            state = .failed("The memo could not be saved: \(error.localizedDescription)")
        }
    }

    private func release() {
        live.stop() // First: the audio session cannot be deactivated while in use.
        recorder = nil
        if let interruption { NotificationCenter.default.removeObserver(interruption) }
        interruption = nil
        closing = Task { await Self.close() }
    }

    /// Can take a while too, like opening.
    @concurrent private nonisolated static func close() async {
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }
}

extension Recorder: AVAudioRecorderDelegate {
    nonisolated func audioRecorderDidFinishRecording(_ recorder: AVAudioRecorder, successfully flag: Bool) {
        Task { @MainActor in finished(flag) }
    }
}
