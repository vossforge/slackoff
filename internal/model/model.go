// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package model holds the facts the app works with. Facts carry no
// interpretation: whose turn it is, what is next and where a task sits on a
// board are derived from them by package rules.
package model

import (
	"strings"
	"time"
)

// PR states.
const (
	PRDraft     = "draft"
	PRReady     = "ready" // local branches only
	PRPublished = "published"
	PRChanges   = "changes"
	PRApproved  = "approved"
	PRMerged    = "merged"
)

// CI states.
const (
	CIOk      = "ok"
	CIFail    = "fail"
	CIRunning = "running"
	CINone    = "none"
	CIUnknown = "unknown" // the code host has checks the saved sign-in may not read
)

// Line note states.
const (
	NoteNew      = "new"      // the assistant's turn: it fixes or answers
	NoteFixed    = "fixed"    // the assistant changed the code and said so
	NoteAnswered = "answered" // the assistant answered; the owner may reply or close it
	NoteResolved = "resolved" // closed by the owner; only the owner closes and reopens
	NotePosted   = "posted"   // the owner's own comment, posted on the code host
	NoteWaiting  = "waiting"  // the owner's own comment on a local branch: posted when the branch is published
)

// Reviewer thread states.
const (
	ThreadOpen      = "open"
	ThreadPublished = "published"
	ThreadSkipped   = "skipped"
	ThreadAnswered  = "answered"
)

// Question states.
const (
	QuestionOpen     = "open"
	QuestionAnswered = "answered"
	QuestionSnoozed  = "snoozed"
)

// Access states.
const (
	AccessOk       = "ok"
	AccessExpiring = "expiring"
	AccessExpired  = "expired"
	AccessMissing  = "missing" // not connected, or not installed
	AccessOff      = "off"     // an agent the app does not use now: never a problem, whatever its state
)

// Capability states.
const (
	CapNeeds = "needs" // the main agent, or a part the owner chose, needs a step first
	// CapOptional is a part the owner has not set up: nothing is missing
	// until they want it.
	CapOptional = "optional"
	CapLater    = "later" // everything is in place; this version does not read it yet
	CapReady    = "ready"
)

// Stage names, index 0 to 5.
var Stages = [6]string{"Plan", "Assistant works", "Your review", "Colleagues' review", "Merge", "Release"}

type Owner struct {
	Name   string   `json:"name"`
	Logins []string `json:"logins"`
}

type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type Repository struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	DefaultBranch string `json:"defaultBranch"`
}

type Meeting struct {
	Title string    `json:"title"`
	Time  time.Time `json:"time"`
}

type Decision struct {
	Text   string     `json:"text"`
	Date   *time.Time `json:"date,omitempty"`
	Reason string     `json:"reason,omitempty"`
	Source string     `json:"source,omitempty"`
}

type KnowledgeNote struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Updated  time.Time `json:"updated"`
	Markdown string    `json:"markdown,omitempty"` // served on demand, never in the snapshot
	// Task is the task a document was written from, when it was asked for on a task's page.
	Task string `json:"task,omitempty"`
	// Writing is set while the assistant still writes the document the owner asked for.
	Writing bool `json:"writing,omitempty"`
}

type Project struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Focus             string          `json:"focus"`
	NextMeeting       *Meeting        `json:"nextMeeting"`
	DecisionsThisWeek []Decision      `json:"decisionsThisWeek"`
	Notes             []KnowledgeNote `json:"notes"`
	Brief             *Brief          `json:"brief"`
	// Documents is what there is to read about the project and its open
	// tasks, newest first; the server gathers it (GatherDocuments).
	Documents    []Document `json:"documents"`
	BriefWriting bool       `json:"briefWriting,omitempty"`
	BriefError   string     `json:"briefError,omitempty"`
	// Own is the owner's own note about the project, from what they gave
	// the assistant to know; absent when none could be found.
	Own *ProjectNote `json:"own,omitempty"`
	// From says where the project was found, quietly shown on it:
	// FromTracker, FromDocument, or both. Empty for a repository that stands
	// for the project of the tasks begun in it, and in older answers.
	From []string `json:"from,omitempty"`
	// Known is what the owner's documents say of it; nil when they say
	// nothing.
	Known *KnownProject `json:"known,omitempty"`
}

// ProjectNote is the owner's own note about a project and how it was found.
type ProjectNote struct {
	Path   string `json:"path"`             // on the shelf: notes/projects/shop.md; empty while the owner should choose
	Text   string `json:"text,omitempty"`   // what it says, cut short
	Chosen bool   `json:"chosen,omitempty"` // the owner chose it
	// Choices are the notes the owner may pick from: the ones that could
	// be it when there are several, else the project notes there are.
	Choices []string `json:"choices"`
}

// Where a project was found.
const (
	FromTracker  = "tracker"
	FromDocument = "document"
)

// KnownProject is a project as the documents the owner gave describe it:
// its name, what it is for, the tickets and the people they link to it,
// and the file that tells most of it.
type KnownProject struct {
	Name    string   `json:"name"`
	Goal    string   `json:"goal,omitempty"`
	File    string   `json:"file,omitempty"`
	Tickets []string `json:"tickets"`
	People  []string `json:"people"`
}

// HiddenProject is a project the owner put away, by its id and name.
type HiddenProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Brief struct {
	GeneratedAt time.Time      `json:"generatedAt"`
	About       string         `json:"about"`
	OwnerPart   string         `json:"ownerPart"`
	Deadline    *BriefDeadline `json:"deadline"`
	Needs       []BriefNeed    `json:"needs"`
	Blockers    []BriefBlocker `json:"blockers"`
	Areas       []BriefArea    `json:"areas"`
	Decisions   []Decision     `json:"decisions"`
	Threads     []BriefThread  `json:"threads"`
	Documents   []Artefact     `json:"documents"`
}

type BriefDeadline struct {
	Date time.Time `json:"date"`
	What string    `json:"what"`
}

type BriefNeed struct {
	Kind       string   `json:"kind"`
	Who        string   `json:"who"`
	Text       string   `json:"text"`
	Context    string   `json:"context"`
	Points     []string `json:"points"`
	Afterwards string   `json:"afterwards"`
	Tasks      []string `json:"tasks"`
	Where      string   `json:"where"`
}

type BriefBlocker struct {
	Text      string     `json:"text"`
	Who       string     `json:"who"`
	Since     *time.Time `json:"since"`
	OwnerStep string     `json:"ownerStep"`
	Tasks     []string   `json:"tasks"`
	// Reminded is when the owner last reminded this person from the app.
	Reminded *time.Time `json:"reminded"`
}

type BriefArea struct {
	Name  string      `json:"name"`
	Parts []BriefPart `json:"parts"`
}

type BriefPart struct {
	Name  string   `json:"name"`
	What  string   `json:"what"`
	State string   `json:"state"`
	Tasks []string `json:"tasks"`
}

type BriefThread struct {
	Text    string `json:"text"`
	Outcome string `json:"outcome"`
}

type Artefact struct {
	Kind        string     `json:"kind"`
	Label       string     `json:"label"`
	Link        string     `json:"link"`
	Date        *time.Time `json:"date,omitempty"`
	MentionedIn string     `json:"mentionedIn,omitempty"`
}

// Document is something to read about a project or a task, opened by its
// link: a page of this app (#/...) or a secure web address.
type Document struct {
	Kind string     `json:"kind"` // one of the Doc... kinds
	Name string     `json:"name"`
	Link string     `json:"link"`
	Date *time.Time `json:"date,omitempty"`
	// Task is the task it belongs to, on a project's list.
	Task string `json:"task,omitempty"`
}

// The kinds of documents.
const (
	DocDrive      = "drive"      // a file in Google Drive: a doc, a sheet, a spec
	DocAttachment = "attachment" // a file attached to the ticket in the tracker
	DocFile       = "file"       // a file in the repository or on this machine
	DocNote       = "note"       // a note written in this app
	DocLink       = "link"       // any other page
)

type OpenItem struct {
	Kind  string `json:"kind"` // question or blocker
	Text  string `json:"text"`
	State string `json:"state"`
}

