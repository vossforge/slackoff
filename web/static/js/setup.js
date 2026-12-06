// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The first start: a short tour of what the app does, then the choice
// between an agent and the test data, and the set-up of one's own data.
import { h, link, clock } from "./dom.js";
import { state, act, changed, signIn, enter, notice } from "./store.js";
import { logo, source, command, fold, why, input, rail, choice, arrows } from "./parts.js";
import { knowledge } from "./knowing.js";

export const AGENTS = {
  "claude-code": {
    name: "Claude Code", install: "npm install -g @anthropic-ai/claude-code", signIn: "claude", signInHint: "then type /login and choose your Claude account",
    add: "claude mcp add", list: "claude mcp list", docs: "https://claude.com/claude-code",
  },
  codex: {
    name: "Codex", install: "npm install -g @openai/codex", signIn: "codex login", boxSignIn: "codex login --device-auth",
    add: "codex mcp add", list: "codex mcp list", docs: "https://developers.openai.com/codex/cli/",
  },
  // Google's agent: the Gemini CLI, or its newer program agy. On the page it takes a key from Google AI Studio.
  gemini: {
    name: "Gemini", install: "npm install -g @google/gemini-cli", signIn: "gemini", signInHint: "then choose Sign in with Google",
    docs: "https://github.com/google-gemini/gemini-cli", keyPage: "https://aistudio.google.com/apikey",
  },
};

/** What is connected inside the agent, and the part of the app each one switches on. */
export const CONNECTIONS = [
  ["Task tracker", "Linear, Jira, GitHub Issues", "Tasks and their stages."],
  ["Team chat", "Slack", "Messages and prepared replies."],
  ["Mail", "", "Letters that need your answer."],
  ["Calendar", "", "Meetings in the morning brief."],
  ["Documents and notes", "Notion, Google Drive, Confluence", "Project knowledge."],
  ["Error monitoring or logs", "Sentry, Datadog", "The Errors page."],
];

// What is typed into a secret field lives here, in memory only, until it is sent.
const typed = { pass: "", again: "" };

const visible = {}; // which passphrase fields show their text right now

/** A field for a secret. With reveal, a button next to it shows what was typed. */
export function secret(key, attrs = {}, reveal = false) {
  const field = h("input", { type: reveal && visible[key] ? "text" : "password", spellcheck: "false", autocapitalize: "off", autocorrect: "off", ...attrs, data: { key: "secret:" + key }, value: typed[key] || "", oninput: (e) => { typed[key] = e.target.value; } });
  if (!reveal) return field;
  return h("span", { class: "secret" }, field,
    h("button", { type: "button", class: "quiet", data: { key: "reveal:" + key }, "aria-pressed": String(!!visible[key]), onclick: () => { visible[key] = !visible[key]; changed(); } }, visible[key] ? "Hide" : "Show"));
}

function forget() {
  typed.pass = typed.again = "";
  delete visible.pass; delete visible.again;
}


/** Where connectors are switched on for a Claude account; Claude Code signed in with it has them too. */
export const CLAUDE_CONNECTORS = "https://claude.ai/settings/connectors";

/** The service of compose.yaml the app runs in. */
const SERVICE = "slackoff";

/** An agent's command as it is typed where the app runs: in its container, through docker compose. */
export function inBox(cmd) {
  return state.snap?.setup?.container ? `docker compose exec -it ${SERVICE} ${cmd}` : cmd;
}

/** The command that signs an agent in where the app runs. */
export function signInCommand(id) {
  const a = AGENTS[id];
  return state.snap?.setup?.container ? inBox(a.boxSignIn || a.signIn) : a.signIn;
}

/** Folded away: the commands for a terminal, for those who want them. Plain steps stay in view. */
export function forTerminal(key, summary, body) {
  return fold(key, summary, body, "for-terminal");
}

/** How to get an agent onto this machine. The commands are the agents' own and may change with them. */
export function agentHelp(id) {
  const a = AGENTS[id];
  return h("div", {},
    h("ol", { class: "steps-list" },
      h("li", {}, "Install it as ", link(a.docs, "its own guide"), " says, and sign in once."),
      h("li", {}, "Come back here and check again.")),
    forTerminal("agent-commands:" + id, "The commands for a terminal", () => h("div", {},
      a.install ? [h("p", { class: "muted small" }, "Install it:"), command(a.install)] : null,
      h("p", { class: "muted small" }, "Sign in once:"), command(signInCommand(id)))));
}

/**
 * What keeps an agent from working, as its last run said: one short warning line with what to do, and the
 * provider's usage or billing page where that helps. Nothing while all is fine, once a limit has reset, or when
 * "Not signed in" says it already.
 */
export function planLine(e) {
  const p = e?.plan;
  if (!p || (p.kind === "signin" && e.signed === "none")) return null;
  if (p.until && new Date(p.until) <= new Date()) return null;
  return h("p", { class: "warn small" }, h("span", { class: "state-missing", "aria-hidden": "true" }, "! "),
    planState(p) + ". " + p.fix, p.link ? [" ", link(p.link, (p.label || "Open") + " ↗")] : null);
}

/** The state in a few words, for anywhere else: "Usage limit until 14:00". */
export function planState(p) {
  return p.say + (p.until ? " until " + clock(p.until) : "");
}

