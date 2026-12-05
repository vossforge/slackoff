// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// How the phone tells the owner that something new waits: the system's
// notifications, the push token, the check now and then in the background,
// and the device key the server knows this phone by. The key is kept in the
// Keychain, on this phone only, with no Face ID: the background check must
// read it while nobody looks.

import BackgroundTasks
import Foundation
import Security
import UIKit
import UserNotifications

/// Everything the store asks of notifications. Tests stand in for it.
@MainActor
protocol Bell: AnyObject {
    /// Asks the owner whether Slackoff may notify. Says whether it may.
    func ask() async -> Bool
    /// Slackoff may notify now. Asks nothing of the owner.
    func allowed() async -> Bool
    /// Shows one notification. The same id shows once, also when the server pushed it too.
    func ring(id: String, text: String, open: String)
    /// Asks the system for a push token; it arrives later, or never (no signing, a simulator).
    func listen()
    /// The next check in the background, in about a quarter of an hour.
    func plan()
    /// No more checks in the background.
    func unplan()

    /// The key the server knows this phone by; nil while none is kept.
    func key() -> String?
    func keep(key: String)
    func dropKey()
}

/// For a phone, or a test, that notifies nothing.
@MainActor
final class NoBell: Bell {
    init() {}
    func ask() async -> Bool { false }
    func allowed() async -> Bool { false }
    func ring(id: String, text: String, open: String) {}
    func listen() {}
    func plan() {}
    func unplan() {}
    func key() -> String? { nil }
    func keep(key: String) {}
    func dropKey() {}
}

/// The notifications of this phone, and its Keychain for the device key.
@MainActor
final class PhoneBell: Bell {
    /// The background check, as named in Info.plist.
    static let checkID = "com.vossforge.slackoff.attention"
    /// Notifications about what waits share one group on the lock screen.
    static let thread = "attention"

    private let service = "com.vossforge.slackoff.device"
    private let account = "device-key"

    init() {}

    func ask() async -> Bool {
        (try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge])) ?? false
    }

    func allowed() async -> Bool {
        switch await UNUserNotificationCenter.current().notificationSettings().authorizationStatus {
        case .authorized, .provisional, .ephemeral: true
        default: false
        }
    }

    func ring(id: String, text: String, open: String) {
        let content = UNMutableNotificationContent()
        content.title = "Slackoff"
        content.body = text
        content.sound = .default
        content.threadIdentifier = Self.thread
        content.userInfo = ["open": open, "id": id]
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: id, content: content, trigger: nil))
    }

    func listen() {
        UIApplication.shared.registerForRemoteNotifications()
    }

    func plan() {
        let request = BGAppRefreshTaskRequest(identifier: Self.checkID)
        request.earliestBeginDate = Date(timeIntervalSinceNow: 15 * 60)
        try? BGTaskScheduler.shared.submit(request) // the system may say no, such as in a simulator; then the app checks when it opens
    }

    func unplan() {
        BGTaskScheduler.shared.cancel(taskRequestWithIdentifier: Self.checkID)
    }

    func key() -> String? {
        var query = base
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        var found: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &found) == errSecSuccess,
              let data = found as? Data, let key = String(data: data, encoding: .utf8), !key.isEmpty else { return nil }
        return key
    }

    func keep(key: String) {
        dropKey()
        var item = base
        item[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        item[kSecValueData as String] = Data(key.utf8)
        SecItemAdd(item as CFDictionary, nil)
    }

    func dropKey() {
        SecItemDelete(base as CFDictionary)
    }

    private var base: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: service,
         kSecAttrAccount as String: account]
    }
}
