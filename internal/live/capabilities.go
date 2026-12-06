// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"fmt"
	"strings"

	"github.com/vossforge/slackoff/internal/model"
)

// Inputs is what decides which parts of the app can work.
type Inputs struct {
	Engine   string   // the chosen agent's name, or empty when none is chosen
	EngineOK bool     // the chosen agent is installed on this machine
	Hosts    []string // the code hosts connected in the app, by name
	Ended    []string // the code hosts whose sign-in in the app ended
	// PullsRefused says what to do when no connected code host lets the
	// saved token read pull requests; empty when one does.
	PullsRefused string
	Tracker      string // the kind of tracker (jira, linear, …, other), none, or empty when not chosen yet
	TrackerName  string // the tracker in words: Jira
	TrackerEvery string // how often it is read, in words: every 15 minutes
	// TrackerNote says why the tracker's tasks are not read; empty when
	// they are, or when no read was tried yet. TrackerRead: a read went well.
	TrackerNote model.Note
	TrackerRead bool
	// TrackerDirect: the app reads the tracker itself, with a token saved
	// here (YouTrack), and needs no agent for it.
	TrackerDirect bool
	// ChatNote says why the team chat is not read; ChatRead: a look went well.
	ChatNote model.Note
	ChatRead bool
	// ChatKeys holds the tracker keys each message names, by its id.
	ChatKeys map[string][]string
	// OwnRepos holds the repository of each task begun in the app, by key.
	OwnRepos map[string]string
	// ChatPulls holds the pull requests each message links or names, by its id.
	ChatPulls map[string][]string
	// Alerts are the alert sources the owner named, and how their reads go.
	Alerts []sourceState
	// Overnight work is on; TrackerSync: the tracker is read overnight too.
	// QuietFrom and QuietTo are the quiet hours it runs in.
	Overnight          bool
	TrackerSync        bool
	QuietFrom, QuietTo string
	// GitHub is connected; Picked: how many of its repositories the owner
	// works on. ProjectsPicked: how many of the tracker's projects;
	// TrackerUnit is what the tracker calls them: projects, teams, boards.
	GitHub         bool
	Picked         int
	ProjectsPicked int
	TrackerUnit    string
	Source         bool   // the folder of the app's own code is known
	ReposNamed     bool   // a folder with the owner's repositories was named
	Repos          int    // how many repositories were found there
	CanCopy        bool   // the app has a folder to copy the picked repositories into
	Copying        bool   // a copy of a picked repository is being made
	CopyNote       string // why the last copy failed; empty when it did not
	Knowledge      bool   // the app can keep what the owner gives the assistant to know
	Archives       int    // how many archives the owner gave
	Attachments    bool   // the app can keep what the owner attaches to a message
	NoVoice        string // what is missing to turn speech into text; empty when nothing is
	NoVideo        string // what is missing to take pictures out of a video; empty when nothing is
}