/** How the agent is signed in, folded away: most people are signed in already. */
function signInHelp(id) {
  const a = AGENTS[id], boxed = !!state.snap?.setup?.container;
  return forTerminal("agent-signin:" + id, "Not signed in yet? How to sign in", () => h("div", {},
    h("p", { class: "muted small" }, boxed
      ? `It signs in inside the app's container, once: run this in a terminal on your computer, in the folder with compose.yaml${a.signInHint ? ", " + a.signInHint : ""}.`
      : `Run it once in a terminal and sign in${a.signInHint ? " (" + a.signInHint + ")" : ""}.`),
    command(signInCommand(id))));
}

const PLUG = { connected: ["Connected", "ok"], "sign-in": ["Needs a sign-in", "expiring"], failed: ["Not answering", "missing"], off: ["Switched off", "missing"] };
const SIGNED = {
  "claude.ai": ["ok", "Signed in"],
  yes: ["ok", "Signed in"],
  other: ["missing", "API key: no claude.ai connectors"],
  none: ["missing", "Not signed in"],
};

const signing = {}; // which sign-in is being started or answered right now, so its button waits

/**
 * Starts an agent's sign-in on a click and, where the browser lets it, opens its sign-in page in the same click:
 * an empty tab opens at once, inside the click (a tab opened after waiting for the server would be blocked),
 * and goes to the sign-in page when the link arrives. Without a link the tab closes, and the page says why.
 * The link stays on the page too, for a browser that blocks the tab.
 */
function startSignIn(id) {
  return () => {
    if (signing[id]) return;
    let tab = null;
    try { tab = window.open("", "_blank"); } catch { tab = null; }
    if (tab) {
      try { tab.opener = null; tab.document.title = "Signing in…"; tab.document.body.textContent = "Starting the sign-in… This tab goes to the sign-in page in a moment."; } catch { /* the tab still works */ }
    }
    signing[id] = "start";
    changed();
    (async () => {
      const ok = await act({ type: "setup.signin", id }, undefined, 30000);
      delete signing[id];
      changed();
      const s = state.snap?.setup?.signIn;
      const link = ok && s?.engine === id && s.running && s.link?.startsWith("https://") ? s.link : "";
      if (!tab || tab.closed) return;
      if (link) tab.location.replace(link);
      else tab.close();
    })();
  };
}

/** Why the last sign-in ended without success, and what to do next. */
function signInProblem(s) {
  if (!s?.problem) return null;
  return h("div", { role: "alert" }, h("p", { class: "small warn" }, s.problem),
    h("p", { class: "small muted" }, "Press the button to try again, or sign in from a terminal (below)."));
}

/** Sign an agent in from the page; the terminal way stays folded away. */
export function signInBox(id, { quiet = false } = {}) {
  const go = quiet ? "" : "primary"; // an agent the app does not use gets a plain button
  if (id === "codex") return codexSignIn(id, go);
  if (id === "gemini") return geminiKey(id, go);
  if (id !== "claude-code") return signInSteps(id);
  return claudeSignIn(id, go);
}

/** Claude Code: the app starts its sign-in, shows the claude.ai page as a button and hands it the code that page shows. */
function claudeSignIn(id, go = "primary") {
  const s = state.snap?.setup?.signIn?.engine === id ? state.snap.setup.signIn : null;
  const busy = (what, act_) => async () => { if (signing[id]) return; signing[id] = what; changed(); await act_(); delete signing[id]; changed(); };
  const start = startSignIn(id);
  const cancel = busy("cancel", () => act({ type: "setup.signin.cancel" }));
  const send = (e) => {
    e.preventDefault();
    const code = (typed["signin-code"] || "").trim();
    if (!code) return;
    delete typed["signin-code"]; // sent once, then forgotten here whatever the answer is
    busy("code", () => act({ type: "setup.signin.code", secret: code }, undefined, 30000))();
  };
  const terminal = forTerminal("signin-terminal:" + id, "For advanced users: sign in from a terminal", () => signInSteps(id));
  if (!s?.running) {
    return h("div", { class: "signin" },
      signInProblem(s),
      h("div", { class: "row" }, h("button", { class: go, disabled: !!signing[id], onclick: start }, signing[id] === "start" ? "Starting…" : "Sign in with claude.ai")),
      terminal);
  }
  if (!s.link) {
    return h("div", { class: "signin" }, h("p", { class: "small muted" }, "Starting the sign-in…"),
      h("div", { class: "row" }, h("button", { class: "quiet", onclick: cancel }, "Cancel")));
  }
  if (s.sent) {
    return h("div", { class: "signin" }, h("p", { class: "small muted", role: "status" }, "Checking the code…"));
  }
  return h("div", { class: "signin" },
    h("p", { class: "small" }, "1. Open claude.ai and allow access with your Claude account."),
    h("div", { class: "row" }, link(s.link, "Open claude.ai to sign in", { class: "button primary" })),
    h("p", { class: "small" }, "2. Copy the code it shows and paste it here:"),
    h("form", { class: "token", onsubmit: send },
      h("div", { class: "row" }, h("div", { class: "grow" }, secret("signin-code", { placeholder: "Code from claude.ai", autocomplete: "off", "aria-label": "Code from claude.ai" })),
        h("button", { class: "primary", disabled: !!signing[id] }, "Send"),
        h("button", { type: "button", class: "quiet", onclick: cancel }, "Cancel"))));
}