type Step struct {
	Text   string    `json:"text"`
	State  string    `json:"state"` // working, done, waiting, failed
	Time   time.Time `json:"time"`
	Detail string    `json:"detail,omitempty"`
}

type Checks struct {
	Tests string   `json:"tests"` // passed, failed, pending, or empty
	Notes []string `json:"notes"`
}

type Activity struct {
	Text  string    `json:"text"`
	Since time.Time `json:"since"`
}

type LastAnswer struct {
	Time time.Time `json:"time"`
	Asks bool      `json:"asks"`
}

type Awaiting struct {
	Who   string    `json:"who"`
	About string    `json:"about"`
	Since time.Time `json:"since"`
}

type Task struct {
	Key          string `json:"key"`
	Project      string `json:"project"`
	Parent       string `json:"parent"`
	ParentTitle  string `json:"parentTitle"`
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	TrackerState string `json:"trackerState"`
	// Assignee is whom the tracker says the task is assigned to; empty when
	// it does not say.
	Assignee string `json:"assignee,omitempty"`
	// TrackerPulls are the addresses of the pull requests the tracker links
	// to the task. They join it to its pull requests where no key does.
	TrackerPulls []string      `json:"-"`
	Started      bool          `json:"started"`
	Closed       bool          `json:"closed"`
	Stage        int           `json:"stage"`
	StageDates   [6]*time.Time `json:"stageDates"`
	AssistantNow *Activity     `json:"assistantNow,omitempty"`
	Steps        []Step        `json:"steps"`
	Checks       Checks        `json:"checks"`
	Plan         string        `json:"plan,omitempty"`
	Decisions    []string      `json:"decisions,omitempty"`
	OpenItems    []OpenItem    `json:"openItems,omitempty"`
	Artefacts    []Artefact    `json:"artefacts,omitempty"`
	// Documents is what there is to read about the task, newest first.
	Documents       []Document  `json:"documents,omitempty"`
	Problem         string      `json:"problem,omitempty"`
	Awaiting        *Awaiting   `json:"awaiting,omitempty"`
	LastAnswer      *LastAnswer `json:"lastAnswer,omitempty"`
	ReleaseAskedAt  *time.Time  `json:"releaseAskedAt,omitempty"`
	ConflictAskedAt *time.Time  `json:"conflictAskedAt,omitempty"`
	Updated         time.Time   `json:"updated"`
	Link            string      `json:"link"`
	// Closing says what closing the task would remove from this machine;
	// absent where a task cannot be closed from the app.
	Closing *Closing `json:"closing,omitempty"`
	// KnowledgeNotes are the owner's notes that went with the last request
	// about the task, as paths in what they gave the assistant to know.
	KnowledgeNotes []string `json:"knowledgeNotes,omitempty"`
}

// Closing is what the owner is told before a task is closed. Safe: nothing
// would be lost, because the work is merged, published, or was never begun.
type Closing struct {
	Safe bool   `json:"safe"`
	Text string `json:"text"`
}

type Check struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Link  string `json:"link"`
	// Detail says in a sentence what went wrong when the check failed.
	Detail string `json:"detail,omitempty"`
}

type CI struct {
	State  string  `json:"state"`
	Checks []Check `json:"checks"`
	// Again: some checks failed, were cancelled or went stale, so the owner
	// may run them again on the code host.
	Again bool `json:"again,omitempty"`
	// Rerunning: the owner asked the code host to run them again a moment
	// ago, and it has not said yet that they run.
	Rerunning bool `json:"rerunning,omitempty"`
}

type Reviewer struct {
	Person  string    `json:"person"`
	Verdict string    `json:"verdict"` // silent, approved, changes, commented
	Since   time.Time `json:"since"`
}

type PullRequest struct {
	ID   string `json:"id"`
	Task string `json:"task"`
	// Key is the tracker key its branch or title names, when a task has
	// it and does not hold the pull request: the two are one piece of work.
	Key       string     `json:"key,omitempty"`
	Number    int        `json:"number"` // 0 for a local branch
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Repo      string     `json:"repo"`
	State     string     `json:"state"`
	CI        CI         `json:"ci"`
	After     string     `json:"after,omitempty"` // the PR this one must follow in a chain
	Reviewers []Reviewer `json:"reviewers"`
	// Bots are the approvals and asks for changes of automation accounts:
	// marks to show quietly, never a person's verdict.
	Bots     []Reviewer `json:"bots,omitempty"`
	Conflict bool       `json:"conflict"`
	// Hold is what the code host says keeps it from merging, when the
	// reviews and checks would let it: "rights", "checks", "behind",
	// "blocked" or "pending"; empty when nothing does.
	Hold string `json:"hold,omitempty"`
	// Review is what the branch's rules say about reviews: "required" when
	// they want one it does not have yet, "none" when no rule wants one,
	// empty when that is not known.
	Review      string `json:"review,omitempty"`
	Link        string `json:"link"`
	Head        string `json:"head"`
	Base        string `json:"base"`
	BaseWarning string `json:"baseWarning,omitempty"`
	Description string `json:"description"`
	// Approved marks a local branch the owner approved and has not published yet.
	Approved bool `json:"approved,omitempty"`
	// Publish is the command that publishes an approved local branch. The
	// owner runs it; the app never does.
	Publish string `json:"publish,omitempty"`
	// Unpublished says that the task's folder holds commits the code host
	// has not seen: "ready" when they wait for the owner's approval,
	// "working" while they are not ready for it.
	Unpublished string `json:"unpublished,omitempty"`
	// Commits are the branch's commits as the local folder holds them, the
	// ones not pushed yet first; empty when there is no local branch.
	Commits []Commit `json:"commits,omitempty"`
	// ToPush is how many of them the code host does not have yet.
	ToPush int `json:"toPush,omitempty"`
	// Yours marks a pull request on the code host that no assistant looks
	// after by itself: what reviewers say there is the owner's to answer.
	Yours bool `json:"yours,omitempty"`
	// Host names the code host it was read from, in the words shown to the
	// owner; empty for a local branch.
	Host string `json:"host,omitempty"`
	// Tip is the commit the branch stands on: when it changes, the changes
	// on screen are read again.
	Tip     string    `json:"tip,omitempty"`
	Diff    string    `json:"diff,omitempty"` // demo source: name of the diff file
	Updated time.Time `json:"updated"`
	// Fix is the assistant's fix of its merge conflict, on a pull request
	// of the owner's own that no task holds.
	Fix *ConflictFix `json:"fix,omitempty"`
	// Testing: the assistant is running its tests and lint in a folder of
	// its own; the report comes in its conversation.
	Testing bool `json:"testing,omitempty"`
	// Tested is the assistant's last report on its tests, since the app
	// started; it is in its conversation too.
	Tested *TestReport `json:"tested,omitempty"`
	// CloseReason is why the owner closed it from the app, in the owner's
	// words; ClosedAt is when. Only a closed one has them.
	CloseReason string     `json:"closeReason,omitempty"`
	ClosedAt    *time.Time `json:"closedAt,omitempty"`
	// Changes is what the latest reviewer who asked for changes asked,
	// while the pull request waits for them; nil otherwise.
	Changes *ChangesAsk `json:"changesAsked,omitempty"`
	// CommitTitles are the headlines of its first commits, as the code host
	// gives them: the tracker keys they name join it to its tickets.
	CommitTitles []string `json:"commitTitles,omitempty"`
	// History is its latest commits as the code host keeps them, newest
	// first, and HistoryCount how many it has in all.
	History      []Commit `json:"history,omitempty"`
	HistoryCount int      `json:"historyCount,omitempty"`
}

// ChangesAsk is what a reviewer asked to change, as the code host keeps
// it: the review's summary, and the conversations on the code that are not
// resolved, the reviewer's and the others'.
type ChangesAsk struct {
	Person  string      `json:"person"`
	Time    time.Time   `json:"time"`
	Summary string      `json:"summary,omitempty"`
	Link    string      `json:"link,omitempty"`
	Threads []AskThread `json:"threads"`
}

// AskThread is one conversation on the code that is not resolved.
type AskThread struct {
	ID   string `json:"id"`
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
	// Code is the few lines the conversation is on, the line itself last,
	// each with its mark of added, removed or kept.
	Code     string       `json:"code,omitempty"`
	Comments []AskComment `json:"comments"`
	Link     string       `json:"link,omitempty"`
}

