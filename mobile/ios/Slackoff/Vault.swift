// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The passphrase, kept on this phone behind Face ID or Touch ID when the owner
// asks for it, so that the next sign-in is a look or a touch instead of typing.
// The Keychain holds it, readable only after the phone has checked the owner
// with the biometry that was set up when it was kept: a new face or finger, or
// biometry turned off, makes it unreadable, and then it is deleted.

import Foundation
import LocalAuthentication
import Security

/// What came of asking for the kept passphrase.
enum VaultOpening: Equatable, Sendable {
    case passphrase(String)
    /// The owner said no, or chose to type: the passphrase stays kept.
    case cancelled
    /// It cannot be read any more (biometry changed, turned off or failed); it was deleted.
    case gone
}

/// Where the passphrase is kept behind biometry. The store asks only this, so tests can stand in for it.
@MainActor
protocol PassphraseVault: AnyObject {
    /// How this phone checks the owner, in words ("Face ID"); nil when it cannot now.
    func biometry() -> String?
    /// A passphrase is kept. Asks nothing of the owner.
    func holds() -> Bool
    /// Keeps the passphrase in place of any kept before. Says whether it is kept now.
    func keep(_ passphrase: String) async -> Bool
    /// Asks the owner to look or touch, then gives back the passphrase.
    func open(reason: String) async -> VaultOpening
    func remove()
}

/// For a phone, or a test, that keeps nothing.
@MainActor
final class NoVault: PassphraseVault {
    init() {}
    func biometry() -> String? { nil }
    func holds() -> Bool { false }
    func keep(_ passphrase: String) async -> Bool { false }
    func open(reason: String) async -> VaultOpening { .gone }
    func remove() {}
}

/// The Keychain of this phone, with the item bound to the biometry set up now.
@MainActor
final class KeychainVault: PassphraseVault {
    private let service = "com.vossforge.slackoff.passphrase"
    private let account = "own-data"

    init() {}

    func biometry() -> String? {
        let context = LAContext()
        var problem: NSError?
        guard context.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: &problem) else { return nil }
        switch context.biometryType {
        case .faceID: return "Face ID"
        case .touchID: return "Touch ID"
        case .opticID: return "Optic ID"
        default: return nil
        }
    }

    func holds() -> Bool {
        // the attributes alone can be read without the owner's face or finger
        var query = base
        query[kSecReturnAttributes as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        let context = LAContext()
        context.interactionNotAllowed = true
        query[kSecUseAuthenticationContext as String] = context
        let status = SecItemCopyMatching(query as CFDictionary, nil)
        return status == errSecSuccess || status == errSecInteractionNotAllowed
    }

    func keep(_ passphrase: String) async -> Bool {
        remove()
        guard let access = SecAccessControlCreateWithFlags(nil, kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, .biometryCurrentSet, nil) else { return false }
        var item = base
        item[kSecAttrAccessControl as String] = access
        item[kSecValueData as String] = Data(passphrase.utf8)
        return SecItemAdd(item as CFDictionary, nil) == errSecSuccess
    }

    func open(reason: String) async -> VaultOpening {
        let context = LAContext()
        context.localizedFallbackTitle = "Type the passphrase"
        do {
            guard try await context.evaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, localizedReason: reason) else { return .cancelled }
        } catch let error as LAError {
            switch error.code {
            case .userCancel, .appCancel, .systemCancel, .userFallback: return .cancelled
            default: remove(); return .gone // biometry off, changed, locked out or failed
            }
        } catch {
            remove(); return .gone
        }
        // the check just made opens the item without asking again
        var query = base
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        query[kSecUseAuthenticationContext as String] = context
        var found: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &found) == errSecSuccess,
              let data = found as? Data, let passphrase = String(data: data, encoding: .utf8), !passphrase.isEmpty else {
            remove(); return .gone
        }
        return .passphrase(passphrase)
    }

    func remove() {
        SecItemDelete(base as CFDictionary)
    }

    private var base: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: service,
         kSecAttrAccount as String: account]
    }
}
