# Slackoff on a phone

Two native apps, one for iOS (`ios`, Swift and SwiftUI) and one for Android (`android`,
Kotlin and Jetpack Compose). Each is a client of the Slackoff server on your own computer
and talks to it the way the browser client does: `api/snapshot` for everything there is
to show, `api/events` for news, `api/action` for each thing you do.

The two apps share no code. They share this page: the same screens, the same words, the
same rules. Whatever the browser client says on a page, the apps say on theirs.

## How the phone reaches the server

The server listens on `127.0.0.1` only and answers only to its own name. That stays. The
apps need nothing changed in it:

1. Put the phone and the computer into one private network of your own (a VPN, or the
   network at home).
2. On the computer, forward a port from its address in that network to the server. One
   command, for as long as you want the phone to get in:

   ```sh
   socat TCP-LISTEN:7878,fork,reuseaddr,bind=<the computer's private address> TCP:127.0.0.1:7878
   ```

3. In the app, type that address. The port is 7878 unless you say otherwise.

What the apps do with the address:

- Over plain http they call the server by the name it answers to (`Host: 127.0.0.1`),
  whatever address you typed. A page in a browser cannot do that, so the server's guard
  against other sites keeps working.
- Plain http goes only to an address of a private network or of the phone itself; there
  your own network does the encrypting. Any other address has to be `https`.
- No cloud, no account, no telemetry. The app talks to the address you typed and to
  nothing else.

Mind what the forwarded port means: while it is open, every device in that private
network can reach the server. The demo (`-memory`) holds only invented data. Your own
data is behind your passphrase, as in the browser.

## What the phone keeps

One thing: the address. No snapshot is written to the phone, and the login lives in
memory only, so the passphrase is asked for again after the app was closed.

## The screens

| Screen | When | What it says |
| ------ | ---- | ------------ |
| The address | no address is known | "Where is your Slackoff?", one box, **Connect** |
| Sign in | the server holds your own data | "Sign in", the passphrase, **Sign in** |
| Nothing to show | the server never answered | "The server cannot be reached and nothing was saved on this device yet.", **Try again**, **Change the address** |
| Home | otherwise | "Waiting for you": the cards by who is asking |

Home shows the blocks of the browser client in the order they have on a narrow screen:
**The assistant asks**, **My pull requests**, **Your review is asked**, **Colleagues ask**.
Above them stand the line about the assistant while it works, and, when the server went
away, "The server cannot be reached. You are looking at the last saved data." Data older
than fifteen minutes is called old and gets a **Refresh now** button. Pulling the page
down reads it again.

With your own data Home is one list, as in the browser: the tasks, the pull requests no
task holds and the reviews that wait for you. What the app has not read is not shown.

The app stays fresh from the stream of events. A broken stream is opened again after five
seconds, then ten, up to a minute; with nothing heard for a minute the snapshot is asked
for.

## What is built

1. **Home, read-only** (this milestone): the address, the login, Home with every card in
   the browser client's words, live updates, and plain words when the server is away.
   Built for iOS. For Android what the app knows and says is built and tested (`core`);
   its screens are not in this folder yet.
2. The actions on Home's cards, and a task's page with its stages and plan. Not built yet.
3. The changes of a pull request with comments under lines, then the chat with the
   assistant. Not built yet.

Not on the phone: the Errors page and the link to it on Home.

## iOS

Built and tested with Xcode 27.2; the app runs on iOS 17 and newer. Nothing is fetched from the network: the app uses the
system's own libraries only.

```sh
cd mobile/ios
open Slackoff.xcodeproj                      # then Run, on a simulator
xcodebuild test -project Slackoff.xcodeproj -scheme Slackoff \
  -destination 'platform=iOS Simulator,name=iPhone 17' CODE_SIGNING_ALLOWED=NO
```

To try it, start the demo on the same computer (`./build/slackoff -memory`) and type
`127.0.0.1` in the app: a simulator shares the computer's own addresses. An address can
also be handed over at the start, which is how the pictures for this page are taken:

```sh
xcrun simctl launch booted com.vossforge.slackoff -serverAddress 127.0.0.1:7878
```

For a real phone, choose your own development team in Xcode (Signing & Capabilities). The
project names none.

The project file is made from `project.yml` with [XcodeGen](https://github.com/yonaskolb/XcodeGen)
(`xcodegen generate`); change that file, not the project. A new source file needs it run
once.

| Folder | What lives there |
| ------ | ---------------- |
| `Slackoff/Model` | the snapshot as the app reads it, time in words, Home as words (`HomePage`) |
| `Slackoff/Net` | the address and its two rules, the stream of events, the server's addresses |
| `Slackoff/Store.swift` | what the app knows and how it stays fresh |
| `Slackoff/UI` | the screens; they only draw |
| `SlackoffTests` | Home's words against `../fixtures/snapshot.json`, the store against a pretend server, the client against a real connection |

`fixtures/snapshot.json` is one answer of `api/snapshot` from the demo. Both apps test
against it, so a word that differs from the browser client fails a test.

## Android

What the app knows and says lives in `core`, in plain Kotlin: it is built and tested on
any computer with a JDK, without a phone and without the Android SDK.

```sh
cd mobile/android
gradle :core:test
```

Built and tested with Gradle 9.9 on JDK 21; JDK 17 is enough. The first build fetches its
libraries from Maven Central and Google's Maven repository: OkHttp for the connection,
kotlinx-serialization for reading JSON, kotlinx-coroutines, and JUnit for the tests.

| Folder | What lives there |
| ------ | ---------------- |
| `core/.../model` | the snapshot as the app reads it, time in words, Home as words (`HomePage`) |
| `core/.../net` | the address and its two rules, the stream of events, the server's addresses |
| `core/.../Store.kt` | what the app knows and how it stays fresh |
| `core/src/test` | the same tests as for iOS: Home's words against `../fixtures/snapshot.json`, the store against a pretend server and a clock of its own, the client against a real connection |

On Android nothing but the address is kept either: the login lives in memory, and the
server is never followed to another address.
