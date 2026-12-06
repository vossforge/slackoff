// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package live is the data source for the owner's own data. It knows the
// connections (which agent, GitHub) and what each part of the app still
// needs, it talks to the chosen agent (file talk.go), and it runs tasks in
// the owner's repositories: a plan first, then the work in the task's own
// folder and branch, then a second agent's review (file tasks.go). It reads
// the owner's pull requests and the reviews asked of them from a code host
// (file hub.go) and changes there only what the owner clicks (file
// hostdo.go). It reads the tracker, the messages that wait for the owner
// and the alerts through the connectors set up in the chosen agent (files
// feed.go, tracker.go, chat.go and alerts.go), and it shows nothing it has
// not read. Overnight, in the owner's quiet hours, it starts the tasks the
// owner queued for the night and reads the tracker (file overnight.go).
package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/gitlab"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/knowledge"
	"github.com/vossforge/slackoff/internal/media"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/source"
	"github.com/vossforge/slackoff/internal/store"
	"github.com/vossforge/slackoff/internal/vault"
)

const (
	// ExpiringWithin is how long before its end a sign-in is shown as
	// ending soon.
	ExpiringWithin = 3 * 24 * time.Hour

	githubID    = "github"
	gitlabID    = "gitlab"
	metaGitLab  = "gitlab.address"
	metaEngine  = "engine"
	metaSetting = "settings"
)

// Options is what the source is built from.
type Options struct {
	Store    *store.Store
	Vault    *vault.Vault
	KeyPlace string
	GitHub   host.Client
	// GitLab returns the client for the GitLab at an address.
	GitLab   func(address string) host.Client
	Detect   func() []agents.Found // looks for the agents on this machine
	Now      func() time.Time
	DiskFree func() int // free space of the data folder, in gigabytes
	// Container says the app runs in its container: the agents are signed
	// in there, with docker compose exec, not in a terminal of the machine.
	Container bool

	// Run sends one request to an agent; Look finds an agent's program.
	Run  func(ctx context.Context, req runner.Request, onStep func(string)) (runner.Result, error)
	Look func(command string) (path string, ok bool)
	// WorkDir is where an agent answers questions that belong to no
	// repository. SourceDir is the app's own code, for "change this app";
	// without it that is not offered.
	WorkDir   string
	SourceDir string
	// ReposDir holds the owner's repositories (or is one); TasksDir is where
	// every task gets its own folder. Without ReposDir no task can be worked on.
	ReposDir string
	TasksDir string
	// CopiesDir is where the app makes copies of the repositories picked
	// on GitHub, when ReposDir is not a folder of repositories; Copy makes
	// one (repo.CopyGitHub).
	CopiesDir string
	Copy      func(ctx context.Context, dir, name, token string) (string, error)
	Repos     func(dir string) []repo.Repo // finds the repositories in a folder
	// Knowledge holds what the owner gave the assistant to know; without it
	// nothing can be given.
	Knowledge *knowledge.Shelf
	// Patience is how long a new message waits for the answer being written
	// before that answer goes on in the background; Patience when zero.
	Patience time.Duration
	// Media keeps the pictures, voice messages and videos the owner sends
	// with a message; without it none can be sent.
	Media *media.Box
	// Connectors lists the connectors set up inside an agent (its MCP
	// servers), by name and state; the tracker, the team chat and the
	// alerts are read through them.
	Connectors func(ctx context.Context, engine, program string) ([]agents.Connector, error)
	// SignedIn says how an agent is signed in (agents.SignedClaudeAI and
	// the like): the connectors of a claude.ai account come only with it.
	SignedIn func(ctx context.Context, engine, program string) string
	// CheckGeminiKey asks Google whether a key for Gemini works.
	CheckGeminiKey func(ctx context.Context, key string) error
}

