import Foundation
import Observation
import Security

enum Recipient: String, Codable, CaseIterable, Identifiable, Sendable {
    case `private`, work
    var id: String { rawValue }
    var label: String { self == .private ? "Private" : "Work" }
}

/// Storage that the app and its share extension have in common.
enum AppGroup {
    static let id = Bundle.main.object(forInfoDictionaryKey: "AppGroup") as? String ?? ""
    static var folder: URL? { FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: id) }

    /// The app kept its settings to itself before there was a share extension.
    static func defaults(movingFrom old: UserDefaults = .standard, to suite: String = id) -> UserDefaults {
        guard let shared = UserDefaults(suiteName: suite) else { return old }
        for key in ["baseURL", "recipient"] {
            guard let value = old.string(forKey: key) else { continue }
            if shared.string(forKey: key) == nil { shared.set(value, forKey: key) }
            old.removeObject(forKey: key)
        }
        return shared
    }
}

/// Where captures go. The URL and recipient live in UserDefaults, the token in the Keychain.
@MainActor @Observable
final class Settings {
    static let shared = Settings()

    static let defaultURL = "https://home.lommers.org"

    private(set) var baseURL: String
    private(set) var token: String
    var recipient: Recipient {
        didSet { defaults.set(recipient.rawValue, forKey: "recipient") }
    }

    private let defaults: UserDefaults

    init(defaults: UserDefaults = AppGroup.defaults()) {
        self.defaults = defaults
        baseURL = defaults.string(forKey: "baseURL") ?? Self.defaultURL
        recipient = Recipient(rawValue: defaults.string(forKey: "recipient") ?? "") ?? .private
        token = Keychain.read() ?? ""
    }

    var server: Server? { Server(baseURL: baseURL, token: token) }

    func save(baseURL: String, token: String) throws {
        let token = token.trimmingCharacters(in: .whitespacesAndNewlines)
        try Keychain.write(token)
        self.token = token
        self.baseURL = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        defaults.set(self.baseURL, forKey: "baseURL")
    }
}

enum Keychain {
    struct Failure: LocalizedError {
        let status: OSStatus
        var errorDescription: String? {
            "The token could not be saved in the Keychain (\(status))."
        }
    }

    private static var query: [CFString: Any] { [
        kSecClass: kSecClassGenericPassword,
        kSecAttrService: "home-capture",
        kSecAttrAccount: "api-token",
    ] }

    /// The app group doubles as a Keychain group, so the share extension can read the token.
    private static var shared: [CFString: Any] { query.merging([kSecAttrAccessGroup: AppGroup.id]) { $1 } }

    static func read() -> String? {
        // Without a group this also finds a token from before there was a share extension.
        guard let found = find(shared) ?? find(query),
              let data = found[kSecValueData] as? Data, let token = String(data: data, encoding: .utf8)
        else { return nil }
        if let group = found[kSecAttrAccessGroup] as? String, group != AppGroup.id, (try? write(token)) != nil {
            SecItemDelete(query.merging([kSecAttrAccessGroup: group]) { $1 } as CFDictionary)
        }
        return token
    }

    private static func find(_ query: [CFString: Any]) -> [CFString: Any]? {
        var item: CFTypeRef?
        let query = query.merging([kSecReturnData: true, kSecReturnAttributes: true]) { $1 }
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess else { return nil }
        return item as? [CFString: Any]
    }

    static func write(_ value: String) throws {
        // Background retries run while the phone is locked, hence "after first unlock".
        let attributes: [CFString: Any] = [
            kSecValueData: Data(value.utf8),
            kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
        ]
        var status = SecItemUpdate(shared as CFDictionary, attributes as CFDictionary)
        if status == errSecItemNotFound {
            status = SecItemAdd(shared.merging(attributes) { $1 } as CFDictionary, nil)
        }
        guard status == errSecSuccess else { throw Failure(status: status) }
    }
}