// AskComment is one comment in a conversation on the code.
type AskComment struct {
	Person string    `json:"person"`
	Text   string    `json:"text"`
	Time   time.Time `json:"time"`
	Link   string    `json:"link,omitempty"`
}

// Commit is one commit of a branch.
type Commit struct {
	Hash     string    `json:"hash"` // shortened
	Title    string    `json:"title"`
	Time     time.Time `json:"time"`
	Unpushed bool      `json:"unpushed,omitempty"` // only in the local folder yet
	Author   string    `json:"author,omitempty"`
	Link     string    `json:"link,omitempty"` // the commit on the code host
}

// PRClosed is the state of a pull request the owner closed from the app.
const PRClosed = "closed"

// TestReport is what the assistant found when it ran a pull request's
// tests and lint: its short report, or why there is none.
type TestReport struct {
	Time    time.Time `json:"time"`
	Commit  string    `json:"commit,omitempty"` // the head it tested, shortened
	Text    string    `json:"text"`
	Problem bool      `json:"problem,omitempty"` // Text says why there is no report
}

// ConflictFix is the assistant's fix of a merge conflict: the fresh base
// merged into the pull request's head in a folder of its own. Nothing is
// pushed until the owner presses for it.
//
// On a pull request a task holds it says the same of the task's assistant,
// asked in the task's chat: at work, pushed, or why nothing came of it. It
// is never Ready there: the task's assistant pushes its own branch.
type ConflictFix struct {
	Asked   time.Time `json:"asked"`
	Running bool      `json:"running,omitempty"`
	// Stop is what assistant.stop takes to stop it while it runs. What the
	// assistant does meanwhile is in its chat, not here.
	Stop string `json:"stop,omitempty"`
	// Files are the files that were in conflict, known once the merge
	// stopped at them, also while it runs; Tests says how the tests of the
	// code it touched went: passed, failed or none.
	Files []string `json:"files,omitempty"`
	Tests string   `json:"tests,omitempty"`
	Diff  string   `json:"diff,omitempty"` // how the conflicts were resolved
	// Problem says why there is no fix; Ready says that one waits for the push.
	Problem string `json:"problem,omitempty"`
	Ready   bool   `json:"ready,omitempty"`
	// PushNote is the one line the code host refused the last push with.
	PushNote string `json:"pushNote,omitempty"`
	// Committed says a task's assistant committed the merge in the task's
	// folder and it waits for its push.
	Committed bool `json:"committed,omitempty"`
	// Pushed is when the fix was pushed, while the code host still says
	// the pull request conflicts: it has not looked at it again yet.
	Pushed *time.Time `json:"pushed,omitempty"`
}

type LineNote struct {
	ID     string    `json:"id"`
	PR     string    `json:"pr"`
	File   string    `json:"file"`
	Line   int       `json:"line"`
	Side   string    `json:"side"`
	Text   string    `json:"text"` // what the owner wrote first
	Status string    `json:"status"`
	Reply  string    `json:"reply"` // the assistant's latest answer
	Time   time.Time `json:"time"`
	// Messages is the whole dialogue under the line, oldest first: the
	// owner's words and the assistant's answers.
	Messages []NoteMessage `json:"messages"`
}

// Who said a message under a line.
const (
	FromOwner     = "owner"
	FromAssistant = "assistant"
)

// NoteMessage is one thing said under a line.
type NoteMessage struct {
	From string    `json:"from"`
	Text string    `json:"text"`
	Time time.Time `json:"time"`
}