// Live implements source.Source over the app's own database.
type Live struct {
	o Options

	mu      sync.Mutex
	engines []agents.Found
	subs    []func()
	talks   map[string]*talk // the conversations an agent is answering in right now, and the work in the background
	waiting map[string][]job // the owner's messages that arrived while an answer was being written
	queued  []errand         // work for the background that waits for a free place
	seq     int              // numbers the work in the background
	repos   []repo.Repo      // the owner's repositories, as last found
	reposAt time.Time
	// namedRepos is the folder with the repositories the owner named while
	// the app runs; it wins over ReposDir.
	namedRepos atomic.Pointer[string]
	looks      map[string]looked        // what was last seen in each task's folder
	branches   map[string]branchLook    // what was last seen in the branches of the owner's own checkouts
	lacking    map[string]bool          // engine/model: the models the agent's account turned down
	hubs       map[string]hub           // what was last read from each code host
	feeds      map[string]bool          // the reads through a connector that run right now
	fedSince   map[string]time.Time     // when each read through an agent began
	again      map[string]func()        // a read asked for while one of its feed ran: started when that one ends
	plugs      map[string]plugged       // the last list of each agent's connectors
	listing    map[string]chan struct{} // a list of an agent's connectors under way; closed when it is kept
	signs      map[string]signLook      // how each agent was last seen signed in
	plans      map[string]planLook      // what last kept each agent from working: its plan, its limits, its sign-in
	login      signInState              // the sign-in of an agent started from the page
	rlook      repoLook                 // the last list of repositories on GitHub
	copies     copyState                // the copies of picked repositories being made
	drafting   map[string]bool          // the chat messages the assistant writes a reply to right now
	contexts   chatContexts             // the messages around a chat message, read when the owner opens it
	reruns     map[string]rerun         // the pull requests whose checks the owner asked to run again
	placed     map[string][]string      // the project of each task begun in the app
	syncing    bool                     // the owner's notes folder is being read again right now

	// tested is the assistant's last test report per pull request.
	tested map[string]model.TestReport

	tmu     sync.Mutex // one change to a task at a time
	nmu     sync.Mutex // one change to what was learned at a time
	nightMu sync.Mutex // one night's run at a time
	emu     sync.Mutex // one change at a time to the list of work in the background that is kept
	hmu     sync.Mutex // one change to a saved connection to a code host at a time
	wmu     sync.Mutex // one change on a code host at a time
	pmu     sync.Mutex // one change to the picked repositories and projects at a time
	teamMu  sync.Mutex // one read for the team lead's view at a time
	team    teamRead   // what was last read for it
	cmu     sync.Mutex // one change to what the owner did with chat messages at a time
	smu     sync.Mutex // one reply or reaction in the team chat at a time
}

var _ source.Source = (*Live)(nil)

