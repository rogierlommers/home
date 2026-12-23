import SwiftUI

@main
struct HomeCaptureApp: App {
    @UIApplicationDelegateAdaptor private var delegate: AppDelegate
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            ComposerView()
        }
        .onChange(of: scenePhase, initial: true) {
            guard scenePhase == .active else { return }
            if let inbox = Inbox.shared { Outbox.shared.collect(inbox) }
            Task { await Outbox.shared.resume() }
        }
    }
}

final class AppDelegate: NSObject, UIApplicationDelegate {
    func application(_ application: UIApplication,
                     didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        _ = Connection.shared
        _ = Outbox.shared
        Task { await Transcriber.prepare() }
        return true
    }

    func application(_ application: UIApplication, handleEventsForBackgroundURLSession identifier: String,
                     completionHandler: @escaping () -> Void) {
        BackgroundUploader.shared.onEventsDelivered = completionHandler
        // Recreates the session, which delivers the waiting results.
        Task { _ = await BackgroundUploader.shared.active() }
    }
}