/** Codex: the app starts its sign-in with a device code, shows the OpenAI page as a button and the code to type there, and waits. */
function codexSignIn(id, go = "primary") {
  const s = state.snap?.setup?.signIn?.engine === id ? state.snap.setup.signIn : null;
  const busy = (what, act_) => async () => { if (signing[id]) return; signing[id] = what; changed(); await act_(); delete signing[id]; changed(); };
  const start = startSignIn(id);
  const cancel = busy("cancel", () => act({ type: "setup.signin.cancel" }));
  const terminal = forTerminal("signin-terminal:" + id, "For advanced users: sign in from a terminal", () => signInSteps(id));
  if (!s?.running) {
    return h("div", { class: "signin" },
      signInProblem(s),
      h("div", { class: "row" }, h("button", { class: go, disabled: !!signing[id], onclick: start }, signing[id] === "start" ? "Starting…" : "Sign in with ChatGPT")),
      terminal);
  }
  if (!s.link || !s.device) {
    return h("div", { class: "signin" }, h("p", { class: "small muted" }, "Starting the sign-in…"),
      h("div", { class: "row" }, h("button", { class: "quiet", onclick: cancel }, "Cancel")));
  }
  return h("div", { class: "signin" },
    h("p", { class: "small" }, "1. Open the OpenAI page and sign in with your ChatGPT account."),
    h("div", { class: "row" }, link(s.link, "Open the OpenAI page", { class: "button primary" })),
    h("p", { class: "small" }, "2. Type this code there:"),
    h("p", { class: "device-code" }, h("code", {}, s.device)),
    h("p", { class: "small muted", role: "status" }, "Waiting for you to finish there…"),
    h("div", { class: "row" }, h("button", { class: "quiet", onclick: cancel }, "Cancel")));
}

/** Gemini: a key from Google AI Studio, checked with Google and kept sealed. Its Google sign-in works only in a terminal. */
function geminiKey(id, go = "primary") {
  const a = AGENTS[id], e = state.snap?.setup?.engines?.find((x) => x.id === id);
  const busy = (what, act_) => async () => { if (signing[id]) return; signing[id] = what; changed(); await act_(); delete signing[id]; changed(); };
  const terminal = forTerminal("signin-terminal:" + id, "For advanced users: sign in with Google in a terminal", () => signInSteps(id));
  if (e?.keySaved) {
    return h("div", { class: "signin" },
      h("p", { class: "small" }, "A key from Google AI Studio is saved."),
      h("div", { class: "row" }, h("button", { class: "quiet", disabled: !!signing[id], onclick: busy("remove", () => act({ type: "setup.agentkey.remove", id })) }, signing[id] === "remove" ? "Removing…" : "Remove the key")));
  }
  const save = (ev) => {
    ev.preventDefault();
    const key = (typed["agent-key:" + id] || "").trim();
    if (!key) return;
    busy("save", async () => { if (await act({ type: "setup.agentkey", id, secret: key }, undefined, 30000)) delete typed["agent-key:" + id]; })();
  };
  return h("div", { class: "signin" },
    h("p", { class: "small" }, "1. Get a key on Google AI Studio."),
    h("div", { class: "row" }, link(a.keyPage, "Open Google AI Studio", { class: "button" })),
    h("p", { class: "small" }, "2. Paste it here. It is kept encrypted."),
    h("form", { class: "token", onsubmit: save },
      h("div", { class: "row" }, h("div", { class: "grow" }, secret("agent-key:" + id, { placeholder: "Gemini API key", autocomplete: "off", "aria-label": "Gemini API key" })),
        h("button", { class: go, disabled: !!signing[id] }, signing[id] === "save" ? "Checking…" : "Save"))),
    terminal);
}

/** How to sign in from a terminal: the command, and what to choose inside it. */
function signInSteps(id) {
  const a = AGENTS[id], boxed = !!state.snap?.setup?.container;
  return h("div", {},
    h("p", { class: "small" }, (boxed ? "In a terminal, in the folder with compose.yaml, run" : "In a terminal, run") + (a?.signInHint ? ", " + a.signInHint + ":" : ":")),
    command(signInCommand(id)));
}

/** Whether the agent is signed in and every connector it lists is connected: Settings then folds them into one line. */
export function plugsFine(p) {
  return !!p && !p.checking && !p.problem && (p.signed === "claude.ai" || p.signed === "yes") && p.list.length > 0 && p.list.every((c) => c.state === "connected");
}

/**
 * What the chosen agent has now: how it is signed in, and each connector it lists with its state.
 * calm: when some connectors do not work, only those are open and the ones that work are folded.
 */
export function agentPlugs(id, calm = false) {
  const p = state.snap?.setup?.plugs;
  if (!p || (id && p.engine !== id)) return null;
  const name = AGENTS[p.engine]?.name || "The agent";
  const signed = SIGNED[p.signed];
  const looking = p.checking && !p.checked;
  const again = h("div", { class: "row" }, h("button", { disabled: p.checking, onclick: () => act({ type: "setup.connectors" }) }, p.checking ? "Looking…" : "Check again"));
  if (p.signed === "none") {
    return h("div", { class: "agent-plugs" },
      h("p", { class: "small" }, h("strong", { class: "state-missing" }, name + ": "), signed[1]),
      signInBox(p.engine), again);
  }
  return h("div", { class: "agent-plugs" },
    h("p", { class: "small" }, h("strong", {}, "Connectors"), looking ? h("span", { class: "muted" }, " · looking…") : null),
    signed ? h("p", { class: "small" }, h("strong", { class: "state-" + signed[0] }, name + ": "), signed[1]) : null,
    p.problem ? h("p", { class: "small warn" }, p.problem) : null,
    p.list.length ? plugList(calm ? p.list.filter((c) => c.state !== "connected") : p.list) : (looking ? null : h("p", { class: "small muted" }, "None")),
    calm && p.list.some((c) => c.state !== "connected") && p.list.some((c) => c.state === "connected")
      ? fold("plugs:ok", `${p.list.filter((c) => c.state === "connected").length} connected ✓`, () => plugList(p.list.filter((c) => c.state === "connected")), "quiet-fold") : null,
    p.note ? h("p", { class: "small" }, p.note) : null,
    p.signed === "other" ? signInBox(p.engine) : null,
    again);
}