// New builds the source and looks once for the agents on this machine.
func New(o Options) (*Live, error) {
	if o.Store == nil || o.Vault == nil {
		return nil, errors.New("the database and the key are needed")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Detect == nil {
		o.Detect = agents.Detector{}.Detect
	}
	if o.GitHub == nil {
		o.GitHub = github.Client{}
	}
	if o.GitLab == nil {
		o.GitLab = func(address string) host.Client { return gitlab.Client{Base: address} }
	}
	if o.Patience == 0 {
		o.Patience = Patience
	}
	if o.Run == nil {
		o.Run = runner.Run
	}
	if o.Look == nil {
		o.Look = agents.Look
	}
	if o.Repos == nil {
		o.Repos = repo.Find
	}
	if o.Copy == nil {
		o.Copy = repo.CopyGitHub
	}
	if o.Connectors == nil {
		o.Connectors = agents.Detector{}.ListConnectors
	}
	if o.SignedIn == nil {
		o.SignedIn = agents.Detector{}.SignedIn
	}
	if o.CheckGeminiKey == nil {
		o.CheckGeminiKey = CheckGeminiKey
	}
	l := &Live{o: o, engines: o.Detect(), talks: map[string]*talk{}, waiting: map[string][]job{}, looks: map[string]looked{}, branches: map[string]branchLook{}, hubs: map[string]hub{},
		feeds: map[string]bool{}, fedSince: map[string]time.Time{}, again: map[string]func(){}, plugs: map[string]plugged{}, listing: map[string]chan struct{}{}, signs: map[string]signLook{}}
	l.recover()
	l.settingsFromSource(true)
	return l, nil
}

// SourceSettings is the file a change to the app leaves at the root of the
// app's code for values the owner gave in the conversation: the address of
// a sheet, an id. They never go into the code, which may be public, and
// the agent never sets them through the running app. The file holds the
// body of a settings change, {"settings": {...}}; the next start (pressing
// Apply) checks it like any change from the pages, makes it and deletes
// the file. It is also tried as soon as a change in the background ends:
// a value for a setting the running app already knows is set at once, and
// one for a setting the change adds waits for Apply. Git ignores the file.
const SourceSettings = ".slackoff-settings.json"

func (l *Live) settingsFromSource(atStart bool) {
	if l.o.SourceDir == "" {
		return
	}
	file := filepath.Join(l.o.SourceDir, SourceSettings)
	body, err := os.ReadFile(file)
	if err != nil {
		return
	}
	p, err := action.ParseSettings(body)
	if err != nil && !atStart && strings.HasPrefix(err.Error(), "unknown setting") {
		return // a setting of the change itself: it is known once the change is applied
	}
	_ = os.Remove(file) // used once: what the owner changes later is not undone at the next start
	if err == nil {
		err = l.updateSettings(p)
	}
	if err != nil {
		l.event(scopeApp, "The settings the change left were not used: "+err.Error()+".")
		return
	}
	var raw struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	_ = json.Unmarshal(body, &raw)
	keys := make([]string, 0, len(raw.Settings))
	for k := range raw.Settings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	l.event(scopeApp, "Set from the conversation: "+strings.Join(keys, ", ")+".")
}

func (l *Live) Name() string { return "Your own connections" }

func (l *Live) Subscribe(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.subs = append(l.subs, f)
}

func (l *Live) changed() {
	l.mu.Lock()
	subs := append([]func(){}, l.subs...)
	l.mu.Unlock()
	for _, f := range subs {
		f()
	}
}

// Project notes are not read yet.

func defaultSettings() model.Settings {
	return model.Settings{Theme: "system", PingAfterDays: 2, DoNotPing: []string{}, Favourites: []string{}, TaskOrder: []string{}, Tracker: "none"}
}

func (l *Live) settings() model.Settings {
	s := defaultSettings()
	if text, ok, _ := l.o.Store.Meta(metaSetting); ok {
		_ = json.Unmarshal([]byte(text), &s)
	}
	if s.DoNotPing == nil {
		s.DoNotPing = []string{}
	}
	if s.Favourites == nil {
		s.Favourites = []string{}
	}
	if s.TaskOrder == nil {
		s.TaskOrder = []string{}
	}
	if s.Team.People == nil {
		s.Team.People = []string{}
	}
	return readsSettings(s)
}

func (l *Live) engine() string {
	id, _, _ := l.o.Store.Meta(metaEngine)
	return id
}

// Facts returns what is known. Every list is empty rather than missing, so
// the pages show "nothing here" instead of breaking.
func (l *Live) Facts() model.Facts {
	now := l.o.Now().UTC()
	l.mu.Lock()
	engines := append([]agents.Found{}, l.engines...)
	l.mu.Unlock()

	set := l.settings()
	chosen := l.engine()

	f := model.Facts{
		FetchedAt:        now,
		Owner:            model.Owner{Name: "You", Logins: []string{}},
		People:           []model.Person{},
		Repositories:     []model.Repository{},
		Projects:         []model.Project{},
		Tasks:            []model.Task{},
		PullRequests:     []model.PullRequest{},
		LineNotes:        []model.LineNote{},
		ReviewerThreads:  []model.ReviewerThread{},
		Questions:        []model.Question{},
		OutgoingMessages: []model.OutgoingMessage{},
		WaitingAnswers:   []model.WaitingAnswer{},
		ReviewRequests:   []model.ReviewRequest{},
		Chat:             model.Chat{Items: []model.ChatItem{}, Discussions: []model.Discussion{}},
		Assistant:        model.Assistant{Agents: append(l.working(), l.reads()...)},
		Queue:            []model.QueueItem{},
		Activity:         []model.ActivityItem{},
		MorningBrief:     model.MorningBrief{Important: []string{}, Overnight: []string{}, Meetings: []model.Meeting{}},
		Errors:           model.Errors{Groups: []model.ErrorGroup{}},
		UIScenarios:      map[string][]model.Scenario{},
		Server:           model.ServerInfo{Online: true, Source: l.Name()},
		Settings:         set,
	}
	if l.o.DiskFree != nil {
		f.Server.FreeDiskGB = l.o.DiskFree()
	}

	in := Inputs{Tracker: set.Tracker, Source: l.o.SourceDir != ""}
	if l.o.Media != nil {
		in.Attachments = true
		_, in.NoVoice = l.o.Media.Hears()
		_, in.NoVideo = l.o.Media.Watches()
	}
	setup := &model.Setup{Engine: chosen, Engines: []model.EngineInfo{}, KeyPlace: l.o.KeyPlace, Models: []model.ModelUse{}, Container: l.o.Container, SignIn: l.signInFacts(), ReposMissing: l.reposMissing()}
	if chosen != "" {
		setup.Plugs = l.setupPlugs(chosen)
		for _, u := range playbook.Uses(chosen, installed(engines, "gemini")) {
			setup.Models = append(setup.Models, model.ModelUse{What: u.What, Model: u.Model})
		}
	}
	for _, e := range engines {
		info := model.EngineInfo{ID: e.ID, Name: e.Name, Command: e.Command, Installed: e.Installed, Version: e.Version, ReadsOnly: e.ReadsOnly}
		if e.Installed {
			info.Signed, info.Checking = l.engineSigned(e.ID)
			info.KeySaved = l.keySaved(e.ID)
			info.Plan = l.enginePlan(e.ID)
		}
		setup.Engines = append(setup.Engines, info)
		a := model.Access{ID: e.ID, Name: e.Name, Status: model.AccessMissing, Note: "Not found on this machine.", Fix: "Install it and sign in once in a terminal, then check again."}
		if e.Installed {
			a.Status, a.Fix = model.AccessOk, ""
			a.Note = "Found on this machine."
			if e.Version != "" {
				a.Note = "Found on this machine, version " + e.Version + "."
			}
			if info.Signed == agents.SignedNone {
				a.Status = model.AccessExpired
				a.Note = "Installed, but not signed in."
				a.Fix = "Sign in in Settings, under Connections, then check again."
			}
		}
		// Only the main agent has to work. Another one, signed in or not,
		// installed or not, is there to use when the owner wants it: it is
		// never a problem, so it never asks for a fix.
		if e.ID != chosen && a.Status != model.AccessOk {
			a.Status, a.Fix = model.AccessOff, ""
			if e.Installed {
				a.Note = "Not signed in."
			}
		}
		if e.ID == chosen {
			in.Engine, in.EngineOK = e.Name, e.Installed
		}
		f.Accesses = append(f.Accesses, a)
	}

	for _, st := range sites {
		access := model.Access{ID: st.id, Name: st.name, Status: model.AccessMissing, SignIn: "token", Note: "Not connected."}
		if st.id == gitlabID {
			access.Asks = "address"
		}
		if rec := l.integration(st.id); rec != nil {
			if st.id == gitlabID {
				access.Address = l.gitlabAddress()
			}
			access.Account, access.Expires = rec.Account, rec.Expires
			access.Status, access.Note = accessStatus(st, rec, now)
			if rec.Account != "" {
				if len(f.Owner.Logins) == 0 {
					f.Owner.Name = rec.Account
				}
				f.Owner.Logins = append(f.Owner.Logins, rec.Account)
			}
			if access.Status != model.AccessExpired {
				in.Hosts = append(in.Hosts, st.name)
			} else {
				in.Ended = append(in.Ended, st.name)
			}
		}
		f.Accesses = append(f.Accesses, access)
	}

	l.work(&f, &in)
	l.trackerFacts(&f, &in, in.Engine != "" && in.EngineOK)
	l.placeOwnTasks(&f, in.OwnRepos)
	l.chatFacts(&f, &in, in.Engine != "" && in.EngineOK)
	l.alertsFacts(&f, &in, in.Engine != "" && in.EngineOK)
	l.nightFacts(&f, &in)
	l.codeHost(&f, &in)
	f.Reading = l.readingNow()
	l.fixFacts(&f)
	l.testFacts(&f)
	linkByKey(&f, in.ChatKeys)
	system, ticket := l.ticketWhere(&f)
	linkPulls(&f, in.ChatPulls, in.ChatKeys, system, ticket)
	f.TicketLinks = ticketLinks(&f, ticket)
	l.pickFacts(&f, setup, &in)
	l.copyFacts(&in)
	l.knowledge(&f, &in)
	l.learnedFacts(&f)
	l.documentFacts(&f)
	l.projectNotes(&f)
	l.overviewFacts(&f)
	l.hideProjects(&f)
	setupKinds(setup, chosen)
	setupNotes(setup, in)
	if in.TrackerDirect {
		setup.TrackerSite = l.youtrackSite()
	}
	f.Setup = setup
	f.Usage = l.usage(setup.Engines)
	f.Capabilities = Capabilities(in)
	return f
}

// accessStatus turns what is remembered about a connection into a status
// and one line for the owner.
func accessStatus(s site, i *store.Integration, now time.Time) (status, note string) {
	who := "Connected"
	if i.Account != "" {
		who = "Connected as " + i.Account
	}
	switch {
	case i.Status == model.AccessExpired:
		return model.AccessExpired, s.name + ": token not accepted"
	case i.Expires != nil && !i.Expires.After(now):
		return model.AccessExpired, s.name + ": token ended"
	case i.Expires != nil && i.Expires.Sub(now) <= ExpiringWithin:
		return model.AccessExpiring, who + " · token ends soon"
	}
	if i.Note != "" {
		return model.AccessOk, who + " · " + strings.TrimSuffix(i.Note, ".")
	}
	return model.AccessOk, who
}

func refuse(format string, args ...any) error { return fmt.Errorf(format, args...) }

// Do performs one action on the owner's own data.
func (l *Live) Do(a action.Action) (source.Result, error) {
	var err error
	if a.Task != "" && a.Type != "task.close" {
		if t, ok, _ := l.o.Store.Task(a.Task); ok && t.Closed != nil {
			return source.Result{}, refuse("this task is closed")
		}
	}
	switch a.Type {
	case "settings.update":
		err = l.updateSettings(a.Settings)
	case "setup.engine":
		err = l.chooseEngine(a.ID)
	case "setup.repos":
		err = l.nameRepos(a.Text)
	case "setup.connectors":
		l.lookPlugsThen(true, true)
	case "setup.signin":
		err = l.startSignIn(a.ID)
	case "setup.signin.code":
		err = l.sendSignInCode(a.Secret)
	case "setup.signin.cancel":
		l.cancelSignIn()
	case "setup.agentkey":
		err = l.saveAgentKey(a.ID, a.Secret)
	case "setup.agentkey.remove":
		err = l.removeAgentKey(a.ID)
	case "integration.connect":
		err = l.connect(a.ID, a.Secret, a.Address)
	case "integration.disconnect":
		if a.ID == youtrackID {
			err = l.disconnectYouTrack()
			break
		}
		if _, ok := siteOf(a.ID); !ok {
			return source.Result{}, refuse("this connection is made in the agent itself, not here")
		}
		l.hmu.Lock()
		err = l.o.Store.Disconnect(a.ID, a.ID)
		l.forgetHub(a.ID)
		l.hmu.Unlock()
	case "pick.set":
		err = l.setPick(a.Scope, a.ID, a.Mode)
	case "repos.get":
		err = l.getCopies(true)
	case "pick.search":
		l.searchRepos(a.Text)
	case "pick.list":
		if a.Scope == pickRepo {
			l.lookRepos(true)
		} else {
			l.readProjects()
		}
	case "integration.check": // the owner waits for the answer
		l.check(true)
		l.lookSigned(true)
		l.lookPlugs(true)
		l.lookAgain()
		l.readHubs()
		l.readFeeds()
	case "context.refresh": // answered at once; each block fills when its read lands
		l.refresh()
	case "task.add":
		err = l.addTask(a)
	case "task.start":
		err = l.startTask(a)
	case "task.night":
		err = l.markNight(a.Task)
	case "queue.remove":
		err = l.offTheNight(a.Task)
	case "task.plan":
		err = l.changePlan(a)
	case "task.build":
		err = l.buildTask(a)
	case "task.message":
		err = l.tellTask(a)
	case "task.approve":
		err = l.approveTask(a)
	case "task.close":
		err = l.closeTask(a)
	case "document.write":
		err = l.writeDocument(a)
	case "project.overview":
		err = l.writeOverview(a)
	case "note.add":
		err = l.addNote(a, model.NoteNew)
	case "line.comment":
		if at, ok := l.pulled(a.PR, false); ok { // published: it goes to the people there
			err = l.commentLine(at, a)
		} else {
			err = l.addNote(a, model.NoteWaiting)
		}
	case "thread.publish":
		err = l.replyThread(a)
	case "thread.pushReply":
		err = l.pushReply(a)
	case "thread.skip":
		err = l.skipThread(a)
	case "thread.work":
		err = l.workOnThread(a)
	case "pr.merge":
		err = l.mergePull(a)
	case "pr.fixConflicts":
		err = l.fixPull(a)
	case "pr.pushFix":
		err = l.pushFix(a)
	case "pr.close":
		err = l.closePull(a)
	case "pr.ask":
		err = l.askPull(a)
	case "pr.rerunChecks":
		err = l.rerunChecks(a)
	case "pr.test":
		err = l.testPull(a)
	case "pr.addReviewers":
		err = l.askReviewers(a)
	case "review.comment", "review.editDraft", "review.dropDraft":
		err = l.draftReview(a)
	case "review.submit":
		err = l.submitReview(a)
	case "review.start":
		err = l.startReview(a)
	case "review.ask":
		err = l.askReview(a)
	case "note.reply", "note.resolve", "note.reopen":
		err = l.changeNote(a)
	case "ask":
		err = l.ask(a)
	case "conversation.new":
		err = l.forget(a.Scope)
	case "knowledge.remove":
		err = l.removeKnowledge(a.ID)
	case "knowledge.read":
		err = l.readKnowledge()
	case "knowledge.folder":
		err = l.linkFolder(a.Text)
	case "knowledge.sync":
		err = l.syncFolder(true)
	case "knowledge.main":
		err = l.markMain(a.Text)
	case "project.note":
		err = l.chooseNote(a.Scope, a.Text)
	case "learn.study":
		err = l.study(a.ID)
	case "learn.edit":
		err = l.editLearned(a.ID, a.Text)
	case "assistant.stop":
		l.stop(a.ID)
	case "assistant.resume": // the assistant is never paused here
	case "chat.hide", "chat.unhide":
		err = l.hideChat(a.ID, a.Type == "chat.hide")
	case "chat.reply":
		err = l.replyChat(a)
	case "chat.react":
		err = l.reactChat(a)
	case "chat.unreact":
		err = l.unreactChat(a)
	case "chat.draft":
		err = l.draftChat(a)
	case "chat.task":
		err = l.taskFromChat(a)
	case "error.mark":
		err = l.markError(a, l.errorGroups())
	case "error.reply":
		err = l.replyError(a, l.errorGroups())
	case "error.note":
		err = l.noteError(a, l.errorGroups())
	case "task.fixConflicts":
		err = l.fixConflicts(a)
	case "question.answer", "question.snooze":
		return source.Result{}, refuse("this question is not there anymore")
	case "remind", "message.sent":
		return source.Result{}, refuse("this message is not there anymore")
	case "ticket.comment":
		return source.Result{}, refuse("this ticket is not there anymore")
	default: // what only the test data has: its pages offer it nowhere else
		return source.Result{}, refuse("this is only in the test data")
	}
	if err != nil {
		return source.Result{}, err
	}
	l.changed()
	return source.Result{}, nil
}

func (l *Live) updateSettings(p *action.SettingsPatch) error {
	if p == nil {
		return refuse("nothing to change")
	}
	s := l.settings()
	before := s
	put(&s.Theme, p.Theme)
	put(&s.PingAfterDays, p.PingAfterDays)
	put(&s.QuietHours.From, p.QuietFrom)
	put(&s.QuietHours.To, p.QuietTo)
	put(&s.DoNotPing, p.DoNotPing)
	put(&s.Schedule.TrackerSync, p.TrackerSync)
	put(&s.Schedule.Overnight, p.Overnight)
	if p.Cleanup != nil {
		s.Schedule.NoCleanup = !*p.Cleanup
	}
	put(&s.Favourites, p.Favourites)
	put(&s.TaskOrder, p.TaskOrder)
	put(&s.Tracker, p.Tracker)
	put(&s.TrackerAbout, p.TrackerAbout)
	put(&s.TrackerConnector, p.TrackerConnector)
	put(&s.TrackerEvery, p.TrackerEvery)
	put(&s.AlertSources, p.AlertSources)
	if sp := p.TrackerStages; sp != nil {
		stages := map[string][]model.StageRule{}
		for k, v := range s.TrackerStages {
			stages[k] = v
		}
		if len(sp.Rules) == 0 {
			delete(stages, sp.Kind)
		} else {
			stages[sp.Kind] = sp.Rules
		}
		s.TrackerStages = stages
	}
	put(&s.AnswerStyle, p.AnswerStyle)
	put(&s.MyRules, p.MyRules)
	put(&s.Team.On, p.TeamOn)
	put(&s.Team.People, p.TeamPeople)
	put(&s.Team.StuckDays, p.TeamStuckDays)
	s = readsSettings(s)
	text, err := json.Marshal(s)
	if err != nil {
		return refuse("the settings could not be saved")
	}
	if err := l.o.Store.SetMeta(metaSetting, string(text)); err != nil {
		return refuse("the settings could not be saved")
	}
	// What was read from another place is not shown as read from the new one.
	if s.Tracker != before.Tracker || s.TrackerConnector != before.TrackerConnector || s.TrackerAbout != before.TrackerAbout {
		l.forgetFeed(feedTracker)
		l.forgetFeed(feedProjects)
	}
	l.forgetSources(before.AlertSources, s.AlertSources)
	return nil
}

func put[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (l *Live) chooseEngine(id string) error {
	e, ok := agents.Known(id)
	if !ok {
		return refuse("the app works with Claude Code or Codex")
	}
	if e.ReadsOnly {
		return refuse("%s only answers and reviews here: the work of the app runs on Claude Code or Codex, and %s answers when you pick it for a message", e.Name, e.Name)
	}
	l.mu.Lock()
	l.engines = l.o.Detect() // it may have been installed a moment ago
	found := false
	for _, f := range l.engines {
		if f.ID == id {
			found = f.Installed
		}
	}
	l.mu.Unlock()
	if !found {
		return refuse("%s was not found on this machine; install it, sign in once in a terminal, then try again", e.Name)
	}
	if err := l.o.Store.SetMeta(metaEngine, id); err != nil {
		return refuse("the choice could not be saved")
	}
	l.feedsAnew()
	l.lookPlugs(true)
	return nil
}

// connect checks a pasted token with its code host and, only when the host
// accepts it, seals and saves it. The token is never returned, shown or
// logged.
func (l *Live) connect(id, token, address string) error {
	if id == youtrackID {
		return l.connectYouTrack(token, address)
	}
	s, ok := siteOf(id)
	if !ok {
		return refuse("this connection is made in the agent itself, not here")
	}
	var client host.Client
	if id == gitlabID { // the token is tried at the address the owner names, and nowhere else
		clean, err := gitlab.CleanAddress(address)
		if err != nil {
			return refuse("%s; nothing was saved", err.Error())
		}
		address, client = clean, l.o.GitLab(clean)
	} else {
		client = l.client(id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	acc, err := client.Whoami(ctx, token)
	switch {
	case errors.Is(err, host.ErrRejected):
		return refuse("%s did not accept this token; nothing was saved", s.name)
	case err != nil:
		return refuse("%s could not be reached; nothing was saved", s.name)
	}
	now := l.o.Now().UTC()
	if acc.Expires != nil && !acc.Expires.After(now) {
		return refuse("this token has already ended; nothing was saved")
	}
	sealed, err := l.o.Vault.Seal(id, []byte(token))
	if err != nil {
		return refuse("the token could not be sealed; nothing was saved")
	}
	l.hmu.Lock()
	defer l.hmu.Unlock()
	if id == gitlabID {
		if err := l.o.Store.SetMeta(metaGitLab, address); err != nil {
			return refuse("the address could not be saved")
		}
	}
	if err := l.o.Store.SetSecret(id, sealed, now); err != nil {
		return refuse("the token could not be saved")
	}
	rec := store.Integration{ID: id, Account: acc.Login, Status: model.AccessOk, Expires: acc.Expires, Checked: &now, Connected: &now}
	if err := l.o.Store.SaveIntegration(rec); err != nil {
		_ = l.o.Store.DeleteSecret(id)
		return refuse("the connection could not be saved")
	}
	l.forgetHub(id) // another account may be behind the new token
	return nil
}

// check looks again for the agents and asks every connected code host,
// all at once, whether the saved token still works: each host, or with
// all false only one not checked for CheckEvery. When a host cannot be
// reached nothing changes: no answer is not a refusal.
func (l *Live) check(all bool) {
	each([]func(){
		func() {
			found := l.o.Detect()
			l.mu.Lock()
			l.engines = found
			l.mu.Unlock()
		},
		func() { each(sites, func(s site) { l.checkSite(s.id, all) }) },
		func() { l.checkYouTrack(all) },
	}, func(do func()) { do() })
}

func (l *Live) checkSite(id string, all bool) {
	rec := l.integration(id)
	if rec == nil || !all && !olderThan(rec.Checked, l.o.Now().UTC(), CheckEvery) {
		return
	}
	token, missing, err := l.token(id)
	if err != nil {
		return
	}
	now := l.o.Now().UTC()
	rec.Checked = &now
	if missing {
		rec.Status = model.AccessExpired
		_ = l.o.Store.SaveIntegration(*rec)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	acc, err := l.client(id).Whoami(ctx, token)
	switch {
	case errors.Is(err, host.ErrRejected):
		rec.Status = model.AccessExpired
	case err != nil:
		return
	default:
		rec.Status, rec.Account, rec.Expires = model.AccessOk, acc.Login, acc.Expires
	}
	_ = l.o.Store.SaveIntegration(*rec)
}

// DiskFreeGB returns the free space of the volume holding path, in
// gigabytes, or 0 when it cannot be read.
func DiskFreeGB(path string) int {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0
	}
	return int(uint64(st.Bavail) * uint64(st.Bsize) / (1 << 30))
}
