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
	// PullsRefused says what to do when no connected code host lets the
	// saved token read pull requests; empty when one does.
	PullsRefused string
	Tracker      string // none, github, agent, or empty when not chosen yet
	// TrackerNote says why the tracker's tasks are not read; empty when
	// they are, or when no read was tried yet. TrackerRead: a read went well.
	TrackerNote string
	TrackerRead bool
	// ChatNote says why the team chat is not read; ChatRead: a look went well.
	ChatNote string
	ChatRead bool
	// AlertsNote says why the alerts are not read; AlertsRead: a read went well.
	AlertsNote string
	AlertsRead bool
	// Overnight work is on; TrackerSync: the tracker is read overnight too.
	// QuietFrom and QuietTo are the quiet hours it runs in.
	Overnight          bool
	TrackerSync        bool
	QuietFrom, QuietTo string
	ErrorsFrom         string // where alerts are read from, or empty
	Source             bool   // the folder of the app's own code is known
	ReposNamed         bool   // a folder with the owner's repositories was named
	Repos              int    // how many repositories were found there
	Knowledge          bool   // the app can keep what the owner gives the assistant to know
	Archives           int    // how many archives the owner gave
	Attachments        bool   // the app can keep what the owner attaches to a message
	NoVoice            string // what is missing to turn speech into text; empty when nothing is
	NoVideo            string // what is missing to take pictures out of a video; empty when nothing is
}

