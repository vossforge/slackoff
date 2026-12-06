# Slackoff on a phone

Two native apps, one for iOS (`ios`, Swift and SwiftUI) and one for Android (`android`,
Kotlin and Jetpack Compose). Each is a client of the Slackoff server on your own computer
and talks to it the way the browser client does: `api/snapshot` for everything there is
to show, `api/events` for news, `api/action` for each thing you do.

The two apps share no code. They share this page: the same screens, the same words, the
same rules. Whatever the browser client says on a page, the apps say on theirs.

## How the phone reaches the server

The server listens on `127.0.0.1` only. It answers to its own name, `127.0.0.1` or
`localhost`, and to the names you allow with `-allow-host`. There are two ways in; the
apps need nothing changed in the server for either.

### With Tailscale

Put the phone and the computer into one tailnet, then on the computer:

```sh
tailscale serve --bg --https=8449 http://127.0.0.1:8048
./build/slackoff -addr 127.0.0.1:8048 -allow-host home-server.example-tailnet.ts.net:8449
```

The name is the computer's name in your tailnet, as `tailscale status` shows it. In a
container, set `SLACKOFF_ALLOW_HOST` in `compose.yaml` instead of the flag. In the app, type
`https://home-server.example-tailnet.ts.net:8449`. See
[Open it from your other devices](../docs/configuration.md#open-it-from-your-other-devices).

**Never use Tailscale Funnel** (`tailscale funnel`) for this: it publishes the address to
the whole internet. `tailscale serve` keeps it inside your tailnet.

### With a forwarded port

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
- Over `https` they send the name you typed, so the server has to allow it with
  `-allow-host`.
- Plain http goes only to an address of a private network or of the phone itself; there
  your own network does the encrypting. Any other address has to be `https`.
- No cloud, no account, no telemetry. The app talks to the address you typed and to
  nothing else: an answer that sends it to another address is not followed.

Mind what either way means: while it is open, every device in that private network (or
tailnet) can reach the server. The demo (`-memory`) holds only invented data. Your own
data is behind your passphrase, as in the browser.

## What the phone keeps

Two things: the address, and whether the assistant's answers are shown short or in full. No snapshot is written to the phone, and the login lives in
memory only, so the passphrase is asked for again after the app was closed.

A third only when you ask for it: the passphrase, behind Face ID (or Touch ID) on the
iPhone and the fingerprint on Android 11 and later. Under the passphrase box a switch,
**Unlock with Face ID next time** (on unless you turned it off; the phone remembers your
answer), keeps the passphrase once the server took it. The next sign-in shows **Unlock
with Face ID** first, and typing stays below it.

- iPhone: a Keychain item of this device only, readable after a Face ID or Touch ID check
  (`.biometryCurrentSet`). Android: encrypted with a key of the Android Keystore that opens
  only after a strong biometric check, each time.
- A new face or finger, biometrics turned off, or a check that fails (not one you cancel)
  delete it, and you type the passphrase again. So does a passphrase the server no longer
  takes, as after you changed it on the computer.
- **Sign out**, **Forget the passphrase** (System, This phone) and **Change the address**
  delete it too.
- It is never written to a log or sent anywhere but to the server, as when you type it.

## The screens

| Screen | When | What it says |
| ------ | ---- | ------------ |
| The address | no address is known | "Where is your Slackoff?", one box, **Connect** |
| Sign in | the server holds your own data | "Sign in", **Unlock with Face ID** where the passphrase is kept, the passphrase, the switch to keep it, **Sign in** |
| Nothing to show | the server never answered | "The server cannot be reached and nothing was saved on this device yet.", **Try again**, **Change the address** |
| Home | otherwise | "Waiting for you": the cards by who is asking, each with its buttons |
| Projects | from the bar at the bottom | your starred projects (all of them while none is starred): what each is about, how many tasks wait for you, how far it is; **All projects** leads to the rest, each with its star |
| A project | from Projects | what it is about and when it is due; its tasks as a **Board** (by stage, one stage under the other), a **List** (by whose turn it is) or the **Overview** the assistant wrote; who you wait for, with **Remind**; the documents; **New task** in a bar at the bottom edge |
| A note | from a project's documents | what was written down, as text |
| A task | from a card or from a project | whose turn it is and what there is to do, the one button the page expects, the stages, the plan |
| Pull requests | from the bar at the bottom | your pull requests in groups: what fails or conflicts, what needs you, what is ready to merge, what waits for others |
| Review | from a card or from Pull requests | a colleague's pull request: what the assistant made of it, the code with your comments under its lines, and at the bottom edge the ways to send the review |
| A conversation | from a task, and the Assistant in the bar | what was said, day by day, and the box to write in at the bottom edge |
| Errors | from the line "3 errors this week" on Home | each error of the week once: how often and when, whether anybody reacted, your own mark on it |
| System | from the bar at the bottom | what is connected, the server, what runs on a schedule, the settings, and the address this phone reads |
| Settings | with your own data, from **Open Settings** on System | the tracker tasks are read from and how often, which of its states is which stage, where errors are read from, the work at night and the quiet hours |
| A whole file | from a file of the changes, or **All files** | the file as it is in the pull request, its changed lines green; the files of the project and where a name is used |
| Changes | from a pull request, a task's code or a card | the pull request in short, then its code with the comments under the lines they are about, and its **Tests** when a task holds it; what the page expects of you stands in a bar at its bottom edge |

Nothing floats over a page. The bar with the pages is the bottom edge of the screen, the
button a page expects stands inside the box that says why, and what is published under
your name (a reply, a comment, an approval, a merge) is asked about once more before it goes.

What you do is sent when you press and not before. The answer of the server is shown at
once; when it says no, its words stand at the bottom of the screen until you close them.

Home shows the blocks of the browser client in the order they have on a narrow screen:
**The assistant asks**, **My pull requests**, **Your review is asked**, **Colleagues ask**.
Above them stand the line about the assistant while it works, and, when the server went
away, "The server cannot be reached. You are looking at the last saved data." Data older
than fifteen minutes is called old and gets a **Refresh now** button. Pulling the page
down reads it again.

With your own data Home is one list, as in the browser: the tasks, the pull requests no
task holds and the reviews that wait for you. What the app has not read is not shown.

A conversation is asked for while its page is open: every few seconds while the assistant
works, seldom otherwise. A message you send shows at once, marked as on its way, until the
server has it.

The app stays fresh from the stream of events. A broken stream is opened again after five
seconds, then ten, up to a minute; with nothing heard for a minute the snapshot is asked
for.

## What is built

The aim is everything the browser client does, one page after another. Where things stand:

| In the browser client | On the phone |
| --------------------- | ------------ |
| Home, every card | iOS and Android |
| Home: answer a question (**Yes**, **No**, **Another answer**, **Ask me tomorrow**), **Copy** and **I sent it** on a message to send, the way from a card into its task | iOS and Android |
| Home: reply to a colleague in your own words or with a draft from the assistant, a reaction, a task made from a message, hiding a card (with **Undo**), merging and having a conflict fixed right on the card | iOS and Android |
| Home: the link to the original message, the look into the chat on demand | iOS and Android |
| Projects: the starred ones with how far they are, all of them with their stars; a project as a board, a list or the assistant's overview; its deadline, who you wait for and a reminder to them in your own words, the decisions of the week, the documents and notes; a new task in your own words | iOS and Android |
| A project: having the assistant write a document; its tasks newest first, each with when it last moved | iOS and Android |
| A task: whose turn it is, **Build this plan**, **Start with a plan**, the stages, the ticket in short, its code, the plan, decisions, what the assistant did | iOS and Android |
| A task: the chat about it | iOS and Android |
| A task: the whole ticket with its comments, changing the plan, closing the task, documents | iOS and Android |
| My pull requests, in groups by what they wait for | iOS and Android |
| The changes of a pull request: what it is, its checks, the code file by file, reviewers' comments and your own notes under their lines; publishing or dropping a drafted reply, replying yourself, asking the assistant to fix it; a comment or a note on a line; **Approve**, **Merge**, **Fix the conflict**, the command that publishes a local branch | iOS and Android |
| The changes: the tests one by one, asking for a review, a whole file, the link to the code host | iOS and Android |
| A colleague's pull request to review: the assistant's review and the questions to it, comments on lines kept until the review is sent, editing or dropping a draft, **Approve**, **Request changes**, the comments alone | iOS and Android |
| The assistant: the chat, a new chat, reading everything again, what runs and what waits (with **Stop** and **Remove**), tokens and limits, what was done in a day | iOS and Android |
| The assistant: choosing who answers and how hard it thinks, pictures and recordings sent with a message, skills, the question about a page asked from that page | iOS and Android |
| Errors: each one once with how often and when it was raised, who reacted, your mark (**On it**, **Checked**, **Hide**, **Show again**), the filters, the search by words, the links to the logs and to the alert | iOS and Android |
| System: changing the app by talking to the assistant, what is connected and signing in again, the server, cleaning long conversations, the schedule, how the assistant answers in your own words, the theme, switching between the test data and your own, signing out; with your own data the agent in use, the code hosts and what the app reads | iOS and Android |
| System: a token for a code host and disconnecting one, what the assistant knows about your work, short or detailed answers | iOS and Android |
| Settings (with the test data, filled with its samples): the tracker and its connector, how often it is read, which state is which stage, the sources of errors, the work at night and the quiet hours | iOS and Android |

The first set-up of your own data (the passphrase, what to connect) stays on the computer.

## Notifications

**Tell me when something new waits for me** (System, This phone) has the phone told when
something lands on the home page that waits for you: a question of the assistant, a plan
or a message waiting for your yes, a review asked of you, a pull request that needs you. It is off until you turn it on; the phone then asks
for permission to show notifications. Turning it off, signing out, forgetting the
passphrase or changing the address tells the server to forget the phone.

- The notification names only the kind of thing that waits ("A question waits for your
  answer"), never its title or anyone's words, so the lock screen shows nothing of your
  work. More than three at once become one: "5 new things wait for you".
- A tap opens that thing: the task, the pull request's changes, the review, or the home
  page.
- With your own data only a phone that signed in with the passphrase is told anything.
  The server gives each phone a key of its own (`POST /api/devices`), which it sends
  back as a bearer token to ask what waits (`GET /api/attention`) and to leave
  (`DELETE /api/devices`). The phones are kept in `devices.json` in the data folder.

There are two ways a phone hears of it:

1. **Pushes**, at once, when the server holds keys of **your own** Apple and Firebase
   accounts (below). The project ships with none: no key, team, Firebase project or
   signing of anyone else.
2. **A look of its own** without them: the phone asks the server now and then what waits
   and shows a notification itself. On Android every 15 minutes with a network
   (WorkManager); on the iPhone when iOS grants a background refresh, at the soonest after
   15 minutes and less often when you seldom open the app. Nothing more is needed for it,
   but the phone has to reach the server at the time (Tailscale, or the forwarded port).

The server looks for news every ten seconds and sends a push only for what is new since
it last looked; the first look after the start only takes note of what is there.

### Pushes to an iPhone (APNs)

You need an Apple developer account of your own; nothing of it goes into the repository.

1. In Xcode, Signing & Capabilities, choose **your** team and a bundle ID of yours if
   `com.vossforge.slackoff` is not available to you. The project declares the Push
   Notifications capability (`Slackoff/Slackoff.entitlements`, `aps-environment`) and
   leaves the team, the provisioning profile and the signing to you. Do not commit them.
2. In your account (Certificates, Identifiers & Profiles, Keys) make a key with **Apple
   Push Notifications service (APNs)**, download the `.p8` file once, and note its Key ID
   and your Team ID. Keep the file outside the repository (`*.p8` is ignored anyway).
3. Start the server with it:

   ```sh
   ./build/slackoff -apns-key ~/keys/AuthKey_XXXXXXXXXX.p8 -apns-key-id XXXXXXXXXX \
     -apns-team YYYYYYYYYY -apns-topic <your bundle ID>
   ```

   or with `SLACKOFF_APNS_KEY`, `SLACKOFF_APNS_KEY_ID`, `SLACKOFF_APNS_TEAM` and
   `SLACKOFF_APNS_TOPIC`. `-apns-topic` is the bundle ID the app is signed with
   (`com.vossforge.slackoff` unless you changed it).

A Debug build registers with Apple's sandbox, a Release build with production; the phone
tells the server which, and the server sends to the right one. The simulator gets no
pushes from Apple; it uses the look of its own.

### Pushes to Android (Firebase Cloud Messaging)

You need a Firebase project of your own; nothing of it goes into the repository.

1. In the Firebase console make a project, add an Android app with the package
   `com.vossforge.slackoff`, and download its `google-services.json` into
   `mobile/android/app/`. The file is ignored by git. With it the build takes in the
   module `fcm` (Firebase Messaging, read from Google's Maven repository); without it the
   module is left out and the app has no Firebase in it at all.
2. In Project settings, Service accounts, **Generate new private key**, and keep the
   `.json` file outside the repository. Start the server with it:

   ```sh
   ./build/slackoff -fcm-credentials ~/keys/my-project-firebase-adminsdk.json
   ```

   or with `SLACKOFF_FCM_CREDENTIALS`. The server signs in to Google with it and sends
   through the HTTP v1 API.

The push is a data message: the app shows it in its own channel, **Something new waits**,
which you can silence in the phone's settings.

### Signing is yours

The project builds and tests unsigned (`CODE_SIGNING_ALLOWED=NO`, debug builds on
Android) and names no team, provisioning profile, keystore, Apple key or Firebase project.
To put the app on your own phone, sign it yourself: your team in Xcode; on Android the
debug build is signed with the SDK's own debug key, and a release build needs a keystore
of yours, set up outside the repository. Nothing is uploaded to TestFlight or Google Play
from here.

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
`127.0.0.1` in the app: a simulator shares the computer's own addresses. An address and
a page can also be handed over at the start, which is how the pictures of the pages are
taken:

```sh
xcrun simctl launch booted com.vossforge.slackoff -serverAddress 127.0.0.1:7878
xcrun simctl launch booted com.vossforge.slackoff -page projects
xcrun simctl launch booted com.vossforge.slackoff -page projects -project checkout -projectView list
xcrun simctl launch booted com.vossforge.slackoff -page projects -project checkout -note guest-checkout-rules
xcrun simctl launch booted com.vossforge.slackoff -card chat:c4
xcrun simctl launch booted com.vossforge.slackoff -task LAN-232
xcrun simctl launch booted com.vossforge.slackoff -page pulls
xcrun simctl launch booted com.vossforge.slackoff -page pulls -changes 'lantern/web#388' -thread t1
xcrun simctl launch booted com.vossforge.slackoff -page pulls -review rr2
xcrun simctl launch booted com.vossforge.slackoff -page assistant
xcrun simctl launch booted com.vossforge.slackoff -chat LAN-204
xcrun simctl launch booted com.vossforge.slackoff -errors yes
xcrun simctl launch booted com.vossforge.slackoff -page system -systemPart Schedule
xcrun simctl launch booted com.vossforge.slackoff -page settings
xcrun simctl launch booted com.vossforge.slackoff -page pulls -changes 'lantern/web#388' -changesTab tests
xcrun simctl launch booted com.vossforge.slackoff -page pulls -changes 'lantern/web#388' -wholeFile <path>
xcrun simctl launch booted com.vossforge.slackoff -page pulls -changes 'lantern/web#388' -allFiles yes
xcrun simctl launch booted com.vossforge.slackoff -page pulls -changes 'lantern/web#388' -askReview yes
xcrun simctl launch booted com.vossforge.slackoff -page home -ask yes
xcrun simctl launch booted com.vossforge.slackoff -page projects -project checkout -writeDocument yes
xcrun simctl launch booted com.vossforge.slackoff -task LAN-204 -taskPart ticket
xcrun simctl launch booted com.vossforge.slackoff -page assistant -picker yes
```

For a real phone, choose your own development team in Xcode (Signing & Capabilities). The
project names none (see **Signing is yours** above).

The project file is made from `project.yml` with [XcodeGen](https://github.com/yonaskolb/XcodeGen)
(`xcodegen generate`); change that file, not the project. A new source file needs it run
once.

| Folder | What lives there |
| ------ | ---------------- |
| `Slackoff/Model` | the snapshot as the app reads it, time in words, each page as words (`HomePage`, `TaskPage`, `ProjectsPage`, `PullsPage`, `ChangesPage`, `ReviewPage`, `ChatPage`, `ErrorsPage`, `SystemPage`, `SettingsPage`, `CodePage`, `AskPanel`), what a button does (`Action`) |
| `Slackoff/Net` | the address and its two rules, the stream of events, the server's addresses |
| `Slackoff/Store.swift` | what the app knows and how it stays fresh |
| `Slackoff/Bell.swift` | the notifications: permission, the push token, the look in a background refresh, the tap that opens the item |
| `Slackoff/UI` | the screens; they only draw |
| `SlackoffTests` | each page's words against `../fixtures/snapshot.json` and `../fixtures/diff.json`, the store against a pretend server, the client against a real connection |

`fixtures/snapshot.json` is one answer of `api/snapshot` from the demo, and
`snapshot-own.json` one with your own data (invented, too: a tracker, two sources of errors, a
code host, what the assistant was given to know); `diff.json`,
`conversation.json`, `task.json` and `note.json` are one answer each of `api/diff`,
`api/conversation`, `api/task` and `api/note`. Both apps test against them, so a word
that differs from the browser client fails a test.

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

The app itself (`app`, Jetpack Compose) needs the Android SDK with the platform
`android-37.2`: Compose 2026.12 is compiled against it and asks the same of the app. It
runs on Android 8 (API 26) and newer.

```sh
cd mobile/android
gradle :app:assembleDebug                    # ANDROID_HOME names the SDK
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

To try it in the emulator, start the demo on the computer (`./build/slackoff -memory`),
hand the emulator the computer's port with `adb reverse tcp:7878 tcp:7878`, and type
`127.0.0.1` in the app, as on the iOS simulator. The address and a page can be handed
over at the start as on iOS, as extras of the intent:

```sh
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es serverAddress 127.0.0.1:7878
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page projects --es project checkout --es projectView list
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page projects --es project checkout --es note guest-checkout-rules
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es card chat:c4
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es task LAN-232
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page pulls --es changes 'lantern/web#388' --es thread t1
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page pulls --es review rr2
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es chat LAN-204
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es errors yes
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page system --es systemPart Schedule
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page settings
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page pulls --es changes 'lantern/web#388' --es changesTab tests
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page pulls --es changes 'lantern/web#388' --es allFiles yes
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page home --es ask yes
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es task LAN-204 --es taskPart ticket
adb shell am start -S -n com.vossforge.slackoff/.MainActivity --es page assistant --es picker yes
```

The other arguments of iOS (`wholeFile`, `askReview`, `writeDocument`, `taskPart plan` and
`close`) are extras of the same names.

| Folder | What lives there |
| ------ | ---------------- |
| `app/.../ui` | the screens; they only draw |
| `app/.../PhoneBell.kt` | the notifications themselves: the channel, the tap that opens the item, the look every 15 minutes |
| `fcm` | pushes from your own Firebase project; built only when `app/google-services.json` is there |
| `core/.../model` | the snapshot as the app reads it, time in words, each page as words (`HomePage`, `TaskPage`, `ProjectsPage`, `PullsPage`, `ChangesPage`, `ReviewPage`, `ChatPage`, `ErrorsPage`, `SystemPage`, `SettingsPage`, `CodePage`, `AskPanel`), what a button does (`Action`) |
| `core/.../net` | the address and its two rules, the stream of events, the server's addresses |
| `core/.../Store.kt` | what the app knows and how it stays fresh |
| `core/.../Bell.kt` | turning notifications on and off with the server, and what is new since the last look |
| `core/src/test` | the same tests as for iOS: each page's words against `../fixtures`, the store against a pretend server and a clock of its own, the client against a real connection |
