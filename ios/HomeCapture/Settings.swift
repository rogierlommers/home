import Foundation
import Observation
import Security

enum Recipient: String, Codable, CaseIterable, Identifiable, Sendable {
    case `private`, work
    var id: String { rawValue }
    var label: String { self == .private ? "Private" : "Work" }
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

    init(defaults: UserDefaults = .standard) {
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

    static func read() -> String? {
        var item: CFTypeRef?
        let query = query.merging([kSecReturnData: true]) { $1 }
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess,
              let data = item as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    static func write(_ value: String) throws {
        // Background retries run while the phone is locked, hence "after first unlock".
        let attributes: [CFString: Any] = [
            kSecValueData: Data(value.utf8),
            kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
        ]
        var status = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
        if status == errSecItemNotFound {
            status = SecItemAdd(query.merging(attributes) { $1 } as CFDictionary, nil)
        }
        guard status == errSecSuccess else { throw Failure(status: status) }
    }
}
