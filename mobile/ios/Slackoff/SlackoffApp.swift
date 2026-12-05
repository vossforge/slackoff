// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Slackoff on a phone: what waits for the owner, read from the Slackoff
// server on their own computer.

import SwiftUI

@main
struct SlackoffApp: App {
    @State private var store = Store(vault: KeychainVault())
    @Environment(\.scenePhase) private var phase

    var body: some Scene {
        WindowGroup {
            RootScreen()
                .environment(store)
                .task(id: phase) {
                    // the phone keeps no connection for an app that is out of sight
                    if phase == .active { await store.open() } else if phase == .background { store.pause() }
                }
        }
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
