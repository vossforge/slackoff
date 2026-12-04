# Architecture

One Go program with the browser client built in. The server decides; the client only
draws. The app's data folder holds one SQLite database, the notes you gave the assistant
and a folder per task.

| Folder                               | What lives there                                                                  |
| ------------------------------------ | --------------------------------------------------------------------------------- |
| `cmd/slackoff`                       | the program: flags, start-up                                                      |
| `internal/model`                     | the facts: tasks, pull requests, notes, questions                                 |
| `internal/rules`                     | whose turn it is, and why                                                         |
| `internal/action`                    | every button as a checked request                                                 |
| `internal/live`                      | your own data: connections, chats, the task flow                                  |
| `internal/mock`                      | the test data and its pretend assistant                                           |
| `internal/playbook`                  | the rules agents get, the skills, and which model does what                       |
| `internal/runner`                    | starts Claude Code, Codex or Gemini, reads what it did                            |
| `internal/repo`                      | git: repositories, a folder and branch per task, never a push                     |
| `internal/github`, `internal/gitlab` | your pull requests and review requests; replies, reviews and merges on your click |
| `internal/host`                      | what the two code hosts have in common                                            |
| `internal/media`                     | pictures, voice and video sent with a message; speech to text                     |
| `internal/knowledge`                 | the notes you gave the assistant: unpacked safely, indexed                        |
| `internal/store`                     | the database (SQLite)                                                             |
| `internal/vault`, `internal/auth`    | encryption of sign-ins, the passphrase and sessions                               |
| `internal/server`                    | HTTP API, live updates, cross-site protection                                     |
| `web/static`                         | the browser client: plain HTML, CSS and JavaScript, no build step                 |
| `docker`, `tools`                    | the container image; release archives and licence texts                           |

## How a task moves

1. You write a task on a project's page. The agent answers with a plan.
2. You press **Build this plan**. The agent works in the task's own git worktree and
   branch.
3. A second agent reviews the exact commit. Serious findings go back to the author once.
   Meanwhile the agent you talk to only reads and answers at once; long work runs in the
   background.
4. You read the diff, comment under a line if you want, and approve.
5. The app hands you the `git push` command. It pushes nothing itself.
6. Once the pull request is open, its checks, comments and reviews show up in the app.
   Replies, reviews and the merge go out from its buttons, on your click.

The test data (`-memory`) runs the same client against `internal/mock` instead of
`internal/live`. All example data is invented.
