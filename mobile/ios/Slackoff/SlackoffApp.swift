// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Slackoff on a phone: what waits for the owner, read from the Slackoff
// server on their own computer.

import SwiftUI
import UIKit
import UserNotifications

@main
struct SlackoffApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @Environment(\.scenePhase) private var phase

    var body: some Scene {
        let store = delegate.store
        WindowGroup {
            RootScreen()
                .environment(store)
                .task(id: phase) {
                    // the phone keeps no connection for an app that is out of sight
                    if phase == .active { await store.open() } else if phase == .background { store.pause() }
                }
        }
        // the check now and then while the app is out of sight, where no push comes
        .backgroundTask(.appRefresh(PhoneBell.checkID)) {
            await store.checkInBackground()
        }
    }
}

/// What the system tells the app beside its screens: the push token, and a tapped notification.
final class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    let store = Store(vault: KeychainVault(), bell: PhoneBell())

    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        UNUserNotificationCenter.current().delegate = self
        store.launched()
        return true
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        Task { await store.pushTokenArrived(deviceToken) }
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        // no push without signing for it: the check in the background stands in
    }

    /// A notification that arrives while the app is open shows nothing: the app itself shows what waits.
    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
        await store.checkAttention(ringing: false)
        return []
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        let open = response.notification.request.content.userInfo["open"] as? String ?? "home"
        await store.open(notification: open)
    }
}

/// Which screen there is to show: the address, the login, Home, or that nothing can be read.
struct RootScreen: View {
    @Environment(Store.self) private var store

    var body: some View {
        Group {
            if store.address == nil {
                ConnectScreen()
            } else if !store.loaded {
                ProgressView("Opening…").tint(Palette.soft)
            } else if store.needsLogin {
                SignInScreen()
            } else if store.snapshot == nil {
                NothingScreen()
            } else {
                MainScreen()
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Palette.paper.ignoresSafeArea())
        .foregroundStyle(Palette.ink)
        .tint(Palette.accent)
        .scrollIndicators(.hidden) // no scrollbars anywhere, as on the web
        .preferredColorScheme(scheme)
    }

    /// The theme chosen in the app's settings on the server; "system" follows the phone.
    private var scheme: ColorScheme? {
        switch store.snapshot?.settings.theme {
        case "light": .light
        case "dark": .dark
        default: nil
        }
    }
}
