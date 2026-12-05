// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
)

// This file knows the trackers and the places of errors the app can read,
// and how each one's connector is added to the chosen agent. An MCP
// address is given only where it is the service's own published one;
// otherwise the owner is sent to the service's own guide.

// connector is how one service is connected inside an agent.
type connector struct {
	name    string // the name to add it under: slack
	service string // the service, in words: Slack
	url     string // its own MCP address, where known
	guide   string // where to find it otherwise, in words
}

var (
	plugAtlassian = connector{name: "atlassian", service: "Atlassian (Jira)", url: "https://mcp.atlassian.com/v1/mcp"}
	plugLinear    = connector{name: "linear", service: "Linear", url: "https://mcp.linear.app/mcp"}
	plugGitHub    = connector{name: "github", service: "GitHub", url: "https://api.githubcopilot.com/mcp/"}
	plugGitLab    = connector{name: "gitlab", service: "GitLab", guide: "GitLab's documentation says the address of its MCP server (look for “GitLab MCP server”)"}
	plugYouTrack  = connector{name: "youtrack", service: "YouTrack", guide: "YouTrack's documentation says the address of its MCP server (look for “YouTrack MCP server”)"}
	plugAsana     = connector{name: "asana", service: "Asana", url: "https://mcp.asana.com/v2/mcp"}
	plugClickUp   = connector{name: "clickup", service: "ClickUp", guide: "ClickUp's documentation says the address of its MCP server (look for “ClickUp MCP server”)"}
	plugTrello    = connector{name: "trello", service: "Trello", guide: "Trello has no MCP server of its own; take a Trello MCP server you trust and follow its guide"}
	plugSlack     = connector{name: "slack", service: "Slack", url: "https://mcp.slack.com/mcp"}
	plugSentry    = connector{name: "sentry", service: "Sentry", url: "https://mcp.sentry.dev/mcp"}
	plugPagerDuty = connector{name: "pagerduty", service: "PagerDuty", url: "https://mcp.pagerduty.com/mcp"}
	plugDatadog   = connector{name: "datadog", service: "Datadog", url: "https://mcp.datadoghq.com/api/unstable/mcp-server/mcp"}
	plugGrafana   = connector{name: "grafana", service: "Grafana", guide: "Grafana's guide to its MCP server, mcp-grafana, says how to run it with your Grafana's address and a service account token"}
	plugGCP       = connector{name: "gcp", service: "Google Cloud", guide: "Google Cloud's documentation says which of its MCP servers reads Cloud Logging and its address"}
)

// trackerKind is one tracker tasks can be read from.
type trackerKind struct {
	id, name string
	words    []string // a connector whose name holds one of these fits
	plug     connector
	stages   []model.StageRule // its usual states, by name
}

var trackerKinds = []trackerKind{
	{id: "jira", name: "Jira", words: []string{"jira", "atlassian"}, plug: plugAtlassian,
		stages: stageRules("In Progress", 1, "In Review", 3, "Code Review", 3, "Testing", 5, "QA", 5, "Done", 5)},
	{id: "linear", name: "Linear", words: []string{"linear"}, plug: plugLinear,
		stages: stageRules("In Progress", 1, "In Review", 3, "Done", 5)},
	{id: "github", name: "GitHub Issues", words: []string{"github"}, plug: plugGitHub,
		stages: stageRules("In Progress", 1, "In Review", 3, "Done", 5, "Closed", 5)},
	{id: "gitlab", name: "GitLab Issues", words: []string{"gitlab"}, plug: plugGitLab,
		stages: stageRules("Doing", 1, "In Progress", 1, "Review", 3, "Closed", 5)},
	{id: "youtrack", name: "YouTrack", words: []string{"youtrack"}, plug: plugYouTrack,
		stages: stageRules("In Progress", 1, "In Review", 3, "Fixed", 5, "Verified", 5)},
	{id: "asana", name: "Asana", words: []string{"asana"}, plug: plugAsana,
		stages: stageRules("In Progress", 1, "In Review", 3, "Done", 5)},
	{id: "clickup", name: "ClickUp", words: []string{"clickup"}, plug: plugClickUp,
		stages: stageRules("In Progress", 1, "Review", 3, "Complete", 5, "Closed", 5)},
	{id: "trello", name: "Trello", words: []string{"trello"}, plug: plugTrello,
		stages: stageRules("Doing", 1, "In Progress", 1, "Review", 3, "Done", 5)},
	{id: "other", name: "Another tracker",
		stages: stageRules("In Progress", 1, "In Review", 3, "Testing", 5, "Done", 5)},
}