// Capabilities says, for each thing the app can do, what it still needs.
// The rule behind it: the app reads only what a connection exists for.
// Without a tracker no tasks are read; without a place for alerts no
// errors are read; nothing is guessed.
func Capabilities(in Inputs) []model.Capability {
	agent := in.Engine
	if agent == "" {
		agent = "your agent"
	}
	needs := func(id, name, text string) model.Capability {
		return model.Capability{ID: id, Name: name, State: model.CapNeeds, Text: text}
	}
	noEngine := "Choose Claude Code or Codex first."
	if in.Engine != "" && !in.EngineOK {
		noEngine = in.Engine + " was not found on this machine."
	}
	engineReady := in.Engine != "" && in.EngineOK

	var out []model.Capability

	ready := func(id, name, text string) model.Capability {
		return model.Capability{ID: id, Name: name, State: model.CapReady, Text: text}
	}
	if engineReady {
		out = append(out, ready("assistant", "Questions to the assistant", in.Engine+" answers on the Assistant page and in Ask."))
	} else {
		out = append(out, needs("assistant", "Questions to the assistant", noEngine))
	}
	switch {
	case !engineReady:
		out = append(out, needs("app", "Changing this app from inside", noEngine))
	case !in.Source:
		out = append(out, needs("app", "Changing this app from inside", "Start the app with -source and the folder of its code."))
	default:
		out = append(out, ready("app", "Changing this app from inside", in.Engine+" edits the app's code in the folder you named, runs its tests and saves the change on this machine. It never publishes."))
	}

	switch {
	case len(in.Hosts) == 0:
		out = append(out, needs("pulls", "Your pull requests and reviews", "Connect GitHub or GitLab."))
	case in.PullsRefused != "":
		out = append(out, needs("pulls", "Your pull requests and reviews", in.PullsRefused))
	default:
		out = append(out, ready("pulls", "Your pull requests and reviews", "Your open pull requests and the reviews asked of you are read from "+strings.Join(in.Hosts, " and ")+": checks, reviewers, comments that wait for you. You reply, review, ask for reviewers and merge from here; nothing is sent there without your click."))
	}

	// Tasks the owner writes in the app need an agent and a repository;
	// tasks from a tracker are read through the agent and join the same list.
	fromTracker := ""
	if in.Tracker == "github" || in.Tracker == "agent" {
		where := "the tracker connected in " + agent
		if in.Tracker == "github" {
			where = "GitHub issues, through " + agent + "'s GitHub connector"
		}
		switch {
		case in.TrackerNote != "":
			fromTracker = " Tasks from " + where + " are not read: " + in.TrackerNote
		case in.TrackerRead:
			fromTracker = " Your tasks from " + where + " are read every two minutes while the app is open, and only read: they are changed in the tracker."
		default:
			fromTracker = " Your tasks from " + where + " are being read."
		}
	}
	switch {
	case !engineReady:
		out = append(out, needs("tasks", "Tasks", noEngine))
	case !in.ReposNamed:
		out = append(out, needs("tasks", "Tasks", "Start the app with -repos and the folder that holds your repositories."+fromTracker))
	case in.Repos == 0:
		out = append(out, needs("tasks", "Tasks", "No git repository was found in the folder named with -repos."+fromTracker))
	default:
		out = append(out, ready("tasks", "Tasks", "Write a task on a project's page. "+in.Engine+" plans it, builds it in the task's own folder and branch, and a second agent reviews it before you do. Nothing is published."+fromTracker))
	}

	switch {
	case !in.Knowledge:
	case in.Archives == 0:
		out = append(out, needs("knowledge", "What the assistant knows about your work", "Give it a .zip of your notes or exports on the System page. It stays on this machine."))
	case in.Archives == 1:
		out = append(out, ready("knowledge", "What the assistant knows about your work", "One archive of your notes is on this machine; "+agent+" searches it when it answers."))
	default:
		out = append(out, ready("knowledge", "What the assistant knows about your work", fmt.Sprintf("%d archives of your notes are on this machine; %s searches them when it answers.", in.Archives, agent)))
	}

	if in.Attachments {
		const voice, video = "Voice messages to the assistant", "Videos for the assistant"
		if in.NoVoice == "" {
			out = append(out, ready("voice", voice, "Record a voice message in any chat. It is turned into text on this machine; the sound goes nowhere else."))
		} else {
			out = append(out, needs("voice", voice, "Speech is turned into text on this machine, by whisper.cpp. Missing: "+in.NoVoice+"."))
		}
		if in.NoVideo == "" {
			out = append(out, ready("video", video, "Attach a video or record your screen. The assistant gets still pictures taken from it, and the words said in it when voice messages work."))
		} else {
			out = append(out, needs("video", video, "Pictures are taken out of a video on this machine, by ffmpeg. Missing: "+in.NoVideo+"."))
		}
	}

	switch {
	case engineReady && in.ChatNote != "":
		out = append(out, needs("chat", "Messages that wait for you", in.ChatNote))
	case engineReady:
		text := "Read through the team chat connected in " + agent + ": direct messages, mentions and replies to you of the last days. " +
			"It is read again when the last look is four hours old, or when you press refresh. Only a short summary and a link are kept of each message."
		if !in.ChatRead {
			text = "The first look at the team chat connected in " + agent + " is running. " + text
		}
		out = append(out, ready("chat", "Messages that wait for you", text))
	default:
		out = append(out, needs("chat", "Messages that wait for you", "Needs a team chat connected in your agent. "+noEngine))
	}

	switch {
	case in.ErrorsFrom == "":
		out = append(out, needs("errors", "Errors", "No place for alerts is named, so errors are not read."))
	case !engineReady:
		out = append(out, needs("errors", "Errors", "Alerts are read from "+in.ErrorsFrom+" through your agent. "+noEngine))
	case in.AlertsNote != "":
		out = append(out, needs("errors", "Errors", "Alerts are read from "+in.ErrorsFrom+" through "+agent+". "+in.AlertsNote))
	default:
		text := "Alerts are read from " + in.ErrorsFrom + " through the team chat connected in " + agent + ", at most once an hour, and grouped into one row per error per day."
		if !in.AlertsRead {
			text += " The first read is running."
		}
		out = append(out, ready("errors", "Errors", text))
	}

	quiet := "between " + in.QuietFrom + " and " + in.QuietTo
	if in.QuietFrom == "" || in.QuietTo == "" {
		quiet = "in your quiet hours"
	}
	switch {
	case !engineReady:
		out = append(out, needs("overnight", "Overnight and repeating work", noEngine))
	case !in.Overnight:
		out = append(out, needs("overnight", "Overnight and repeating work", "Switch on Overnight work on the System page. Then the tasks you queue for the night are started "+quiet+"."))
	default:
		text := "Once a night, " + quiet + ", " + in.Engine + " starts the tasks you queued for the night: it writes their plans, and nothing is built before your yes."
		if in.TrackerSync && (in.Tracker == "github" || in.Tracker == "agent") {
			text += " The tracker is read then too."
		}
		out = append(out, ready("overnight", "Overnight and repeating work", text+" The System page shows the last night's run."))
	}
	return out
}