function plugList(list) {
  return h("ul", { class: "plain small" }, list.map((c) => {
    const [word, tone] = PLUG[c.state] || ["Listed", ""];
    return h("li", { class: "line-item" }, h("span", { class: "dot state-" + (tone || "ok") }), " ",
      c.claudeAI ? c.name.replace(/^claude\.ai /, "") : c.name, c.claudeAI ? h("span", { class: "muted" }, " · from claude.ai") : null,
      " · ", h("strong", { class: tone ? "state-" + tone : "" }, word));
  }));
}

export function connectionsList(id) {
  const a = AGENTS[id] || AGENTS["claude-code"], claude = id !== "codex", boxed = !!state.snap?.setup?.container;
  return h("div", {},
    claude
      ? h("p", {}, link(CLAUDE_CONNECTORS, "Connectors on claude.ai", { class: "button" }))
      : h("p", {}, link(a.docs, "Codex guide", { class: "button" })),
    agentPlugs(id),
    fold("connections:" + (claude ? "claude" : "codex"), "What each one is for", () => h("div", {},
      claude ? h("p", { class: "muted small" }, "Switch them on at claude.ai; Claude Code signed in with the same account gets them.") : null,
      h("ul", { class: "plain small" }, CONNECTIONS.map(([name, examples, unlocks]) =>
        h("li", { class: "line-item" }, h("strong", {}, name), examples ? h("span", { class: "muted" }, " · " + examples) : null, " — ", unlocks))),
      h("p", { class: "muted small" }, "GitHub, GitLab and YouTrack are connected in Settings, with a token."))),
    forTerminal("connect-commands:" + (claude ? "claude" : "codex"), "For advanced users: add a connector by hand" + (boxed ? " in Docker" : ""), () => h("div", {},
      h("p", { class: "muted small" }, boxed ? "In the app's container, from a terminal on your computer in the folder with compose.yaml. Add a connector, then see what is connected:"
        : "Add a connector in a terminal, then see what is connected:"),
      command(inBox(a.add)), command(inBox(a.list)),
      claude ? h("p", { class: "muted small" }, "Inside Claude Code, typing /mcp shows the connectors and signs you in to them" + (boxed ? `; start it with ${inBox("claude")}.` : ".")) : null)));
}

const small = (...text) => h("p", { class: "muted small" }, text);
const b = (text) => h("strong", {}, text);
const KEPT = " Everything works right after you connect. The app keeps the token encrypted and never shows it again.";
const withIt = (writes, readOnly) => "It reads your pull requests and the reviews asked of you. It writes only when you click and confirm: " + writes + " No agent can use the token. " + readOnly;

// The page of a GitLab where its tokens are made, for the address typed so far.
function gitlabTokens(typed) {
  const at = (typed || "").trim().replace(/\/+$/, "") || "gitlab.com";
  return /^(https:\/\/)?[a-z0-9.-]+(:\d+)?(\/[\w./-]*)?$/i.test(at) ? (at.startsWith("https://") ? at : "https://" + at) + "/-/user_settings/personal_access_tokens" : null;
}

// What each code host asks for, and how its token is made.
const CODE_HOSTS = {
  github: {
    // the steps follow GitHub's page for a fine-grained token, field by field, in its words
    how: () => h("div", { class: "token-help" },
      h("ol", { class: "steps-list small" },
        h("li", {}, "Open ", link("https://github.com/settings/personal-access-tokens", "GitHub's token page"), " and click ", b("Generate new token"), "."),
        h("li", {}, b("Token name"), ": anything, for example slackoff. ", b("Expiration"), ": for example 90 days."),
        h("li", {}, b("Resource owner"), ": your account, or the organisation that owns the repositories.",
          h("span", { class: "muted" }, " An organisation may have to approve the token first: until then it shows as pending there, and its repositories stay hidden.")),
        h("li", {}, b("Repository access"), ": ", b("Only select repositories"), ", then pick the ones you work in."),
        h("li", {}, b("Repository permissions"), ": ", b("Pull requests"), " → Read and write; ", b("Contents"), " → Read and write; ", b("Commit statuses"), " → Read-only. ",
          b("Metadata"), " turns on by itself. Leave everything else at No access."),
        h("li", {}, "Click ", b("Generate token"), ", copy it and paste it here.")),
      small("Only want Slackoff to read? Set Pull requests and Contents to Read-only: it then can't comment or merge." + KEPT)),
    more: () => [
      fold("token-writes:github", "What the app does with it", () => small(withIt("a reply, a comment, a review, a request for reviewers (these need Pull requests, read and write) or a merge (this needs Contents, read and write).",
        "With a token that may only read, everything is still shown, and each button says what the token lacks."))),
      fold("token-checks", "Checks in private repositories, and classic tokens", () => small(
        "A fine-grained token can't read the single checks of a private repository: they show as “checks not readable”. A classic token with the repo scope reads them and does everything above. ",
        "If your organisation uses single sign-on, click Configure SSO, then Authorize next to a classic token once it is made."))],
  },
  gitlab: {
    // the steps follow GitLab's page for a personal access token, in its words
    how: (typed) => { const page = gitlabTokens(typed); return h("div", { class: "token-help" },
      h("ol", { class: "steps-list small" },
        h("li", {}, "Open ", page ? link(page, "GitLab's token page") : "your GitLab's Edit profile, Access tokens,", " and click ", b("Add new token"), "."),
        h("li", {}, b("Token name"), ": anything, for example slackoff. ", b("Expiration date"), ": for example 90 days ahead."),
        h("li", {}, b("Select scopes"), ": ", b("api"), ". Nothing else."),
        h("li", {}, "Click ", b("Create personal access token"), ", copy it and paste it here.")),
      small("Only want Slackoff to read? Pick read_api instead of api: it then can't comment or merge." + KEPT)); },
    more: () => [
      fold("token-writes:gitlab", "What the app does with it", () => small(withIt("a reply, a comment, a review, a request for reviewers or a merge. All of these need the api scope.",
        "With the read_api scope alone everything is still shown, and each button says what the token lacks. Merge requests are shown here as pull requests."))),
      fold("token-address", "Which address to type", () => small(
        "The one you see in the browser when you open your company's GitLab, up to the first slash. Leave the field empty for gitlab.com. The token is sent to that address and nowhere else."))],
  },
};