func stageRules(pairs ...any) []model.StageRule {
	var out []model.StageRule
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, model.StageRule{State: pairs[i].(string), Stage: pairs[i+1].(int)})
	}
	return out
}

// trackerKindOf is the kind of tracker a setting names.
func trackerKindOf(id string) (trackerKind, bool) {
	if id == "agent" {
		id = "other"
	}
	for _, k := range trackerKinds {
		if k.id == id {
			return k, true
		}
	}
	return trackerKind{}, false
}

// alertKind is one kind of place errors are read from.
type alertKind struct {
	id, name         string
	what             string // in words, for the owner: "Sentry"
	place, placeHint string
	filter           bool
	words            []string
	plug             connector
}

var alertKinds = []alertKind{
	{id: "chat", name: "A chat channel", what: "team chat", place: "Channel", placeHint: "#alerts", words: chatFeed.words, plug: plugSlack},
	{id: "sentry", name: "Sentry", what: "Sentry", place: "Organization", placeHint: "acme, or acme/backend", words: []string{"sentry"}, plug: plugSentry},
	{id: "pagerduty", name: "PagerDuty", what: "PagerDuty", place: "Service", placeHint: "Empty for all your incidents", words: []string{"pagerduty"}, plug: plugPagerDuty},
	{id: "datadog", name: "Datadog", what: "Datadog", place: "Monitors", placeHint: "A tag such as team:payments, or empty for all", words: []string{"datadog"}, plug: plugDatadog},
	{id: "grafana", name: "Grafana", what: "Grafana", place: "Address", placeHint: "https://grafana.example.com", words: []string{"grafana"}, plug: plugGrafana},
	{id: "gcp", name: "Google Cloud Logging", what: "Google Cloud Logging", place: "Project", placeHint: "my-project-123", filter: true,
		words: []string{"gcp", "google cloud", "google-cloud", "gcloud", "cloud logging", "cloud-logging", "observability"}, plug: plugGCP},
	{id: "other", name: "Another source", what: "source for these errors"},
}

func alertKindOf(id string) alertKind {
	for _, k := range alertKinds {
		if k.id == id {
			return k
		}
	}
	return alertKinds[len(alertKinds)-1]
}