type ReviewerThread struct {
	ID         string `json:"id"`
	PR         string `json:"pr"`
	Person     string `json:"person"`
	Text       string `json:"text"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	DraftReply string `json:"draftReply"`
	// FixPending says the drafted reply speaks of a fix committed in the
	// task's folder that the pull request does not have yet: the reply is
	// posted together with the push, never before it.
	FixPending bool      `json:"fixPending,omitempty"`
	OwnerReply string    `json:"ownerReply"`
	Status     string    `json:"status"`
	Time       time.Time `json:"time"`
	Link       string    `json:"link"`
	// Earlier is what was said in the conversation before the last word,
	// from its start; empty when the last word is the only one.
	Earlier []AskComment `json:"earlier,omitempty"`
}

type Question struct {
	ID             string     `json:"id"`
	Task           string     `json:"task"`
	Text           string     `json:"text"`
	Recommendation string     `json:"recommendation"`
	Reasoning      string     `json:"reasoning"`
	Asked          time.Time  `json:"asked"`
	Status         string     `json:"status"`
	Answer         string     `json:"answer"`
	SnoozedUntil   *time.Time `json:"snoozedUntil"`
}

type OutgoingMessage struct {
	ID             string     `json:"id"`
	Task           string     `json:"task"`
	Person         string     `json:"person"`
	Channel        string     `json:"channel"`
	Text           string     `json:"text"`
	Status         string     `json:"status"` // ready, sent
	SentAt         *time.Time `json:"sentAt"`
	AwaitsDecision bool       `json:"awaitsDecision"`
}

type WaitingAnswer struct {
	Project string    `json:"project"`
	Task    string    `json:"task"`
	Person  string    `json:"person"`
	About   string    `json:"about"`
	Since   time.Time `json:"since"`
	Sent    bool      `json:"sent"`
	// Reminded is when the owner last reminded this person from the app.
	Reminded *time.Time `json:"reminded"`
}

type DraftComment struct {
	ID   string `json:"id"`
	File string `json:"file"`
	Line int    `json:"line"`
	Side string `json:"side"`
	Text string `json:"text"`
	// Mine marks a comment the owner wrote; the others were drafted by the assistant.
	Mine bool `json:"mine"`
}

type Verdict struct {
	Kind string    `json:"kind"` // approve, changes
	Time time.Time `json:"time"`
}

type ReviewRequest struct {
	ID               string         `json:"id"`
	Repo             string         `json:"repo"`
	Number           int            `json:"number"`
	Author           string         `json:"author"`
	Title            string         `json:"title"`
	Explanation      string         `json:"explanation"`
	Description      string         `json:"description"`
	Head             string         `json:"head"`
	Base             string         `json:"base"`
	HeadCommit       string         `json:"headCommit"`
	Status           string         `json:"status"` // new, starting, working, ready, error
	Time             time.Time      `json:"time"`
	ReviewStarted    *time.Time     `json:"reviewStarted"`
	SummaryForAuthor string         `json:"summaryForAuthor"`
	Drafts           []DraftComment `json:"drafts"`
	Stale            bool           `json:"stale"`
	Verdict          *Verdict       `json:"verdict"`
	Link             string         `json:"link"`
	Host             string         `json:"host,omitempty"` // the code host it was read from, as shown to the owner
	Diff             string         `json:"diff,omitempty"`
	Tickets          []string       `json:"tickets"`
	// KnowledgeNotes are the owner's notes that went with the review, as
	// paths in what they gave the assistant to know.
	KnowledgeNotes []string    `json:"knowledgeNotes,omitempty"`
	Testing        bool        `json:"testing,omitempty"` // the assistant runs its tests and lint right now
	Tested         *TestReport `json:"tested,omitempty"`  // its last report
	// ForTeam: asked of a team the owner is in, not of the owner in person;
	// it is shown, quietly, and does not wait for the owner.
	ForTeam bool `json:"forTeam,omitempty"`
}

type Access struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Status  string     `json:"status"`
	Expires *time.Time `json:"expires"`
	SignIn  string     `json:"signIn"` // app, code, page, command, token, or empty
	Note    string     `json:"note"`
	Fix     string     `json:"fix"`
	Account string     `json:"account,omitempty"` // the login it is connected as
	// Address is where a code host with an address of its own lives; empty
	// for a service that has one address for everybody.
	Address string `json:"address,omitempty"`
	// Asks says what the connection form asks for besides the token.
	Asks string `json:"asks,omitempty"`
}

// EngineInfo is one coding agent and whether it is on this machine.
type EngineInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	ReadsOnly bool   `json:"readsOnly,omitempty"` // it answers and reviews, and is never given work that changes files
	// Signed says how it is signed in, as AgentPlugs.Signed does; empty
	// while it is not known yet, and for an agent that does not say.
	Signed   string `json:"signed,omitempty"`
	Checking bool   `json:"checking,omitempty"` // the sign-in is being looked at right now
	// KeySaved says the app keeps a key for it (Gemini), given on the page.
	KeySaved bool `json:"keySaved,omitempty"`
	// Plan says what keeps it from working, as its last run said: a usage
	// limit, an ended plan, no credit, or being signed out; nil while all is fine.
	Plan *EnginePlan `json:"plan,omitempty"`
}

// EnginePlan is what keeps an agent from working, from its own error
// words only, never its account: Say what is wrong, Fix what to do, and
// Link the provider's usage or billing page, where one helps.
type EnginePlan struct {
	Kind  string     `json:"kind"` // limit, plan, credit, key or signin
	Say   string     `json:"say"`
	Until *time.Time `json:"until,omitempty"` // when a usage limit resets, where the agent said so
	Fix   string     `json:"fix"`
	Link  string     `json:"link,omitempty"`
	Label string     `json:"label,omitempty"`
}

// Setup is what the owner has chosen for their own data.
type Setup struct {
	Engine   string       `json:"engine"` // the agent the work runs on, or empty
	Engines  []EngineInfo `json:"engines"`
	KeyPlace string       `json:"keyPlace"` // where the key of the saved sign-ins is kept
	// Container says the app runs in its container, where the agents are
	// signed in with docker compose exec.
	Container bool `json:"container,omitempty"`
	// ReposMissing says the agents have no folder with the owner's
	// repositories: tasks, conflict fixes and the study of the repositories
	// have nothing to work in until it is given (-repos, or in the
	// container a folder mounted at /repos).
	ReposMissing bool `json:"reposMissing,omitempty"`
	// Models says which model the chosen agent uses for which kind of work.
	Models []ModelUse `json:"models"`
	// Trackers and AlertKinds are what can be read, and how each one's
	// connector is added to the chosen agent.
	Trackers   []TrackerKind `json:"trackers,omitempty"`
	AlertKinds []AlertKind   `json:"alertKinds,omitempty"`
	// Plugs are the connectors the chosen agent has, as it lists them.
	Plugs *AgentPlugs `json:"plugs,omitempty"`
	// TrackerNote says why the tracker is not read, when it is not;
	// SourceNotes the same for each source of errors, by its id.
	TrackerNote *Note           `json:"trackerNote,omitempty"`
	SourceNotes map[string]Note `json:"sourceNotes,omitempty"`
	// TrackerSite is how the tracker read with a token (YouTrack) is
	// connected; nil for the trackers read through the agent.
	TrackerSite *TrackerSite `json:"trackerSite,omitempty"`
	// SignIn is the sign-in of an agent started from the page, while it
	// runs or after it failed.
	SignIn *AgentSignIn `json:"signIn,omitempty"`
	// Picks are the repositories and the tracker's projects the owner
	// chose to work on, among all the ones that can be read.
	Picks *Picks `json:"picks,omitempty"`
}

// The states of a repository or a project in the picker. Other is where
// every one starts: it is listed, and nothing of it is read.
const (
	PickWorking = "working"
	PickOther   = "other"
	PickHidden  = "hidden"
)

// Picks is what the picker page shows: the repositories on GitHub, when it
// is connected, and the projects of the chosen tracker, when there is one.
type Picks struct {
	Repos    *PickList `json:"repos,omitempty"`
	Projects *PickList `json:"projects,omitempty"`
}

// PickList is one list to pick from.
type PickList struct {
	What    string     `json:"what"` // where the list comes from, in words: GitHub, Linear
	Unit    string     `json:"unit"` // what it lists, in words: repositories, teams, boards
	Items   []PickItem `json:"items"`
	Listed  bool       `json:"listed,omitempty"`  // a list was read at least once
	Loading bool       `json:"loading,omitempty"` // a list is being read right now
	// More says the list stopped before the end: a search with few matches
	// asks the host for the rest by name. Nothing about it is shown.
	More   bool       `json:"more,omitempty"`
	ReadAt *time.Time `json:"readAt,omitempty"`
	// Problem says in a few words that the last read failed; Why is the
	// reason and what to do, shown only on a click.
	Problem string `json:"problem,omitempty"`
	Why     string `json:"why,omitempty"`
	// Fix is the problem's numbered steps, shown in place of Why when set.
	Fix []HowStep `json:"fix,omitempty"`
	// Proposals are the few the owner's own activity points at, busiest
	// first, each with its reason in one line. Nothing is picked until the
	// owner confirms one.
	Proposals []Proposal `json:"proposals,omitempty"`
	// Access says in one short line each what hides more of them, such as
	// an organisation's single sign-on; the steps are its Detail or Steps,
	// shown only on a click of its Label.
	Access []AccessNote `json:"access,omitempty"`
}

// AccessNote is a Note that may have numbered steps, shown in place of its
// Detail.
type AccessNote struct {
	Note
	Steps []HowStep `json:"steps,omitempty"`
}

// HowStep is one numbered step of what to do: Text, then a link to Link
// named LinkText when there is one, then After.
type HowStep struct {
	Text     string `json:"text"`
	Link     string `json:"link,omitempty"`
	LinkText string `json:"linkText,omitempty"`
	After    string `json:"after,omitempty"`
}

// PickItem is one repository or project. ID is what its state is kept
// under; Name is how it is shown.
// Proposal is one repository or project to work on, and why in one line:
// "12 of your PRs in 30 days".
type Proposal struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

type PickItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Owner    string `json:"owner,omitempty"`
	State    string `json:"state"` // PickWorking, PickOther or PickHidden
	Private  bool   `json:"private,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	// Gone says it was picked but the last list no longer has it.
	Gone bool `json:"gone,omitempty"`
}

// AgentSignIn is a sign-in started from the page. It never carries the
// code the owner pasted.
type AgentSignIn struct {
	Engine  string `json:"engine"`
	Running bool   `json:"running,omitempty"`
	Link    string `json:"link,omitempty"` // the sign-in page, once the agent printed it
	Asks    bool   `json:"asks,omitempty"` // the agent waits for the code that page shows
	// Device is the one-time code the owner types on the sign-in page
	// (Codex), while the agent waits for that. It signs in nobody by
	// itself: the owner's own account has to approve it there.
	Device  string `json:"device,omitempty"`
	Sent    bool   `json:"sent,omitempty"`    // a code was given, the answer is awaited
	Problem string `json:"problem,omitempty"` // why the last one ended without success
}

// AgentPlugs is what the chosen agent says about its connectors: how it
// is signed in, which ones it lists and in which state.
type AgentPlugs struct {
	Engine string `json:"engine"`
	// Signed is "claude.ai", "other" (an API key, a token or another
	// provider), "none", or empty when the agent does not say.
	Signed   string     `json:"signed,omitempty"`
	Checking bool       `json:"checking,omitempty"` // a look runs right now
	Checked  *time.Time `json:"checked,omitempty"`
	Problem  string     `json:"problem,omitempty"` // the list could not be read
	List     []Plug     `json:"list"`
	Note     string     `json:"note,omitempty"` // in plain words, what to do next
}

// Plug is one connector of the agent. State is "connected", "sign-in",
// "failed", "off", or empty when the agent does not say.
type Plug struct {
	Name     string `json:"name"`
	State    string `json:"state,omitempty"`
	ClaudeAI bool   `json:"claudeAI,omitempty"` // it comes from the claude.ai account
}

// TrackerKind is one tracker tasks can be read from.
type TrackerKind struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Stages []StageRule `json:"stages"` // its usual rules
	Help   []HelpStep  `json:"help"`   // how its connector is added to the chosen agent
	// Token says the app reads this tracker itself, with its address and a
	// token saved here, not through the agent's connector; Help is empty.
	Token bool `json:"token,omitempty"`
}

// TrackerSite is how a tracker read with a token is connected. The token
// itself never leaves the vault.
type TrackerSite struct {
	Address   string `json:"address,omitempty"` // where it lives: https://example.youtrack.cloud
	Connected bool   `json:"connected"`
	Account   string `json:"account,omitempty"` // the login behind the token
	Refused   bool   `json:"refused,omitempty"` // the tracker no longer accepts the token
}

