import Network
import Observation

/// Whether iOS currently has any network. Says nothing about home itself being reachable.
@MainActor @Observable
final class Connection {
    static let shared = Connection()

    private(set) var online = true
    private let monitor = NWPathMonitor()

    private init() {
        monitor.pathUpdateHandler = { [weak self] path in
            let online = path.status == .satisfied
            MainActor.assumeIsolated { self?.online = online }
        }
        monitor.start(queue: .main)
    }
}