// named keeps the connectors the owner named: by the name given, or, with
// none given, those whose name the owner's words mention.
func named(names []string, name, about string) []string {
	var out []string
	name = strings.ToLower(strings.TrimSpace(name))
	text := " " + strings.ToLower(about) + " "
	for _, n := range names {
		low := strings.ToLower(n)
		if name != "" {
			if low == name {
				out = append(out, n)
			}
			continue
		}
		for _, w := range strings.FieldsFunc(low, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
			if len(w) >= 3 && w != "claude" && w != "mcp" && w != "server" && strings.Contains(text, w) {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

// gcloudRead is the one command a read of Cloud Logging may run, where the
// agent can be limited to it (Claude Code).
const gcloudRead = "gcloud logging read"

// ClaudeConnectors is where connectors are switched on for a Claude account;
// Claude Code signed in with that account has them too.
const ClaudeConnectors = "https://claude.ai/settings/connectors"

// connectHelp is how a service's connector is added to an agent, step by
// step. engine is the agent's id. The steps without a command come first:
// the pages show the commands for a terminal folded away.
func connectHelp(engine string, c connector) []model.HelpStep {
	if c.name == "" {
		return []model.HelpStep{{Text: "Add the connector your tracker or source offers to your agent, as its own guide says. Name it in Settings when its name does not say what it is."}}
	}
	switch engine {
	case "codex":
		if c.url == "" {
			return []model.HelpStep{
				{Text: c.guide + ". Add it to Codex in a terminal with that address:", Command: "codex mcp add " + c.name + " --url <the address>"},
				{Text: "Sign in to it:", Command: "codex mcp login " + c.name},
				{Text: "See that Codex lists it:", Command: "codex mcp list"},
			}
		}
		return []model.HelpStep{
			{Text: "Add " + c.service + "'s connector to Codex in a terminal:", Command: "codex mcp add " + c.name + " --url " + c.url},
			{Text: "Sign in to it:", Command: "codex mcp login " + c.name},
			{Text: "See that Codex lists it:", Command: "codex mcp list"},
		}
	case "claude-code", "":
		first := model.HelpStep{Text: "Add " + c.service + "'s connector to Claude Code in a terminal, for every folder:", Command: "claude mcp add --transport http --scope user " + c.name + " " + c.url}
		if c.url == "" {
			first = model.HelpStep{Text: c.guide + ". Add it to Claude Code in a terminal with that address, for every folder:", Command: "claude mcp add --transport http --scope user " + c.name + " <the address>"}
		}
		return []model.HelpStep{
			{Text: "Switch on " + c.service + " on claude.ai, under Settings, Connectors, with the Claude account Claude Code is signed in with. Claude Code has it then too.", Link: ClaudeConnectors},
			first,
			{Text: "Sign in to it: start Claude Code, type /mcp, choose " + c.name + " and sign in.", Command: "claude"},
			{Text: "See that Claude Code lists it:", Command: "claude mcp list"},
		}
	}
	return []model.HelpStep{{Text: "Connect " + c.service + " in your agent as its own guide says."}}
}

// missingNote says what is missing when the agent has no fitting connector,
// and how to add it.
func missingNote(agent, engine, what string, c connector) string {
	if agent == "" {
		agent = "Your agent"
	}
	text := agent + " has no " + what + " connected. "
	if c.name == "" {
		return text + "Add the connector to " + agent + " as its own guide says, and name it in Settings when its name does not say what it is. Then check again on the System page."
	}
	address, add := c.url, "Add "+c.service+"'s connector in a terminal: "
	if address == "" {
		address, add = "<the address>", c.guide+"; add it in a terminal: "
	}
	switch engine {
	case "codex":
		return text + add + "codex mcp add " + c.name + " --url " + address + ", then sign in with codex mcp login " + c.name + ". Then check again on the System page."
	case "claude-code", "":
		return text + "Switch on " + c.service + " at " + ClaudeConnectors + " with the Claude account Claude Code uses. Or, for a terminal: " + add +
			"claude mcp add --transport http --scope user " + c.name + " " + address + ", then start claude, type /mcp and sign in to " + c.name +
			". Then check again on the System page."
	}
	return text + "Connect " + c.service + " in " + agent + " as its own guide says, then check again on the System page."
}

// setupKinds tells the pages what can be read and how each connector is
// added to the chosen agent.
func setupKinds(s *model.Setup, engine string) {
	for _, k := range trackerKinds {
		s.Trackers = append(s.Trackers, model.TrackerKind{ID: k.id, Name: k.name, Stages: k.stages, Help: connectHelp(engine, k.plug)})
	}
	for _, k := range alertKinds {
		help := connectHelp(engine, k.plug)
		if k.id == "gcp" {
			help = gcpHelp(engine, help)
		}
		s.AlertKinds = append(s.AlertKinds, model.AlertKind{ID: k.id, Name: k.name, Place: k.place, PlaceHint: k.placeHint, Filter: k.filter, Help: help,
			Service: k.plug.service, Connected: hasFitting(s.Plugs, k.words)})
	}
}

// hasFitting says whether the agent's connectors, as last listed, hold one
// that fits these words and answers.
func hasFitting(p *model.AgentPlugs, words []string) bool {
	if p == nil || len(words) == 0 {
		return false
	}
	for _, c := range p.List {
		if len(fitting([]string{c.Name}, words)) > 0 && (agents.Connector{State: c.State}).Usable() {
			return true
		}
	}
	return false
}

// gcpHelp: Claude Code may also read Cloud Logging with gcloud, and only
// with "gcloud logging read". Codex reads in a sandbox without the network,
// so for it only a connector works.
func gcpHelp(engine string, help []model.HelpStep) []model.HelpStep {
	if engine == "codex" {
		return append([]model.HelpStep{{Text: "Codex reads in a sandbox that does not reach the network, so it cannot use gcloud here: it needs a Google Cloud connector."}}, help...)
	}
	return append([]model.HelpStep{
		{Text: "Without a connector, Claude Code reads the logs with the Google Cloud CLI, and may run nothing but " + gcloudRead + ". Install the CLI, then sign in once in a terminal:", Command: "gcloud auth login"},
		{Text: "The account needs only to view logs (the Logs Viewer role) in the project."},
		{Text: "Or add a Google Cloud connector instead:"}}, help...)
}