// AlertKind is one kind of place errors can be read from.
type AlertKind struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Place names the place field, such as "Channel"; empty when there is
	// none. PlaceHint says what goes in it.
	Place     string     `json:"place,omitempty"`
	PlaceHint string     `json:"placeHint,omitempty"`
	Filter    bool       `json:"filter,omitempty"` // it takes a filter
	Help      []HelpStep `json:"help"`
	// Service is whose connector it reads through, such as "Slack"; empty
	// for another source. Connected says the chosen agent has one that
	// answers, so the page needs no advice on adding it.
	Service   string `json:"service,omitempty"`
	Connected bool   `json:"connected,omitempty"`
}

// HelpStep is one step of connecting something: words, and a command to
// type when there is one.
type HelpStep struct {
	Text    string `json:"text"`
	Command string `json:"command,omitempty"`
	Link    string `json:"link,omitempty"` // a page to open for this step
}

// ModelUse is one line of "which model does what".
type ModelUse struct {
	What  string `json:"what"`
	Model string `json:"model"`
}

// Capability is one thing the app can do and what it still needs for it.
type Capability struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Text is one short line; Detail says more, shown only on a click.
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	// Waits names the part this one waits for, when only that part's step
	// is missing: "assistant" while no agent works. It is not a step of its own.
	Waits string `json:"waits,omitempty"`
	// Link is where a part that is not set up is set up.
	Link string `json:"link,omitempty"`
	// Act is an action that does the step in one click: "repos.get".
	Act string `json:"act,omitempty"`
}

type ChatItem struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"` // wants_reply, answered_me, wants_work
	Task  string    `json:"task"`
	Who   string    `json:"who"`
	Where string    `json:"where"`
	Time  time.Time `json:"time"`
	Text  string    `json:"text"`
	// Quote is what the person wrote, in their own words; Text is the one-sentence summary.
	Quote string `json:"quote"`
	// TaskTitle is the title offered for a new task when the message asks for work no task covers.
	TaskTitle string `json:"taskTitle"`
	Link      string `json:"link"`
	PR        string `json:"pr"`
	PRThread  string `json:"prThread"`
	// PRLink is the code host's address of the pull request the message
	// links or names, whoever wrote it: someone asks the owner to look at it.
	PRLink string `json:"prLink,omitempty"`
	// Ticket is the tracker's key of the work that pull request is for, with
	// its address where it is known; TicketMine when it is assigned to the
	// owner. One that is someone else's is shown all the same.
	Ticket     string `json:"ticket,omitempty"`
	TicketLink string `json:"ticketLink,omitempty"`
	TicketMine bool   `json:"ticketMine,omitempty"`
	// Reply is the owner's own answer, sent from the app.
	Reply     string     `json:"reply"`
	RepliedAt *time.Time `json:"repliedAt"`
	// Draft is a reply the assistant wrote when the owner asked for one; the owner edits and sends it.
	Draft    string `json:"draft"`
	Drafting bool   `json:"drafting,omitempty"`
	// Reaction is the owner's emoji on the message, set from the app.
	Reaction  string     `json:"reaction"`
	ReactedAt *time.Time `json:"reactedAt"`
	// Looking is the owner's mark that they are on it, not done: 👀 or ⏳
	// on the message, in the chat or from the app. The message still waits.
	Looking bool `json:"looking,omitempty"`
	// HiddenAt is when the owner put the message away on Home; a newer message from the person brings it back.
	HiddenAt *time.Time `json:"hiddenAt"`
	// Before is the exchange with the person just before this message, in
	// the same thread or conversation; nil when there was none.
	Before *ChatBefore `json:"before,omitempty"`
	// Count is how many messages in a row from the person this one stands
	// for, when more than one: the ID, link, reply and reaction are the
	// newest's, the summary covers them all. Merged names the older ones it
	// took in, so putting it away puts them all away.
	Count  int      `json:"count,omitempty"`
	Merged []string `json:"merged,omitempty"`
}

// ChatBefore is what the owner last wrote to the person before their
// message, and what the person answered then, each in a short summary;
// Thread is that exchange line by line, oldest first, for a look behind a
// toggle.
type ChatBefore struct {
	You    string     `json:"you"`
	Asked  bool       `json:"asked,omitempty"` // the owner's words were a question
	Them   string     `json:"them,omitempty"`
	Thread []ChatLine `json:"thread,omitempty"`
}

// ChatLine is one message of an earlier exchange: the owner's own, or the
// person's (Who), in a short summary.
type ChatLine struct {
	Mine bool   `json:"mine,omitempty"`
	Who  string `json:"who,omitempty"`
	Text string `json:"text"`
}

// ChatContext is one waiting message as it was written and the messages
// around it, read from the team chat when the owner opens the message. It
// is never stored: the app keeps it in memory for a few minutes at most.
type ChatContext struct {
	ID string `json:"id"`
	// Reading says the messages are being read now: ask again shortly.
	Reading bool `json:"reading,omitempty"`
	// Error is one short sentence when the read failed.
	Error string `json:"error,omitempty"`
	// Thread says the messages are the message's thread; otherwise they are
	// the latest of its conversation.
	Thread   bool          `json:"thread,omitempty"`
	Messages []ChatMessage `json:"messages"`
}

// ChatMessage is one message of a ChatContext, its text exactly as written.
type ChatMessage struct {
	Who  string    `json:"who"`
	Mine bool      `json:"mine,omitempty"` // the owner wrote it
	This bool      `json:"this,omitempty"` // the message that waits for the owner
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

type Discussion struct {
	Channel string    `json:"channel"`
	Who     string    `json:"who"`
	Text    string    `json:"text"`
	Open    bool      `json:"open"`
	Time    time.Time `json:"time"`
	Task    string    `json:"task"`
	Link    string    `json:"link"`
}

// Note is one short line on why something the owner set up is not read,
// with at most one link that puts it right. Broken marks something the
// owner set up that fails; without it, a step is only not taken yet.
type Note struct {
	// Text is the state in a few words; Detail is why, shown on a click.
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	Link   string `json:"link,omitempty"`
	Label  string `json:"label,omitempty"`
	Broken bool   `json:"broken,omitempty"`
}

type Chat struct {
	LookedAt *time.Time `json:"lookedAt"`
	Looking  bool       `json:"looking,omitempty"`
	Error    string     `json:"error"`
	// Note is Error with its link, and whether something is broken.
	Note        *Note        `json:"note,omitempty"`
	Items       []ChatItem   `json:"items"`
	Discussions []Discussion `json:"discussions"`
	// Cannot names what the app cannot do with these messages, so its
	// button is not shown: "reply", "react", "task".
	Cannot []string `json:"cannot,omitempty"`
	// More is how many more messages wait than are shown, past the cap.
	More int `json:"more,omitempty"`
}

type Agent struct {
	ID    string    `json:"id"`
	Text  string    `json:"text"`
	Task  string    `json:"task"`
	Since time.Time `json:"since"`
	// About names the work, for an agent that works in the background of a
	// conversation; empty for the one that answers.
	About string `json:"about,omitempty"`
	// Place is the page where this work shows; missing where there is none.
	Place *Place `json:"place,omitempty"`
}

// Place is a page of the app, by its kind and what it is about, and the
// short name it goes by. Kinds: task (its conversation), changes and
// review (a pull request), prs, colleagues (on Home), errors, projects,
// project, note (with Project), assistant, knowledge, learned, app.
type Place struct {
	Kind    string `json:"kind"`
	ID      string `json:"id,omitempty"`
	Project string `json:"project,omitempty"`
	Name    string `json:"name"`
}

type Assistant struct {
	Paused bool    `json:"paused"`
	Agents []Agent `json:"agents"`
}

type QueueItem struct {
	Text string `json:"text"`
	When string `json:"when"` // now, background, overnight
	Task string `json:"task"`
}

type ActivityItem struct {
	Text   string    `json:"text"`
	Detail string    `json:"detail"`
	Time   time.Time `json:"time"`
	Task   string    `json:"task"`
	Kind   string    `json:"kind"`
}

type MorningBrief struct {
	Important []string  `json:"important"`
	Overnight []string  `json:"overnight"`
	Meetings  []Meeting `json:"meetings"`
}

type Alert struct {
	Time time.Time `json:"time"`
	Link string    `json:"link"`
	// Chat is the alert's message in the team chat, as "C0123ABCD/1772358000.000100";
	// empty for an alert from another source. The owner's mark goes there as
	// a reaction, and a reply into its thread.
	Chat string `json:"chat,omitempty"`
}

// ErrorGroup is one error, whenever it came: its alerts share a fingerprint.
type ErrorGroup struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Text    string  `json:"text"`
	Logs    string  `json:"logs"`
	Reacted bool    `json:"reacted"`
	Mark    string  `json:"mark"` // on_it, checked, fine, or empty
	Alerts  []Alert `json:"alerts"`
	// Days says how many alerts came on each day, the newest day first.
	Days []ErrorDay `json:"days"`
	// Source names where the alerts were read; Detail is what it said of
	// the error, nil when it said nothing more than the title.
	Source string       `json:"source"`
	Detail *ErrorDetail `json:"detail,omitempty"`
	// Reaction is who took the error where it was raised, and how; nil
	// when the source did not say (Reacted may still be true).
	Reaction *ErrorReaction `json:"reaction,omitempty"`
	// MarkChat says how the owner's mark stands in the team chat: empty when
	// the reaction is there or there is nothing to say, "here" when the mark
	// is only in the app (no message in the chat, or the connector could not
	// react), "left" when the mark was taken off but its reaction stays.
	MarkChat string `json:"markChat,omitempty"`
	// Note is the owner's own note on the error, kept only in the app.
	Note   string     `json:"note,omitempty"`
	NoteAt *time.Time `json:"noteAt,omitempty"`
	// Reply is the owner's last reply in the thread of the alert, as sent.
	Reply     string     `json:"reply,omitempty"`
	RepliedAt *time.Time `json:"repliedAt,omitempty"`
}