// Capabilities says, for each thing the app can do, what it still needs.
// The rule behind it: the app reads only what a connection exists for.
// Without a tracker no tasks are read; without a place for alerts no
// errors are read; nothing is guessed.
//
// Only the main agent is a step the owner must take. Another part is a
// step only when the owner chose it and it does not work; one they have not
// set up is optional, and one that waits only for the agent says so, and is
// not a step of its own.
//
// Each part says its state in a few words; why, and how it works, is its
// Detail, which the pages show only on a click. A part that works says
// next to nothing.
func Capabilities(in Inputs) []model.Capability {
	agent := in.Engine
	if agent == "" {
		agent = "your agent"
	}
	needs := func(id, name, text, detail string) model.Capability {
		return model.Capability{ID: id, Name: name, State: model.CapNeeds, Text: text, Detail: detail}
	}
	noEngine := "Choose Claude Code or Codex first."
	if in.Engine != "" && !in.EngineOK {
		noEngine = in.Engine + " not found on this machine."
	}
	engineReady := in.Engine != "" && in.EngineOK
	// waits is a part the owner chose that waits only for the agent.
	waits := func(id, name string) model.Capability {
		c := needs(id, name, noEngine, "")
		c.Waits = "assistant"
		return c
	}
	optional := func(id, name, text, detail, link string) model.Capability {
		return model.Capability{ID: id, Name: name, State: model.CapOptional, Text: text, Detail: detail, Link: link}
	}

	var out []model.Capability

	ready := func(id, name, text, detail string) model.Capability {
		return model.Capability{ID: id, Name: name, State: model.CapReady, Text: text, Detail: detail}
	}
	if engineReady {
		out = append(out, ready("assistant", "Questions to the assistant", "", in.Engine+" answers on the Assistant page and in Ask."))
	} else {
		out = append(out, needs("assistant", "Questions to the assistant", noEngine, ""))
	}
	switch {
	case !in.Source:
		out = append(out, optional("app", "Changing this app from inside", "Off", "Start the app with -source and the folder of its code.", ""))
	case !engineReady:
		out = append(out, waits("app", "Changing this app from inside"))
	default:
		out = append(out, ready("app", "Changing this app from inside", "", in.Engine+" edits the app's code in the folder you named, runs its tests and saves the change on this machine. It never publishes."))
	}

	const pulls = "Your pull requests and reviews"
	switch {
	case len(in.Hosts) == 0 && len(in.Ended) > 0:
		c := needs("pulls", pulls, "Sign-in ended", "The sign-in to "+strings.Join(in.Ended, " and ")+" ended. Sign in again in Settings, under Connections.")
		c.Link = hostsPage
		out = append(out, c)
	case len(in.Hosts) == 0:
		out = append(out, optional("pulls", pulls, "Connect GitHub or GitLab", "", hostsPage))
	case in.PullsRefused != "":
		c := needs("pulls", pulls, "The token can't read pull requests", in.PullsRefused)
		c.Link = hostsPage
		out = append(out, c)
	case in.GitHub && in.Picked == 0 && len(in.Hosts) == 1:
		out = append(out, optional("pulls", pulls, "Pick your repositories", "Only the pull requests of the repositories you pick, and the reviews asked in them, are read from GitHub.", pickPage))
	default:
		out = append(out, ready("pulls", pulls, "", "Your open pull requests and the reviews asked of you are read from "+strings.Join(in.Hosts, " and ")+": checks, reviewers, comments that wait for you. You reply, review, ask for reviewers and merge from here; nothing is sent there without your click."))
	}

	// Tasks the owner writes in the app need an agent and a repository;
	// tasks from a tracker are read through the agent and join the same
	// list. The tracker is its own part, apart from the repositories: the
	// two are set up in different places, and one works without the other.
	if tracking(in.Tracker) {
		name, where := "Tasks from your tracker", "the tracker connected in "+agent
		if in.Tracker != "other" && in.TrackerName != "" {
			name, where = "Tasks from "+in.TrackerName, in.TrackerName+", through "+agent+"'s connector"
		}
		if in.TrackerDirect {
			where = in.TrackerName + " itself, with your token"
		}
		every := in.TrackerEvery
		if every == "" {
			every = "every 15 minutes"
		}
		switch {
		case !engineReady && !in.TrackerDirect:
			out = append(out, waits("tracker", name))
		case in.TrackerNote.Text != "":
			c := needs("tracker", name, in.TrackerNote.Text, in.TrackerNote.Detail)
			c.Link = trackerPage
			out = append(out, c)
		case in.ProjectsPicked == 0:
			unit, from := in.TrackerUnit, in.TrackerName
			if unit == "" {
				unit = "projects"
			}
			if in.Tracker == "other" || from == "" {
				from = "your tracker"
			}
			out = append(out, optional("tracker", name, "Pick your "+unit, "Only the tasks of the "+unit+" you pick in "+from+" are read.", projectsPickPage))
		case in.TrackerRead:
			out = append(out, ready("tracker", name, "", "Your tasks from "+where+" are read "+every+" while the app is open, and only read: they are changed in the tracker."))
		default:
			out = append(out, ready("tracker", name, "Reading…", "Your tasks from "+where+" are being read."))
		}
	} else {
		out = append(out, optional("tracker", "Tasks from your tracker", "Choose one in Settings", "Jira, Linear, GitHub Issues and others are read through "+agent+"'s connector.", trackerPage))
	}
	// A task is built in a copy of its repository on this machine. With
	// GitHub connected, the repositories the owner works on are picked from
	// its list; a folder of copies is one more source, not a step.
	switch {
	case in.GitHub && in.Picked == 0 && in.Repos == 0:
		out = append(out, optional("tasks", "Tasks", "Pick your repositories", "", pickPage))
	case !engineReady && (in.Repos > 0 || in.GitHub):
		out = append(out, waits("tasks", "Tasks"))
	case in.GitHub && in.CopyNote != "": // the one line with an action: a copy that failed
		c := needs("tasks", "Tasks", in.CopyNote, "")
		c.Act = copyAction
		out = append(out, c)
	case in.GitHub && in.Repos == 0 && (in.Copying || in.CanCopy): // picked: the copy is made without a step of the owner's
		out = append(out, optional("tasks", "Tasks", "Getting a copy of the repo…", "", ""))
	case in.Repos == 0 && in.GitHub:
		out = append(out, optional("tasks", "Tasks", "Tasks need a copy of the repo", "Start the app with -repos and a folder for the copies.", ""))
	case !in.ReposNamed:
		out = append(out, optional("tasks", "Tasks", "Connect GitHub", "Connect GitHub to pick the repositories you work on, or start the app with the folder that holds your git repositories (its -repos option).", hostsPage))
	case !engineReady:
		out = append(out, waits("tasks", "Tasks"))
	case in.Repos == 0:
		out = append(out, optional("tasks", "Tasks", "No repositories found", "No git repository was found in the folder the app was started with. Connect GitHub to pick the repositories you work on, or put copies of them there.", hostsPage))
	default:
		out = append(out, ready("tasks", "Tasks", "", "Write a task on a project's page. "+in.Engine+" plans it, builds it in the task's own folder and branch, and a second agent reviews it before you do. Only its own branch is pushed, never the default one."))
	}

	const knows = "What the assistant knows about your work"
	switch {
	case !in.Knowledge:
	case in.Archives == 0:
		out = append(out, optional("knowledge", knows, "Add your notes", "Add a file of your notes on the Assistant page. It stays on this machine.", notesPage))
	case in.Archives == 1:
		out = append(out, ready("knowledge", knows, "1 archive", "One archive of your notes is on this machine; "+agent+" searches it when it answers."))
	default:
		out = append(out, ready("knowledge", knows, fmt.Sprintf("%d archives", in.Archives), fmt.Sprintf("%d archives of your notes are on this machine; %s searches them when it answers.", in.Archives, agent)))
	}

	if in.Attachments {
		const voice, video = "Voice messages to the assistant", "Videos for the assistant"
		if in.NoVoice == "" {
			out = append(out, ready("voice", voice, "", "Record a voice message in any chat. It is turned into text on this machine; the sound goes nowhere else."))
		} else {
			out = append(out, optional("voice", voice, "Needs "+in.NoVoice, "Speech is turned into text on this machine, by whisper.cpp. Missing: "+in.NoVoice+".", ""))
		}
		if in.NoVideo == "" {
			out = append(out, ready("video", video, "", "Attach a video or record your screen. The assistant gets still pictures taken from it, and the words said in it when voice messages work."))
		} else {
			out = append(out, optional("video", video, "Needs "+in.NoVideo, "Pictures are taken out of a video on this machine, by ffmpeg. Missing: "+in.NoVideo+".", ""))
		}
	}

	// The chat is looked for in the agent's connectors, not chosen: only a
	// chat connector that is there and does not work is a step.
	const chat = "Messages that wait for you"
	switch {
	case engineReady && in.ChatNote.Broken:
		c := needs("chat", chat, in.ChatNote.Text, in.ChatNote.Detail)
		c.Link = connectorsPage
		out = append(out, c)
	case engineReady && in.ChatNote.Text != "":
		out = append(out, optional("chat", chat, in.ChatNote.Text, in.ChatNote.Detail, connectorsPage))
	case engineReady:
		text, detail := "", "Read through the team chat connected in "+agent+": direct messages, mentions and replies to you of the last days. "+
			"It is read again when the last look is four hours old, or when you press refresh. Only a short summary and a link are kept of each message."
		if !in.ChatRead {
			text = "First look…"
		}
		out = append(out, ready("chat", chat, text, detail))
	default:
		out = append(out, optional("chat", chat, "Needs your agent", "Needs a team chat connected in your agent. "+noEngine, agentsPage))
	}

	var names, notes, details []string
	first := false
	for _, a := range in.Alerts {
		names = append(names, a.Name)
		if a.Note.Text != "" {
			notes = append(notes, a.Name+": "+stateOf(a.Note.Text))
			if a.Note.Detail != "" {
				details = append(details, a.Name+": "+a.Note.Detail)
			}
		}
		first = first || !a.Read && a.Note.Text == ""
	}
	from := strings.Join(names, ", ")
	switch {
	case len(in.Alerts) == 0:
		out = append(out, optional("errors", "Errors", "No source set", "Errors are read only from a source you add in Settings: a chat channel, Sentry, PagerDuty, Datadog, Grafana, Google Cloud Logging, or another you describe.", errorsPage))
	case !engineReady:
		c := waits("errors", "Errors")
		c.Detail = "Errors are read from " + from + " through your agent."
		out = append(out, c)
	case len(notes) > 0:
		c := needs("errors", "Errors", strings.Join(notes, " · "), strings.Join(append([]string{"Errors are read from " + from + " through " + agent + "."}, details...), " "))
		c.Link = errorsPage
		out = append(out, c)
	default:
		text := ""
		if first {
			text = "First read…"
		}
		out = append(out, ready("errors", "Errors", text, "Errors are read from "+from+" through "+agent+"'s connectors, each at most once an hour, and grouped into one row per error, with its days inside."))
	}

	quiet := "between " + in.QuietFrom + " and " + in.QuietTo
	if in.QuietFrom == "" || in.QuietTo == "" {
		quiet = "in your quiet hours"
	}
	const night = "Overnight and repeating work"
	switch {
	case !in.Overnight:
		out = append(out, optional("overnight", night, "Off", "Switch on Overnight work in Settings. Then the tasks you queue for the night are started "+quiet+".", nightPage))
	case !engineReady:
		out = append(out, waits("overnight", night))
	default:
		detail := "Once a night, " + quiet + ", " + in.Engine + " starts the tasks you queued for the night: it writes their plans, and nothing is built before your yes."
		if in.TrackerSync && tracking(in.Tracker) {
			detail += " The tracker is read then too."
		}
		out = append(out, ready("overnight", night, "", detail+" Settings show the last night's run, under App & account."))
	}
	return out
}

// Where each part is set up: a tab of Settings, and the item on it that
// is scrolled to and lit. The web app reads the same addresses.
const (
	agentsPage       = "#/settings/connections?at=agents"
	hostsPage        = "#/settings/connections?at=hosts"
	trackerPage      = "#/settings/connections?at=tracker"
	errorsPage       = "#/settings/connections?at=errors"
	connectorsPage   = "#/settings/connections?at=connectors"
	pickPage         = "#/settings/scope?at=repos"
	projectsPickPage = "#/settings/scope?at=projects"
	nightPage        = "#/settings/behaviour?at=night"
	notesPage        = "#/assistant?at=knowledge"
	// copyAction is the action that gets the copies of the picked repositories.
	copyAction = "repos.get"
)

// tracking says whether a tracker is chosen.
func tracking(tracker string) bool {
	_, ok := trackerKindOf(tracker)
	return ok
}
