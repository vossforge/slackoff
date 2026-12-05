# Security

Slackoff runs on your machine, for you alone. No cloud, no account, no telemetry.

## What protects your data

- Listens on `127.0.0.1` only and refuses a public address. For your laptop or phone, put
  it on your own private network, such as `tailscale serve` with `-allow-host`, never
  Tailscale Funnel or anything public.
- Requests from other sites are refused (`Host`, `Origin`, `Sec-Fetch-Site`), so a page in
  another tab cannot press your buttons.
- No fonts, scripts or trackers from anywhere else.
- Your data needs your passphrase (PBKDF2, 600,000 rounds; five wrong tries lock the login
  for a minute).
- Saved sign-ins are encrypted (AES-256-GCM), never shown, never logged. The key lives in
  the system keychain, or in `master.key` next to the database.
- The app's own nightly backup holds no secrets: no key, no saved token (not even
  encrypted), no passphrase and none of the agents' sign-ins. After a restore you connect
  the code hosts again and sign the agent in again.
- Notes you give the assistant stay as plain files in the data folder, readable by your
  user only. What the agent reads there goes to its provider, like anything you ask it.
- Pictures, voice messages and videos you attach are kept in the data folder. Speech is
  turned into text and videos into still pictures on this machine; no file is sent
  anywhere by the app. What the agent then looks at goes to its provider.
- Anything others can see happens only on your click: a reply, a review and a merge on
  GitHub or GitLab are sent by the app with your token, never by an agent. The app hands
  agents no token.
- Only the repositories and tracker projects you mark as **Working on** are read; every
  one starts unpicked. The one exception is a review asked of you or of your team: it
  shows from any repository you have not hidden. The list of repositories is read with your token by the app
  itself, and the token is never written into a page, a log or an error.

## What does not

- On your machine the agent runs with your user's rights, like in a terminal. A git
  worktree keeps tasks apart; it is not a sandbox.
- The agent talks to its own model provider. What it reads is sent there.
- The container is the stronger wall: it holds no key of yours and no way to push. See
  [Configuration](configuration.md#in-a-container).

## Who may publish what

- **Agents: nothing.** They never push, never open or merge a pull request, never post a
  comment or a review, and never type a password. Their results are local commits and
  drafts for you. The full rules are in `internal/playbook/rules`.
- **The app, on your click:** a reply, a comment, a review, a request for reviewers and a
  merge. Each has its own button, and the app sends it with your token when you press it.
- **You, by hand:** the push and the new pull request. Approving a change hands you the
  exact `git push` command; the app pushes nothing and opens no pull request.

## Reporting a problem

Found a security problem? Report it privately to the maintainer, not in a public issue.
