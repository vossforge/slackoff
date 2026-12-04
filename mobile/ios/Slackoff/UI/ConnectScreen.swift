// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The first screen: where the owner's Slackoff is. Also the two screens that
// stand in for Home when it cannot be shown: the login, and nothing at all.

import SwiftUI

struct ConnectScreen: View {
    @Environment(Store.self) private var store
    @State private var typed = ""
    @State private var problem: String?
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Brand().padding(.bottom, 18)
                Text("Where is your Slackoff?").font(Type.heading)
                Text("Type the address of the computer it runs on, as this phone reaches it over your own private network.")
                    .font(Type.body)
                TextField("100.64.0.5:7878", text: $typed)
                    .field()
                    .keyboardType(.URL)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .submitLabel(.go)
                    .onSubmit(connect)
                    .accessibilityLabel("The server's address")
                if let problem { Text(problem).font(Type.body).foregroundStyle(Palette.warn) }
                Button(busy ? "One moment…" : "Connect", action: connect)
                    .buttonStyle(PrimaryButton())
                    .disabled(busy)
                Text("Slackoff has no cloud and no account. The app talks to this address and to nothing else.")
                    .font(Type.small).foregroundStyle(Palette.soft)
            }
            .padding(.horizontal, 20).padding(.top, 28)
            .frame(maxWidth: 520, alignment: .leading)
        }
    }

    private func connect() {
        guard !busy else { return }
        busy = true
        Task {
            problem = await store.connect(typed)
            busy = false
        }
    }
}

struct SignInScreen: View {
    @Environment(Store.self) private var store
    @State private var passphrase = ""
    @State private var problem: String?
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Brand().padding(.bottom, 18)
                Text("Sign in").font(Type.heading)
                if store.session?.passphraseSet == false {
                    Text("Your own data has no passphrase yet. Choose one on the computer first, in the app's own page.").font(Type.body)
                } else {
                    Text("Your own data is behind your passphrase.").font(Type.body)
                    SecureField("Passphrase", text: $passphrase)
                        .field()
                        .textContentType(.password)
                        .submitLabel(.go)
                        .onSubmit(signIn)
                    if let problem { Text(problem).font(Type.body).foregroundStyle(Palette.warn) }
                    Button(busy ? "One moment…" : "Sign in", action: signIn)
                        .buttonStyle(PrimaryButton())
                        .disabled(busy || passphrase.isEmpty)
                    Text("The phone does not keep the passphrase. Forgot it? Run the app once with -reset-login on the computer, then choose a new one.")
                        .font(Type.small).foregroundStyle(Palette.soft)
                }
                ServerLine()
            }
            .padding(.horizontal, 20).padding(.top, 28)
            .frame(maxWidth: 520, alignment: .leading)
        }
    }

    private func signIn() {
        guard !busy, !passphrase.isEmpty else { return }
        busy = true
        Task {
            problem = await store.signIn(passphrase)
            passphrase = ""
            busy = false
        }
    }
}

/// The server never answered and the phone has nothing to show from before.
struct NothingScreen: View {
    @Environment(Store.self) private var store
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Brand().padding(.bottom, 18)
                Banner(text: "The server cannot be reached and nothing was saved on this device yet.")
                Text("Nothing to show.").font(Type.body).foregroundStyle(Palette.soft)
                Button(busy ? "One moment…" : "Try again") {
                    busy = true
                    Task { await store.open(); busy = false }
                }
                .buttonStyle(PrimaryButton())
                .disabled(busy)
                ServerLine()
            }
            .padding(.horizontal, 20).padding(.top, 28)
            .frame(maxWidth: 520, alignment: .leading)
        }
    }
}

/// Which server this phone reads, and the way to another one.
struct ServerLine: View {
    @Environment(Store.self) private var store

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("This phone reads \(store.address?.shown ?? "").").font(Type.small).foregroundStyle(Palette.soft)
            Button("Change the address") { store.forget() }.buttonStyle(PlainButton())
        }
        .padding(.top, 10)
    }
}

private extension View {
    /// A text box as the browser client draws it.
    func field() -> some View {
        font(.system(.body))
            .padding(.horizontal, 12).padding(.vertical, 11)
            .background(Palette.surface, in: RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).stroke(Palette.lineStrong))
    }
}