// ErrorReaction is the last reaction to an error where it was raised.
type ErrorReaction struct {
	By    string `json:"by,omitempty"`    // the person's name as the source shows it
	Kind  string `json:"kind"`            // emoji, reply, acknowledged, assigned, resolved, commented
	Emoji string `json:"emoji,omitempty"` // as :eyes:, for an emoji
	Mine  bool   `json:"mine,omitempty"`  // the owner's own
	// Text says it in a few words for the pages: "Anna replied",
	// "Ivan · :eyes:", "You reacted".
	Text string `json:"text"`
}

// ErrorDay is how many alerts of one error came on one day.
type ErrorDay struct {
	Day   string `json:"day"` // as 2026-03-01
	Count int    `json:"count"`
}

// ErrorDetail is what an alert source gave of an error, shown on a tap.
type ErrorDetail struct {
	Message     string     `json:"message,omitempty"`
	Stack       string     `json:"stack,omitempty"`
	Where       string     `json:"where,omitempty"` // file:line or a function
	Service     string     `json:"service,omitempty"`
	Environment string     `json:"environment,omitempty"`
	FirstSeen   *time.Time `json:"firstSeen,omitempty"`
	LastSeen    *time.Time `json:"lastSeen,omitempty"`
	Count       int        `json:"count,omitempty"` // as the source counted it
}

type Errors struct {
	ReadAt  *time.Time   `json:"readAt"`
	Reading bool         `json:"reading"`
	Error   string       `json:"error"`
	Detail  string       `json:"detail,omitempty"` // why, shown on a click
	Partial bool         `json:"partial"`
	Groups  []ErrorGroup `json:"groups"`
}

type RunStep struct {
	Text string `json:"text"`
	Ok   bool   `json:"ok"`
}

type Run struct {
	ID      string     `json:"id"`
	Status  string     `json:"status"` // running, passed, failed, signin
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended"`
	Error   string     `json:"error"`
	Steps   []RunStep  `json:"steps"`
}

type Scenario struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Target   string   `json:"target"`
	Sandbox  string   `json:"sandbox"`
	Reason   string   `json:"reason"`
	Steps    []string `json:"steps"`
	Expected []string `json:"expected"`
	CanRerun bool     `json:"canRerun"`
	Runs     []Run    `json:"runs"`
}

type OvernightRun struct {
	Time time.Time `json:"time"`
	Ok   bool      `json:"ok"`
	Text string    `json:"text"`
}

type ServerInfo struct {
	Online        bool          `json:"online"`
	FreeDiskGB    int           `json:"freeDiskGb"`
	Source        string        `json:"source"`
	LastOvernight *OvernightRun `json:"lastOvernight"`
}

type Cleanup struct {
	LastRun   *time.Time `json:"lastRun"`
	Compacted int        `json:"compacted"`
	StillLong int        `json:"stillLong"`
	Running   bool       `json:"running"`
}

type QuietHours struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Schedule struct {
	TrackerSync bool `json:"trackerSync"`
	Overnight   bool `json:"overnight"`
	// NoCleanup switches the nightly conversation cleanup off. It is the
	// "off" that is stored, so settings saved before the switch existed keep it on.
	NoCleanup bool `json:"noCleanup"`
	// NoBackup switches the nightly backup off (package backup).
	NoBackup bool `json:"noBackup"`
}

type Settings struct {
	Theme         string     `json:"theme"` // system, light, dark
	PingAfterDays int        `json:"pingAfterDays"`
	QuietHours    QuietHours `json:"quietHours"`
	DoNotPing     []string   `json:"doNotPing"`
	Schedule      Schedule   `json:"schedule"`
	Favourites    []string   `json:"favourites"`
	// TaskOrder was an order of tasks set by hand. It is kept so older
	// settings still read, but tasks now stand newest first everywhere
	// (rules.NewestFirst) and nothing follows it.
	TaskOrder []string `json:"taskOrder"`
	// Tracker says which tracker tasks are read from, through the agent's
	// connector: none, jira, linear, github, gitlab, youtrack, asana,
	// clickup, trello, or other (described in TrackerAbout).
	Tracker string `json:"tracker"`
	// TrackerAbout is the tracker in the owner's own words, for "other".
	TrackerAbout string `json:"trackerAbout"`
	// TrackerConnector is the connector's name as the agent lists it; empty
	// means the connector is found by the tracker's name.
	TrackerConnector string `json:"trackerConnector"`
	// TrackerEvery is how often the tracker is read, in minutes: 0 is the
	// usual 15, -1 only when the owner presses refresh.
	TrackerEvery int `json:"trackerEvery"`
	// TrackerStages are the owner's own rules from a tracker's states to the
	// stages of a task, by kind of tracker; a kind without any keeps its
	// usual rules (SPEC 5.2).
	TrackerStages map[string][]StageRule `json:"trackerStages"`
	// AlertSources are where errors are read from; none means errors are
	// not read.
	AlertSources []AlertSource `json:"alertSources"`
	// ErrorsFrom is how older settings named the one chat channel alerts
	// were read from. It is read as an alert source and not kept.
	ErrorsFrom string `json:"errorsFrom,omitempty"`
	// AnswerStyle is the owner's own words on how the assistant should talk
	// to them. It goes along with every request to an agent.
	AnswerStyle string `json:"answerStyle"`
	// MyRules are the owner's standing rules for every agent: the rules of
	// their projects, their style, what must never be done. They go along
	// with every task, review, draft and answer; the answer style above is
	// only how the assistant talks to them.
	MyRules string `json:"myRules"`
	// Team is the team lead's view: off unless the owner turns it on.
	Team TeamSettings `json:"team"`
}

// TeamSettings are the team lead's view. Off, the app neither shows it nor
// reads anything for it.
type TeamSettings struct {
	On bool `json:"on"`
	// People narrows the view to these logins; none means everybody found
	// in the repositories and projects worked on.
	People []string `json:"people"`
	// StuckDays is how many days a pull request may wait for a review, or a
	// task stay in progress, before it is shown as stuck; 0 is the usual 3.
	StuckDays int `json:"stuckDays"`
}