// The page of a YouTrack where its permanent tokens are made, for the address typed so far.
function youtrackTokens(typed) {
  const at = (typed || "").trim().replace(/\/+$/, "");
  return /^(https:\/\/)?[a-z0-9.-]+(:\d+)?(\/[\w./-]*)?$/i.test(at) ? (at.startsWith("https://") ? at : "https://" + at) + "/users/me?tab=account-security" : null;
}

// The trackers the app reads itself, with an address and a token: not code hosts, and not through the agent.
const TOKEN_TRACKERS = {
  youtrack: {
    placeholder: "example.youtrack.cloud",
    // the steps follow YouTrack's profile page, in its words
    how: (typed) => { const page = youtrackTokens(typed); return h("div", { class: "token-help" },
      h("ol", { class: "steps-list small" },
        h("li", {}, b("Address"), ": the one you see in the browser when you open your YouTrack, such as example.youtrack.cloud."),
        h("li", {}, "Open ", page ? link(page, "your profile's Account security") : "your YouTrack profile, Account security,", " and click ", b("New token"), "."),
        h("li", {}, b("Name"), ": anything, for example slackoff. ", b("Scope"), ": YouTrack."),
        h("li", {}, "Click ", b("Create"), ", copy the token and paste it here.")),
      small("Slackoff only reads: your open issues in the projects you pick, and the list of projects. It never changes anything in YouTrack." + KEPT)); },
    more: () => [
      fold("token-address:youtrack", "Which address to type", () => small(
        "The address of your YouTrack, with its path if it has one (https://example.com/youtrack). Only https is accepted. The token is sent to that address and nowhere else."))],
  },
};

/** Whether a connection is a code host connected here, with a token. */
export const isCodeHost = (access) => !!CODE_HOSTS[access.id];

