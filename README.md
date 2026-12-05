<h1 align="center">SlackOFF</h1>

<p align="center">
  <strong>Work less. Ship more.</strong><br>
  I was too lazy to do my job. So I automated it.
</p>

<p align="center">
  <a href="#try-it">Try it</a> ·
  <a href="docs/configuration.md">Configuration</a> ·
  <a href="docs/security.md">Security</a> ·
  <a href="docs/architecture.md">Architecture</a>
</p>

<p align="center">
  <img src="docs/pictures/tour.gif" width="100%" alt="A short walk: what waits for you, a plan to approve, a comment on a line and the agent's answer under it">
</p>

Slackoff is a local-first engineering workspace for Claude Code, Codex and Gemini. Your
agents plan, implement and review. You make decisions.

One workspace. No terminal babysitting. Agents never push. The final decision is yours.

## One inbox for what needs you

Know what needs you and what doesn't. The assistant's questions, your pull requests, the
reviews asked of you and the messages from colleagues, each with the button that answers
it.

<p align="center">
  <img src="docs/pictures/home.png" width="100%" alt="Home: what waits for you, by who is asking">
</p>

## Approve the plan, not every command

Plan → Build → Review. Every task runs in its own Git worktree and branch, so agents work
side by side. Claude reviews Codex. Codex reviews Claude.

<p align="center">
  <img src="docs/pictures/task.png" width="100%" alt="A task: the plan, the stages, and the conversation with the agent">
</p>

## Discuss the change where it is

Comment on a line of the diff. The assistant answers under it and fixes what you asked.
Pull requests from GitHub and GitLab sit in the same place, with their checks, reviews
and comments. Reply, review and merge on your click.

<p align="center">
  <img src="docs/pictures/changes.png" width="100%" alt="Changes: the diff, a comment under its line, and the agent's answer">
</p>

## And the rest

| | |
| --- | --- |
| **Reviews of colleagues** | The assistant drafts comments by line. You edit and post. |
| **Learns your repositories** | One button: it studies your code and what reviewers asked for, so its reviews follow your team's rules and bad patterns are not copied. |
| **Writes like you** | Messages and review comments read like a person wrote them, in your own manner. With Gemini installed, Gemini writes them. |
| **Persistent context** | Project knowledge, conversations and meeting notes. |
| **Smart model routing** | Different models for planning, implementation, review and summarisation. |
| **Skills** | Ask in the chat in your own words: what to do next, pull request status, the day's summary, drafts of messages and letters, proofreading, meeting records. |
| **Pictures, voice and video** | Attach them to any chat. Speech becomes text on your machine. |
| **Self-modifying workspace** | Want a feature? Ask the assistant to build it. |

## Try it

Requires Go 1.26+.

```sh
git clone https://github.com/vossforge/slackoff.git
cd slackoff
make build
./build/slackoff -memory
```

Open <http://127.0.0.1:7878>.

No credentials or agents required. The demo uses fictional data and simulated agents.
Nothing is persisted. The pictures and the recording on this page show that demo.

## Use it

Install and authenticate Claude Code or Codex, then:

```sh
./build/slackoff -repos ~/code
```

Add `-source .` to let the assistant change the app itself.

In Docker, with the agents, browsers and speech to text inside:

```sh
docker compose up -d --build
docker compose exec -it slackoff claude   # sign Claude Code in inside the container, once (then /login)
```

The agents in the container are not signed in until you do this; `claude` in a terminal of
your own machine does not reach them. The app listens on `127.0.0.1` only.
To open it from your laptop or phone, see
[Open it from your other devices](docs/configuration.md#open-it-from-your-other-devices).

## Principles

- Local-first. No Slackoff cloud, accounts or telemetry.
- Bring your own agents and models.
- Human approval before publishing.
- Plain Go, SQLite, HTML, CSS and JavaScript.
- Customisable workflows and readable agent instructions.

Local agents run with your user's permissions and communicate with their respective model
providers. Git worktrees are not security sandboxes.

## Documentation

- [Configuration](docs/configuration.md): the first start, flags, GitHub and GitLab,
  skills, notes, the container, and how to change the app.
- [Security](docs/security.md): what protects your data and what does not.
- [Architecture](docs/architecture.md): how the code is laid out.
- [Development](docs/development.md): tests, builds and releases.

## License

[MIT](LICENSE). Not affiliated with Slack.

Laziness is a design principle.