// Team is what the team lead's view shows: one row per person, facts only.
type Team struct {
	ReadAt    time.Time `json:"readAt"`
	StuckDays int       `json:"stuckDays"`
	// From names where it was read, such as GitHub or YouTrack.
	From []string `json:"from"`
	// Problems say in a sentence each what could not be read.
	Problems []string     `json:"problems"`
	People   []TeamPerson `json:"people"`
	// Everyone is every login found, for narrowing the view.
	Everyone []string `json:"everyone"`
}

// TeamPerson is one row of the team lead's view.
type TeamPerson struct {
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	// Now is what they work on: open pull requests and tasks in progress.
	Now []TeamItem `json:"now"`
	// Done counts merged pull requests and closed tasks.
	Merged7  int `json:"merged7"`
	Merged30 int `json:"merged30"`
	Closed7  int `json:"closed7"`
	Closed30 int `json:"closed30"`
	// Stuck is what waits longer than it should, each with the reason.
	Stuck []TeamItem `json:"stuck"`
	// Tags are the person's state in a word or two each, the most urgent
	// first; at most two.
	Tags []TeamTag `json:"tags"`
	// Load says in a word how much they have open: Overloaded, In work or
	// Clear.
	Load string `json:"load"`
	// Attention: a tag asks the lead to act or to nudge.
	Attention bool `json:"attention"`
}

// Tones of a TeamTag and of a stuck TeamItem.
const (
	TeamAct   = "act"   // the lead should step in: blocked, checks fail
	TeamNudge = "nudge" // the person holds up others: reviews owed
	TeamInfo  = "info"  // only to know: waits on a review, takes long
)

// TeamTag is one word or two about a person's state.
type TeamTag struct {
	Tone string `json:"tone"`
	Text string `json:"text"`
}

// Kinds of a TeamItem.
const (
	TeamPull   = "pull"
	TeamTask   = "task"
	TeamReview = "review" // a review asked of the person
)

// TeamItem is one pull request, task or review request in the team view.
type TeamItem struct {
	Kind  string    `json:"kind"`
	Title string    `json:"title"`
	Ref   string    `json:"ref"` // owner/name#12, APP-3
	Link  string    `json:"link,omitempty"`
	Since time.Time `json:"since"`
	// Why says why it is stuck, in a few words; empty in Now.
	Why string `json:"why,omitempty"`
	// Tone is how much a stuck item asks of the lead; empty in Now.
	Tone string `json:"tone,omitempty"`
	// What the source says of it: a draft or approved pull request, one
	// whose checks fail, a task the tracker marks blocked.
	Draft      bool `json:"draft,omitempty"`
	Approved   bool `json:"approved,omitempty"`
	ChecksFail bool `json:"checksFail,omitempty"`
	Blocked    bool `json:"blocked,omitempty"`
}

// StageRule says which stage of a task a state of the tracker is.
type StageRule struct {
	State string `json:"state"` // the state's name, as the tracker shows it
	Stage int    `json:"stage"` // 0 (not started) to 5
}

// AlertSource is one place errors are read from, through the agent.
type AlertSource struct {
	// ID is given by the app from what the source is; another place is
	// another source.
	ID   string `json:"id"`
	Kind string `json:"kind"` // chat, sentry, pagerduty, datadog, grafana, gcp, other
	// Place is, by kind: the chat channel; the Sentry organization, or
	// organization/project; the PagerDuty service; the Datadog monitors'
	// tag or name; the Grafana address; the Google Cloud project.
	Place string `json:"place,omitempty"`
	// Filter narrows what is read: a Cloud Logging filter for gcp.
	Filter string `json:"filter,omitempty"`
	// Connector is the connector's name as the agent lists it; empty means
	// it is found by the kind's name.
	Connector string `json:"connector,omitempty"`
	// About is the source in the owner's own words, for "other".
	About string `json:"about,omitempty"`
}

// Reading names the reads under way, by the block they fill.
type Reading struct {
	Code    bool `json:"code,omitempty"`    // the pull requests and reviews, from the code hosts
	Tracker bool `json:"tracker,omitempty"` // the tracker's tasks
	Chat    bool `json:"chat,omitempty"`    // the team chat
	Alerts  bool `json:"alerts,omitempty"`  // the alert channels
}

// Facts is everything a data source knows at one moment.
type Facts struct {
	FetchedAt time.Time `json:"fetchedAt"`
	// Knowledge is what the owner gave the assistant to know; missing where
	// nothing can be given (the test data).
	Knowledge *Knowledge `json:"knowledge,omitempty"`
	Learned   *Learned   `json:"learned,omitempty"`
	// CodeHost says how fresh the pull requests read from the code host
	// are; missing where none is connected.
	CodeHost *CodeHost `json:"codeHost,omitempty"`
	// Reading says which blocks are being read right now: each page shows
	// a quiet "reading…" by a block until its read lands, and the rest at
	// once with what was read before.
	Reading      Reading      `json:"reading"`
	Owner        Owner        `json:"owner"`
	People       []Person     `json:"people"`
	Repositories []Repository `json:"repositories"`
	Projects     []Project    `json:"projects"`
	// HiddenProjects are the projects the owner put away: shown nowhere
	// but in the list they are brought back from.
	HiddenProjects []HiddenProject `json:"hiddenProjects,omitempty"`
	Tasks          []Task          `json:"tasks"`
	PullRequests   []PullRequest   `json:"pullRequests"`
	// OtherPulls are the owner's pull requests in repositories not worked
	// on: they are shown nowhere but on the task they name.
	OtherPulls []PullRequest `json:"-"`
	// ClosedPulls are the pull requests the owner closed from the app
	// lately, newest first, each with the reason the owner gave.
	ClosedPulls      []PullRequest         `json:"closedPulls,omitempty"`
	LineNotes        []LineNote            `json:"lineNotes"`
	ReviewerThreads  []ReviewerThread      `json:"reviewerThreads"`
	Questions        []Question            `json:"questions"`
	OutgoingMessages []OutgoingMessage     `json:"outgoingMessages"`
	WaitingAnswers   []WaitingAnswer       `json:"waitingAnswers"`
	ReviewRequests   []ReviewRequest       `json:"reviewRequests"`
	Accesses         []Access              `json:"accesses"`
	Chat             Chat                  `json:"chat"`
	Assistant        Assistant             `json:"assistant"`
	Queue            []QueueItem           `json:"queue"`
	Usage            Usage                 `json:"usage"`
	Activity         []ActivityItem        `json:"activity"`
	MorningBrief     MorningBrief          `json:"morningBrief"`
	Errors           Errors                `json:"errors"`
	UIScenarios      map[string][]Scenario `json:"uiScenarios"`
	Server           ServerInfo            `json:"server"`
	Cleanup          Cleanup               `json:"cleanup"`
	Settings         Settings              `json:"settings"`
	// Setup and Capabilities are filled by the owner's own data source; the
	// test data fills only Setup.Picks, its own lists to pick from.
	Setup        *Setup       `json:"setup,omitempty"`
	Capabilities []Capability `json:"capabilities,omitempty"`
	// Backup is filled by the owner's own data source only (package backup).
	Backup *Backup `json:"backup,omitempty"`
	// TicketLinks opens in the tracker the tickets pull requests are for that
	// are no task of the owner's (a task has its own link), where the
	// tracker's address is known.
	TicketLinks map[string]string `json:"ticketLinks,omitempty"`
}

// Ticket is the tracker text of one task, read on demand.
type Ticket struct {
	Reporter    string          `json:"reporter"`
	Created     time.Time       `json:"created"`
	Description string          `json:"description"`
	Comments    []TicketComment `json:"comments"`
	Short       *TicketShort    `json:"short,omitempty"`
}