/** The form that connects one code host, or a tracker read with a token: its token and, where it has an address of its own, the address. done runs once it accepted the token. */
export function tokenForm(access, done) {
  const host = CODE_HOSTS[access.id] || TOKEN_TRACKERS[access.id], key = "token:" + access.id, place = "address:" + access.id;
  const known = (access.address || "").replace(/^https:\/\//, "");
  const submit = async (e) => {
    e.preventDefault();
    const token = (typed[key] || "").trim();
    if (!token) return;
    delete typed[key]; // sent once, then forgotten here whatever the answer is
    const address = access.asks === "address" ? (state.drafts[place] ?? known).trim() : "";
    if (await act({ type: "integration.connect", id: access.id, secret: token, address }, access.name + " is connected")) {
      delete state.drafts[place]; done?.();
      // nothing of GitHub is read before the owner picks: the picker comes next, not a Home full of others' repositories
      const picked = (state.snap?.setup?.picks?.repos?.items || []).some((r) => r.state === "working");
      if (access.id === "github" && !picked) location.hash = "#/settings/scope?at=repos";
      // the same for YouTrack: its projects are picked before any issue is read
      const projects = (state.snap?.setup?.picks?.projects?.items || []).some((p) => p.state === "working");
      if (access.id === "youtrack" && !projects) location.hash = "#/settings/scope?at=projects";
    }
    changed();
  };
  return h("form", { class: "token", onsubmit: submit },
    access.asks === "address" ? h("label", {}, "Address",
      input(place, { type: "text", value: known, placeholder: host.placeholder || "gitlab.com", maxlength: "200", autocomplete: "off", spellcheck: "false", autocapitalize: "off", oninput: changed }, "input")) : null,
    h("div", { class: "row" }, h("div", { class: "grow" }, secret(key, { placeholder: `Paste a ${access.name} token`, autocomplete: "off", "aria-label": access.name + " token" })),
      h("button", { class: "primary" }, "Connect " + access.name)),
    host.how(state.drafts[place] ?? known), host.more());
}

// --- the tour ---

const fake = (text, quiet) => h("span", { class: "fake-button" + (quiet ? " quiet" : "") }, text);
// One line of the Home page in small: where it came from, what it is, what you can do.
const mini = (n, kind, who, text, extra, buttons) => h("div", { class: "mini in-" + n }, source(kind),
  h("div", { class: "grow" }, h("strong", {}, who), h("span", { class: "muted" }, text), extra), h("div", { class: "mini-actions" }, buttons));

const PACE = 0.028; // seconds a letter takes to be typed

/** Words that are typed before the eyes: letter after letter, line after line, starting `after` seconds in. */
function typing(text, after) {
  return h("span", { class: "typing" }, [...text].map((letter, i) => {
    const el = h("span", {}, letter);
    el.style.animationDelay = (after + i * PACE).toFixed(2) + "s"; // set from the script: the page allows no inline styles
    return el;
  }));
}

const SCENES = [
  {
    title: "Everything you need, on one screen",
    text: "Pull requests, messages from colleagues with a reply already prepared, and the assistant's questions come together on one page. Each has its button right there: read, send, answer.",
    art: () => h("div", { class: "art art-list", "aria-hidden": "true" },
      mini(1, "pr", "Pull request · checks passed", "Pay without finding the wallet", null, fake("See the changes")),
      mini(2, "chat", "Elif in #checkout", "How long for apartments? I won't hold you to it.",
        h("span", { class: "ready" }, "Reply ready: Two days. In the roadmap, write four."), fake("Send")),
      mini(3, "spark", "The assistant asks", "Count plurals as synonyms, or type them by hand?", null, [fake("Yes"), fake("No", true)])),
  },
  {
    title: "The assistant does the work, you decide",
    text: "A task goes from the ticket to the release in stages. The assistant plans, writes the code and checks it. Nothing moves on without your approval.",
    art: () => h("div", { class: "art art-track", "aria-hidden": "true" },
      rail(["Plan", "Code", "Checks", "Review", "Release"].map((w) => [w])),
      h("div", { class: "approve" }, h("span", { class: "muted" }, "Ready for you"), h("span", { class: "fake-button" }, "Approve"))),
  },
  {
    title: "Replies are ready before you ask",
    text: "For a reviewer's comment or a message in the team chat the assistant prepares an answer. You read it, change it if you like, and send it with one click. Nothing is sent by itself.",
    art: () => h("div", { class: "art art-reply", "aria-hidden": "true" },
      h("div", { class: "snippet in-1" }, h("span", { class: "num" }, "42"), h("code", {}, "for _, row := range rows {")),
      h("div", { class: "bubble them in-1" }, h("strong", {}, "Priya, reviewer"), h("span", {}, "An empty row makes normalise() fail here. Can we skip those first?")),
      h("div", { class: "bubble draft in-2" }, h("span", { class: "muted small" }, "Reply prepared by the assistant"),
        typing("Good catch. Empty rows are skipped before normalising now, and a test covers it.", 1.3)),
      h("div", { class: "send-row in-3" }, fake("Edit", true), fake("Send reply"))),
  },
  {
    title: "Work goes on while you are away",
    text: "Mark tasks for the night, or set jobs that repeat. In the morning a short brief says what was done and what needs you.",
    art: () => h("div", { class: "art art-night", "aria-hidden": "true" },
      h("div", { class: "sky" }, h("span", { class: "moon" }, "☾"), h("span", { class: "sun" }, "☀")),
      ["Fix the flaky upload test", "Update the changelog", "Rebase the settings branch"].map((t, i) => h("div", { class: "tick t" + i }, h("span", { class: "box" }, h("span", { class: "check" }, "✓")), t))),
  },
  {
    title: "Make it work the way you do",
    text: "Say in a chat what should look or work differently. The assistant changes the app itself, runs its tests and keeps the change on this machine.",
    // the app in small, a wish, the answer; the button is repainted when the answer comes
    art: () => h("div", { class: "art art-change", "aria-hidden": "true" },
      mini(1, "pr", "Pull request · checks passed", "Pay without finding the wallet", null, h("span", { class: "fake-button repaint" }, "See the changes")),
      h("div", { class: "bubble mine in-2" }, typing("Make the buttons pink", 1.3)),
      h("div", { class: "bubble them answer" }, h("strong", {}, "The assistant"), h("span", {}, "Done: the buttons are pink now. The tests pass, and the change is saved on this machine."))),
  },
];

function tour(f) {
  const scene = SCENES[f.scene], last = f.scene === SCENES.length - 1;
  const to = (n) => () => { f.scene = n; changed(); };
  return h("section", { class: "panel tour", "aria-live": "polite" },
    scene.art(),
    h("h1", {}, scene.title),
    h("p", { class: "lead" }, scene.text),
    h("div", { class: "dots", role: "tablist", "aria-label": "Tour", onkeydown: arrows }, SCENES.map((s, i) =>
      choice("tab", "tour", i, i === f.scene, false, { class: "dot-button", "aria-label": s.title, onclick: to(i) }))),
    h("div", { class: "row between" },
      h("button", { class: "quiet", onclick: () => { f.step = "choose"; changed(); } }, "Skip the tour"),
      h("div", { class: "row" },
        f.scene > 0 ? h("button", { onclick: to(f.scene - 1) }, "Back") : null,
        h("button", { class: "primary", autofocus: true, onclick: last ? () => { f.step = "choose"; changed(); } : to(f.scene + 1) }, last ? "Get started" : "Next"))));
}

// --- the choice and the set-up ---

async function goReal(f) {
  f.busy = true; changed();
  const ok = await act({ type: "mode.set", mode: "real" });
  f.busy = false;
  if (ok) {
    await enter();
    if (f.direct) { state.flow = null; location.hash = "#/"; } else f.step = "agent";
  }
  changed();
}

async function pick(f, agent) {
  f.agent = agent;
  if (!state.session.signedIn) { f.step = "pass"; f.error = ""; changed(); return; }
  await goReal(f);
}

async function showDemo() {
  if (!(await act({ type: "mode.set", mode: "demo" }))) return;
  await enter();
  state.flow = null;
  location.hash = "#/";
  changed();
}

function option(title, text, onclick, primary) {
  return h("button", { class: "option" + (primary ? " main" : ""), onclick }, h("strong", {}, title), h("span", { class: "muted" }, text));
}

function choose(f) {
  return h("section", { class: "panel" },
    h("h1", {}, "How do you want to start?"),
    h("p", { class: "lead" }, "Connect the coding agent your work will run on, or look around first."),
    h("div", { class: "options" },
      option("Connect Claude Code", "Your work runs on Claude Code on this machine.", () => pick(f, "claude-code")),
      option("Connect Codex", "Your work runs on Codex on this machine.", () => pick(f, "codex")),
      option("Look at the test data", "An invented project with everything working. Nothing leaves this machine.", showDemo)));
}

/** What is wrong with a passphrase that is being chosen, in words; nothing when it will do. */
function unfit(first) {
  return !first ? "" : typed.pass.length < 10 ? "Use at least 10 characters." : typed.pass !== typed.again ? "The two passphrases differ." : "";
}

/** The passphrase form above its buttons: one field to sign in, two to choose a new one. */
function passFields(first, error) {
  return [h("h1", {}, first ? "Choose a passphrase" : "Sign in"),
    h("p", { class: "lead" }, first ? "It protects your own data on this machine. Use at least 10 characters; a few words are easy to remember."
      : "Your own data on this machine is behind your passphrase."),
    h("label", {}, "Passphrase", secret("pass", { autocomplete: first ? "new-password" : "current-password", autofocus: true }, true)),
    first ? h("label", {}, "Once more", secret("again", { autocomplete: "new-password" }, true)) : null,
    error ? h("p", { class: "warn", role: "alert" }, error) : null];
}

/** What to do about a forgotten passphrase. */
function passHelp(first) {
  return h("p", { class: "muted small" }, first ? "It cannot be recovered. If you forget it, run the app once with -reset-login on this machine and choose a new one; your connections are kept."
    : "Forgot it? Run the app once with -reset-login on this machine, then choose a new one.");
}

function pass(f) {
  const first = !state.session.passphraseSet;
  const submit = async (e) => {
    e.preventDefault();
    if (f.busy) return;
    if (unfit(first)) { f.error = unfit(first); changed(); return; }
    f.busy = true; f.error = ""; changed();
    const problem = await signIn(typed.pass, first);
    f.busy = false;
    if (problem) { f.error = problem; changed(); return; }
    forget();
    await goReal(f);
  };
  return h("form", { class: "panel narrow", onsubmit: submit },
    passFields(first, f.error),
    h("div", { class: "row between" },
      f.direct ? h("button", { type: "button", class: "quiet", onclick: () => { forget(); state.flow = null; changed(); } }, "Cancel")
        : h("button", { type: "button", class: "quiet", onclick: () => { forget(); f.step = "choose"; changed(); } }, "Back"),
      h("button", { class: "primary", disabled: f.busy }, f.busy ? "One moment…" : first ? "Continue" : "Sign in")),
    passHelp(first));
}

function agent(f) {
  const a = AGENTS[f.agent], found = state.snap?.setup?.engines?.find((e) => e.id === f.agent);
  const boxed = !!state.snap?.setup?.container;
  const use = async () => {
    if (f.busy) return;
    f.busy = true; f.slow = false; changed();
    const slow = setTimeout(() => { if (f.busy) { f.slow = true; changed(); } }, 8000);
    const ok = await act({ type: "setup.engine", id: f.agent }, undefined, 30000);
    clearTimeout(slow);
    f.busy = f.slow = false;
    if (ok) f.step = state.snap?.setup?.reposMissing ? "repos" : "connect";
    changed();
  };
  const signed = found?.installed ? found.signed : "";
  const where = boxed ? " is in the app's container" : " is on this machine";
  const again = (primary) => h("button", { class: primary ? "primary" : "", disabled: found?.checking, onclick: () => act({ type: "integration.check" }) }, found?.checking ? "Looking…" : "Check again");
  const useIt = (primary, label) => h("button", { class: primary ? "primary" : "", autofocus: primary, disabled: f.busy, onclick: use }, f.busy ? "One moment…" : label);
  let body, buttons;
  if (!found?.installed) {
    body = [h("p", { class: "lead" }, a.name + ": not found"), agentHelp(f.agent)];
    buttons = again(true);
  } else if (signed === "none") {
    body = [h("p", { class: "lead" }, h("span", { class: "state-missing", "aria-hidden": "true" }, "! "), a.name + ": not signed in"), signInBox(f.agent)];
    buttons = h("div", { class: "row" }, useIt(false, "Continue anyway"), again(false));
  } else if (signed === "other") {
    body = [h("p", { class: "lead" }, h("span", { class: "ok" }, "✓ "), a.name + where + "."),
      h("p", { class: "muted" }, "API key sign-in: no claude.ai connectors"), signInBox(f.agent)];
    buttons = h("div", { class: "row" }, again(false), useIt(true, "Use " + a.name));
  } else {
    const ready = signed === "claude.ai" || signed === "yes";
    body = [h("p", { class: "lead" }, h("span", { class: "ok", "aria-hidden": "true" }, "✓ "), a.name + (ready ? ": signed in" : ": found")),
      found.checking && !signed ? h("p", { class: "muted" }, "Looking…") : null,
      why("agent-found:" + f.agent, a.name + where + (found.version ? ", version " + found.version : "") + "."),
      ready ? null : signInHelp(f.agent)];
    buttons = useIt(true, "Use " + a.name);
  }
  return h("section", { class: "panel" },
    h("h1", {}, "Connect " + a.name),
    body,
    f.slow ? h("p", { class: "muted", role: "status" }, "Still waiting for the server…") : null,
    h("div", { class: "row between" },
      h("button", { class: "quiet", disabled: f.busy, onclick: () => { f.step = "choose"; changed(); } }, "Back"),
      buttons));
}

async function finish() {
  if (!(await act({ type: "setup.finish" }))) return;
  await enter();
  state.flow = null;
  location.hash = "#/";
  changed();
}

/** The last step, and one that can be skipped: the owner's own notes for the assistant. */
function know(f) {
  const given = state.snap?.knowledge?.archives?.length > 0;
  return h("section", { class: "panel" },
    h("h1", {}, "Your notes"),
    h("p", { class: "lead" }, "Optional. You can add them later on the Assistant page."),
    knowledge(),
    h("div", { class: "row between" },
      h("button", { class: "quiet", onclick: () => { f.step = "connect"; changed(); } }, "Back"),
      h("button", { class: given ? "primary" : "", onclick: finish }, given ? "Finish" : "Skip and finish")));
}

/**
 * Where the owner's repositories are, asked once when there is no folder with them. In the container the folder is mounted in compose.yaml,
 * so the step shows the line to add; on a machine of its own the folder is named here and used at once. It can be left for later: the pages
 * that need it say so.
 */
function repos(f) {
  const boxed = !!state.snap?.setup?.container, key = "reposPath", path = (state.drafts[key] || "").trim();
  const next = () => { if (f.alone) state.flow = null; else f.step = "connect"; changed(); };
  const use = async () => { if (await act({ type: "setup.repos", text: path }, "Folder connected")) { delete state.drafts[key]; next(); } };
  return h("section", { class: "panel" },
    h("h1", {}, "Your repositories"),
    h("p", { class: "lead" }, "Tasks, conflict fixes and Study work in local clones of your repositories."),
    boxed
      ? [h("p", {}, "In compose.yaml, uncomment the line under “The folder with your repositories” and put the folder that holds your clones before the colon:"),
        command("- ~/code:/repos"), h("p", {}, "Then:"), command("docker compose up -d")]
      : [h("p", {}, "Where are they? The folder that holds your clones, or one clone."),
        input(key, { placeholder: "~/code", "aria-label": "The folder with your repositories", autofocus: true,
          onkeydown: (e) => { if (e.key === "Enter") { e.preventDefault(); use(); } } }, "input")],
    h("div", { class: "row between" },
      f.alone ? h("span") : h("button", { class: "quiet", onclick: () => { f.step = "agent"; changed(); } }, "Back"),
      h("div", { class: "row" },
        h("button", { class: boxed ? "primary" : "quiet", onclick: next }, boxed ? "Done" : "Later"),
        boxed ? null : h("button", { class: "primary", onclick: use }, "Use this folder"))));
}

function connect(f) {
  const a = AGENTS[f.agent];
  const next = () => { if (!state.snap?.knowledge) return finish(); f.step = "know"; changed(); };
  return h("section", { class: "panel" },
    h("h1", {}, "Your tools in " + a.name),
    h("p", { class: "lead" }, "What is not connected is not read."),
    connectionsList(f.agent),
    h("div", { class: "row between" },
      h("button", { class: "quiet", onclick: () => { f.step = state.snap?.setup?.reposMissing ? "repos" : "agent"; changed(); } }, "Back"),
      h("button", { class: "primary", autofocus: true, onclick: next }, state.snap?.knowledge ? "Continue" : "Finish")));
}

const STEPS = { tour, choose, pass, agent, repos, connect, know };

/** The whole screen while the tour or the set-up is open. */
export function flowScreen() {
  const f = state.flow;
  const canClose = state.session?.onboarded && state.snap;
  return h("div", { class: "stage" },
    h("header", { class: "stage-head" }, logo(state.snap?.app?.name || "Slackoff"),
      canClose ? h("button", { class: "quiet", onclick: () => { forget(); state.flow = null; changed(); } }, "Close") : null),
    (STEPS[f.step] || choose)(f));
}

/** Where a browser that has not finished the first start begins. */
export function firstFlow() {
  return state.session.mode === "real" ? { step: "choose" } : { step: "tour", scene: 0 };
}

/** From the demo: set up one's own data, or go back to it when that was done before. */
export function openOwnData() {
  const se = state.session;
  if (!se.passphraseSet) { state.flow = { step: "choose" }; changed(); return; }
  if (!se.signedIn) { state.flow = { step: "pass", direct: true }; changed(); return; }
  act({ type: "mode.set", mode: "real" }).then(async (ok) => {
    if (!ok) return;
    await enter();
    location.hash = "#/";
    changed();
  });
}

export function openTour() {
  state.flow = { step: "tour", scene: 0 };
  changed();
}

// --- the login on its own ---

const login = { busy: false, error: "" };

export function loginScreen() {
  const first = !state.session.passphraseSet; // forgotten with -reset-login: a new one is chosen here
  const submit = async (e) => {
    e.preventDefault();
    if (login.busy || !typed.pass) return;
    if (unfit(first)) { login.error = unfit(first); changed(); return; }
    login.busy = true; login.error = ""; changed();
    const problem = await signIn(typed.pass, first);
    login.busy = false;
    if (problem) { login.error = problem; changed(); return; }
    forget();
    await enter();
    changed();
  };
  return h("div", { class: "stage" },
    h("header", { class: "stage-head" }, logo(state.snap?.app?.name || "Slackoff")),
    h("form", { class: "panel narrow", onsubmit: submit },
      passFields(first, login.error),
      h("div", { class: "row end" }, h("button", { class: "primary", disabled: login.busy }, login.busy ? "One moment…" : first ? "Continue" : "Sign in")),
      passHelp(first)));
}
