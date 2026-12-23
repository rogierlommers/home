import Foundation

/// Hands uploads to iOS, which finishes them even when the app is suspended or offline.
@MainActor
final class BackgroundUploader: NSObject, Uploader {
    static let shared = BackgroundUploader()
    static let identifier = "home-capture-uploads"

    var onFinish: ((UploadID, UploadResult) -> Void)?
    /// Set when iOS relaunches the app only to deliver upload results.
    var onEventsDelivered: (() -> Void)?

    private var bodies: [Int: Data] = [:]

    private lazy var session: URLSession = {
        let configuration = URLSessionConfiguration.background(withIdentifier: Self.identifier)
        configuration.sessionSendsLaunchEvents = true
        configuration.isDiscretionary = false
        configuration.httpCookieStorage = nil
        configuration.urlCache = nil
        // Callbacks on the main queue: see assumeIsolated below.
        return URLSession(configuration: configuration, delegate: self, delegateQueue: .main)
    }()

    func upload(_ id: UploadID, request: URLRequest, file: URL, after delay: TimeInterval) {
        let task = session.uploadTask(with: request, fromFile: file)
        task.taskDescription = id.text
        if delay > 0 { task.earliestBeginDate = Date(timeIntervalSinceNow: delay) }
        task.resume()
    }

    func active() async -> [UploadID: Bool] {
        var result: [UploadID: Bool] = [:]
        for task in await session.allTasks where task.state == .running || task.state == .suspended {
            if let id = UploadID(text: task.taskDescription) { result[id] = task.countOfBytesSent > 0 }
        }
        return result
    }

    func cancel(_ id: UploadID) {
        session.getAllTasks { tasks in
            tasks.first { $0.taskDescription == id.text }?.cancel()
        }
    }
}

extension BackgroundUploader: URLSessionDataDelegate {
    nonisolated func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        MainActor.assumeIsolated {
            // Only a short error text is ever shown.
            if bodies[dataTask.taskIdentifier, default: Data()].count < 4096 {
                bodies[dataTask.taskIdentifier, default: Data()].append(data.prefix(4096))
            }
        }
    }

    nonisolated func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
        MainActor.assumeIsolated {
            let body = bodies.removeValue(forKey: task.taskIdentifier) ?? Data()
            guard let id = UploadID(text: task.taskDescription) else { return }
            // An answer counts even if the connection broke right after it.
            if let status = (task.response as? HTTPURLResponse)?.statusCode {
                onFinish?(id, .answered(status: status, body: String(decoding: body, as: UTF8.self)))
            } else {
                onFinish?(id, .failed(error?.localizedDescription ?? "No answer from the server."))
            }
        }
    }

    nonisolated func urlSessionDidFinishEvents(forBackgroundURLSession session: URLSession) {
        MainActor.assumeIsolated {
            onEventsDelivered?()
            onEventsDelivered = nil
        }
    }
}