type TicketComment struct {
	Who  string    `json:"who"`
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

type TicketShort struct {
	What      string    `json:"what"`
	Needed    []string  `json:"needed"`
	WrittenAt time.Time `json:"writtenAt"`
}

// Conversation states.
const (
	ConvWorking = "working"
	ConvWaiting = "waiting"
	ConvDone    = "done"
	ConvError   = "error"
	ConvIdle    = "idle"
)

type TurnStep struct {
	Text string `json:"text"`
}

type ConversationTurn struct {
	Role   string     `json:"role"` // owner, assistant, event
	Text   string     `json:"text"`
	Time   time.Time  `json:"time"`
	Steps  []TurnStep `json:"steps,omitempty"`
	Tokens int        `json:"tokens,omitempty"` // what an answer cost, where the agent says so
	Files  []Attached `json:"files,omitempty"`  // what the owner sent with the message
}

// Attached is a picture, a voice message or a video the owner sent with a
// message. Text is what is said in a recording; Stills is how many pictures
// were taken out of a video for the agent.
type Attached struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // picture, voice, video
	Name    string `json:"name,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
	Text    string `json:"text,omitempty"`
	Stills  int    `json:"stills,omitempty"`
}

// Usage is what the agents have spent today and over the week, by model,
// and how full their plans' limits are where an agent reports them.
type Usage struct {
	Today  int          `json:"today"` // tokens since midnight
	Week   int          `json:"week"`  // tokens over the last seven days, today counted
	Models []ModelSpent `json:"models"`
	Limits []UsageLimit `json:"limits"`
	// Quiet are the agents that say nothing about limits, with why, in
	// one line each: "Gemini does not report its limits."
	Quiet []string `json:"quiet"`
}

// ModelSpent is what one model cost: new tokens in, tokens out, and what
// was read again from the cache, which costs far less.
type ModelSpent struct {
	Engine string `json:"engine"` // the agent's name: "Claude Code"
	Model  string `json:"model"`  // "Opus 4.7", "gpt-5.5-codex"
	Today  Tokens `json:"today"`
	Week   Tokens `json:"week"`
}

type Tokens struct {
	Input  int `json:"input"`
	Output int `json:"output"`
	Cache  int `json:"cache"`
}

// UsageLimit is one window of a plan's limit.
type UsageLimit struct {
	Engine string     `json:"engine,omitempty"` // the agent's name
	Name   string     `json:"name"`             // "5-hour window", "Week", "Week, Opus"
	Used   int        `json:"used"`             // percent, 0 to 100
	Resets *time.Time `json:"resets"`
}

type Conversation struct {
	Name  string             `json:"name"`
	State string             `json:"state"`
	Turns []ConversationTurn `json:"turns"`
	// Background lists the work handed to background agents that has not
	// reported yet, oldest first. The conversation stays free meanwhile.
	Background []Agent `json:"background,omitempty"`
}

// DiffLine is one line of a diff: context, added or removed.
type DiffLine struct {
	Kind string `json:"kind"` // ctx, add, del, cut
	Old  int    `json:"old,omitempty"`
	New  int    `json:"new,omitempty"`
	Text string `json:"text"`
}

type DiffFile struct {
	Name    string     `json:"name"`
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Lines   []DiffLine `json:"lines"`
}

// CodeAsk says what of a pull request's code is wanted: one file, the
// lines on which a name stands, or, with neither, the list of files.
type CodeAsk struct {
	File string
	Word string
}

// Code is the code of a pull request as its latest commit holds it.
type Code struct {
	Files []string   `json:"files,omitempty"` // every file of the project
	File  string     `json:"file,omitempty"`
	Text  string     `json:"text,omitempty"` // the whole file
	Word  string     `json:"word,omitempty"`
	Found []CodeLine `json:"found,omitempty"` // where the name stands
	More  bool       `json:"more,omitempty"`  // there were more lines than are returned
	// Note says what the reader should know about what they see, such as
	// that the demo holds only the changed parts of a file.
	Note string `json:"note,omitempty"`
}

// CodeLine is one line of a file.
type CodeLine struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// CodeHost is the state of reading the code host.
type CodeHost struct {
	ReadAt  *time.Time `json:"readAt"`            // when it was last read; nil before the first reading ends
	Reading bool       `json:"reading,omitempty"` // the first reading is under way
	Problem string     `json:"problem,omitempty"` // why the last reading gave nothing new
	Names   string     `json:"names,omitempty"`   // the code hosts that are read, in words
	// Asked says the reviews asked of the owner could not be read, though
	// the rest was; empty when they were.
	Asked string `json:"asked,omitempty"`
}

// Knowledge is what the owner gave the assistant to know: archives of
// their own notes and exports, kept as files on this machine.
type Knowledge struct {
	Archives []KnowledgeArchive `json:"archives"`
	// Summary is what an assistant wrote after reading them; it goes along
	// with every question. Stale: the archives changed since.
	Summary   string     `json:"summary"`
	SummaryAt *time.Time `json:"summaryAt"`
	Stale     bool       `json:"stale"`
	Reading   bool       `json:"reading"`           // an assistant is reading them now
	Problem   string     `json:"problem,omitempty"` // why the last reading gave no summary
	MaxUpload int64      `json:"maxUpload"`         // bytes one upload may have
	MaxFile   int64      `json:"maxFile"`           // bytes of one file kept from inside an archive
	// Pretend: the test data. A file that is chosen stays on the owner's
	// disk, and only its name and size are shown.
	Pretend bool `json:"pretend,omitempty"`
	// Projects are the projects the last reading found in the files; each
	// is one of the projects shown, the tracker's of the same name or
	// tickets, or one of its own (MergeKnown).
	Projects []KnownProject `json:"projects,omitempty"`
	// Folder is the folder of notes on this machine the knowledge is read
	// from, when the owner connected one; it is read, never changed.
	Folder  *KnowledgeFolder `json:"folder,omitempty"`
	Syncing bool             `json:"syncing,omitempty"` // the folder is being read again now
	// Main are the folders the owner marked as main: they come first and
	// are read in full. Folders are those that can be marked.
	Main    []string `json:"main"`
	Folders []string `json:"folders"`
}

// KnowledgeFolder is the owner's notes folder the knowledge is read from.
type KnowledgeFolder struct {
	Path    string     `json:"path"`
	ReadAt  *time.Time `json:"readAt"`            // when it was last read
	Every   int        `json:"every"`             // minutes between readings
	Problem string     `json:"problem,omitempty"` // why the last reading failed
}

// Learned is what an assistant wrote down after studying the owner's
// repositories and the reviews in them: how the code is written there, what
// reviewers ask for, what not to copy, and how the owner writes. It goes
// along with the work in those repositories and with what is drafted for
// other people. The owner can change every note.
type Learned struct {
	Studying string        `json:"studying,omitempty"` // what is being studied right now, in words
	Voice    LearnedNote   `json:"voice"`
	Chat     *LearnedNote  `json:"chat,omitempty"` // how the owner writes in the team chat; there once the chat was read
	Repos    []LearnedNote `json:"repos"`
}

// LearnedNote is one note: about a repository, or about how the owner writes.
type LearnedNote struct {
	ID      string     `json:"id"` // "voice", "chat", or "repo:" and the repository's name
	Name    string     `json:"name"`
	Text    string     `json:"text"`
	At      *time.Time `json:"at"`
	Edited  bool       `json:"edited,omitempty"`  // the owner changed it by hand; a study of everything leaves it alone
	Missing string     `json:"missing,omitempty"` // what could not be read for it
	Problem string     `json:"problem,omitempty"` // why the last study gave nothing
}

// KnowledgeArchive is one upload: a zip unpacked, or a single text file.
type KnowledgeArchive struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Files   int       `json:"files"`
	Bytes   int64     `json:"bytes"`
	Skipped int       `json:"skipped"`        // left out: not text, too large, or unsafe
	Left    []LeftOut `json:"left,omitempty"` // the first of them, each with why
	Added   time.Time `json:"added"`
	Folder  string    `json:"folder,omitempty"` // the folder on this machine it is a copy of
}

// LeftOut is a file of an archive that was not kept, and why.
type LeftOut struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

// LookingEmoji says whether an emoji, by its character or its chat name
// (eyes, :hourglass:, eyes::skin-tone-2), means "I am looking at it":
// the owner is on it and still owes an answer. Any other reaction answers.
func LookingEmoji(e string) bool {
	e = strings.ToLower(strings.Trim(strings.TrimSpace(e), ":"))
	if name, _, ok := strings.Cut(e, "::"); ok {
		e = name // a skin tone
	}
	e = strings.TrimSuffix(e, "\ufe0f")
	switch e {
	case "👀", "👁", "⏳", "⌛", "🔍", "🔎",
		"eyes", "eye", "hourglass", "hourglass_flowing_sand", "mag", "mag_right":
		return true
	}
	return false
}
