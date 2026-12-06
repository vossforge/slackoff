// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package action validates the requests the client sends to change
// something. One action is one JSON object with a known type.
package action

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/vossforge/slackoff/internal/model"
)

// Limits, in characters.
const (
	MaxBody        = 1_000_000 // the whole request
	MaxText        = 10_000    // any text field, unless said otherwise
	MaxAttachments = 8         // pictures, voice messages and videos of one message

	maxAttachmentName = 64
	CutMessage        = 4_000  // questions and chat messages are cut to this
	MaxPlan           = 20_000 // a plan the owner wrote or changed
	MaxLearned        = 4_000  // one note about a repository or about how the owner writes
	CutLineNote       = 5_000
	CutThreadReply    = 20_000
	MaxTitle          = 200   // the title of a new task
	MaxCloseReason    = 2_000 // why the owner closes a pull request: a few words, a link
	MaxErrorNote      = 2_000 // the owner's own note on an error
	MaxAnswerStyle    = 2_000 // the owner's words on how to talk to them
	MaxMyRules        = 6_000 // the owner's standing rules for every agent
	MaxReviewers      = 300
	MaxScenario       = 1_000
	MaxName           = 120
	MaxSkill          = 40 // letters of a skill's name
	MaxSnoozeDays     = 365
	MaxListEntries    = 2_000
	MaxTeamPeople     = 200 // people the team view may be narrowed to
	MaxTeamStuckDays  = 90
	MinSecret         = 20 // a sign-in pasted by the owner, such as a token
	MaxSecret         = 400
	MinCode           = 8 // the code a sign-in page shows, pasted back
)

var models = set("", "auto", "opus", "fable", "sonnet", "haiku", "codex", "gemini")
var efforts = set("", "auto", "low", "medium", "high", "xhigh", "max")
var themes = set("system", "light", "dark")
var marks = set("", "on_it", "checked", "fine")
var modes = set("demo", "real")

// The three ways the owner hands a reviewer's comment to the assistant.
const (
	WorkDiscuss = "discuss" // read it and answer; change nothing
	WorkQuick   = "quick"   // change it and commit; no second review
	WorkFull    = "full"    // change it, test it, have it reviewed again
)

var threadWork = set(WorkDiscuss, WorkQuick, WorkFull)

// Trackers are the trackers tasks can be read from; "agent" is how older
// settings said "the tracker connected in the agent", read as "other".
var Trackers = []string{"jira", "linear", "github", "gitlab", "youtrack", "asana", "clickup", "trello", "other"}

var trackers = set(append([]string{"none", "agent"}, Trackers...)...)

// AlertKinds are the kinds of place errors can be read from.
var AlertKinds = []string{"chat", "sentry", "pagerduty", "datadog", "grafana", "gcp", "other"}

var alertKinds = set(AlertKinds...)

// TrackerEvery are how often, in minutes, the tracker may be read: 0 is
// the usual 15, -1 only when the owner presses refresh.
var TrackerEvery = []int{-1, 0, 2, 5, 15, 30, 60}

// The bounds of what the owner writes into the settings of the reads.
const (
	MaxAbout        = 300 // a tracker or a source in the owner's words
	MaxFilter       = 1000
	MaxStageRules   = 30
	MaxAlertSources = 10
	maxConnector    = 80
)

var (
	sentryPlace  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}(/[a-z0-9][a-z0-9._-]{0,99})?$`)
	gcpProject   = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	grafanaPlace = regexp.MustCompile(`^https://[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?(/[A-Za-z0-9._~-]+)*$`)
)

// StagesPatch sets the owner's rules for one kind of tracker; no rules
// bring back its usual ones.
type StagesPatch struct {
	Kind  string            `json:"kind"`
	Rules []model.StageRule `json:"rules"`
}

func set(v ...string) map[string]bool {
	m := map[string]bool{}
	for _, s := range v {
		m[s] = true
	}
	return m
}

// SettingsPatch changes only the keys that are present.
type SettingsPatch struct {
	Theme         *string   `json:"theme"`
	PingAfterDays *int      `json:"pingAfterDays"`
	QuietFrom     *string   `json:"quietFrom"`
	QuietTo       *string   `json:"quietTo"`
	DoNotPing     *[]string `json:"doNotPing"`
	TrackerSync   *bool     `json:"trackerSync"`
	Overnight     *bool     `json:"overnight"`
	Cleanup       *bool     `json:"cleanup"`
	Backup        *bool     `json:"backup"`
	AnswerStyle   *string   `json:"answerStyle"`
	MyRules       *string   `json:"myRules"`
	Favourites    *[]string `json:"favourites"`
	TaskOrder     *[]string `json:"taskOrder"`
	Tracker       *string   `json:"tracker"`
	// TrackerAbout, TrackerConnector, TrackerEvery and TrackerStages are
	// as in model.Settings.
	TrackerAbout     *string              `json:"trackerAbout"`
	TrackerConnector *string              `json:"trackerConnector"`
	TrackerEvery     *int                 `json:"trackerEvery"`
	TrackerStages    *StagesPatch         `json:"trackerStages"`
	AlertSources     *[]model.AlertSource `json:"alertSources"`
	// TeamOn, TeamPeople and TeamStuckDays are model.TeamSettings.
	TeamOn        *bool     `json:"teamOn"`
	TeamPeople    *[]string `json:"teamPeople"`
	TeamStuckDays *int      `json:"teamStuckDays"`
}

// Action is one validated request.
type Action struct {
	Type          string         `json:"type"`
	Task          string         `json:"task"`
	PR            string         `json:"pr"`
	ID            string         `json:"id"`
	Draft         string         `json:"draft"`
	Scope         string         `json:"scope"`
	Page          string         `json:"page"`
	Skill         string         `json:"skill"`
	About         string         `json:"about"`
	Text          string         `json:"text"`
	File          string         `json:"file"`
	Line          int            `json:"line"`
	Side          string         `json:"side"`
	Answer        string         `json:"answer"`
	Days          float64        `json:"days"`
	Mark          string         `json:"mark"`
	Verdict       string         `json:"verdict"`
	IncludeDrafts bool           `json:"includeDrafts"`
	Model         string         `json:"model"`
	Effort        string         `json:"effort"`
	Mode          string         `json:"mode"`
	Settings      *SettingsPatch `json:"settings"`
	// Secret is a sign-in the owner pasted. It is handed to the vault and
	// must never be logged, shown or put into an error text.
	Secret string `json:"secret"`
	// Address is where a code host with an address of its own lives.
	Address string `json:"address"`
	// Attachments names the pictures, voice messages and videos sent with
	// a message, by the names the app gave them when they were uploaded.
	Attachments []string `json:"attachments"`
	// Bytes is the size of a file the owner chose while looking at the
	// test data, where the file itself is not sent.
	Bytes int64 `json:"bytes"`
}

// spec says what one action type needs.
type spec struct {
	need    []string // fields that must not be empty
	cut     int      // text is cut to this many characters
	max     int      // text longer than this is refused (default MaxText)
	picker  bool     // accepts model and effort
	files   bool     // accepts attachments; with one, the text may be empty
	special func(*Action) error
}

var specs = map[string]spec{
	// a task the owner writes in the app: the project it belongs to and what should be done
	"task.add":   {need: []string{"scope", "text"}, cut: CutMessage, max: MaxBody},
	"task.start": {need: []string{"task"}, picker: true},
	// the plan is written overnight, in the quiet hours, instead of now
	"task.night": {need: []string{"task"}},
	// the owner agrees with the plan: the assistant may write code now
	"task.build": {need: []string{"task"}, picker: true},
	// the owner rewrites the plan with their own hands, before agreeing with it
	"task.plan":         {need: []string{"task", "text"}, max: MaxPlan},
	"task.message":      {need: []string{"task", "text"}, cut: CutMessage, max: MaxBody, picker: true, files: true},
	"task.approve":      {need: []string{"task"}},
	"task.close":        {need: []string{"task"}, special: checkClose},
	"task.fixConflicts": {need: []string{"task"}},
	"task.release":      {need: []string{"task"}, picker: true},
	"ask":               {need: []string{"scope", "text"}, cut: CutMessage, max: MaxBody, picker: true, files: true, special: checkAsk},
	// what the owner gave the assistant to know: remove one archive, or have it read and summed up
	"knowledge.try":    {need: []string{"text"}, cut: 200}, // the test data's stand-in for giving a file: its name, and its size in bytes
	"knowledge.remove": {need: []string{"id"}},
	"knowledge.read":   {},
	// a folder of notes on this machine, read and never changed: its full path; then read again now; and the folders that come first, one per line
	"knowledge.folder": {need: []string{"text"}, max: 1000},
	"knowledge.sync":   {},
	"knowledge.main":   {max: 4000},
	// study the repositories and the reviews in them; with an id, one note again
	"learn.study": {},
	// the owner's own wording of one note; an empty text removes it
	"learn.edit":       {need: []string{"id"}, max: MaxLearned},
	"assistant.stop":   {},
	"assistant.resume": {},
	"queue.remove":     {need: []string{"text"}},
	"conversation.new": {need: []string{"scope"}, special: checkScope},
	"note.add":         {need: []string{"pr", "file", "text"}, cut: CutLineNote, max: MaxBody, special: checkLine},
	// the dialogue under a line: the owner replies, closes it, opens it again
	"note.reply":     {need: []string{"id", "text"}, cut: CutLineNote, max: MaxBody},
	"note.resolve":   {need: []string{"id"}},
	"note.reopen":    {need: []string{"id"}},
	"line.comment":   {need: []string{"pr", "file", "text"}, cut: CutThreadReply, max: MaxBody, special: checkLine},
	"thread.publish": {need: []string{"id"}, cut: CutThreadReply, max: MaxBody},
	// the fix a drafted reply speaks of pushed to the pull request's branch, then the reply posted: one click of the owner's
	"thread.pushReply": {need: []string{"id"}, cut: CutThreadReply, max: MaxBody},
	"ticket.comment":   {need: []string{"task", "text"}, cut: CutThreadReply, max: MaxBody},
	"chat.reply":       {need: []string{"id", "text"}, max: CutMessage},
	// a reminder to someone the owner waits for: the project, the person, what it is about, the owner's words
	"remind": {need: []string{"scope", "id", "about", "text"}, max: CutMessage},
	// a document for a project, written by the assistant: the project, the kind, optionally the task and the owner's wishes
	"document.write": {need: []string{"scope", "mode"}, cut: CutMessage, max: MaxBody, picker: true, special: checkDocument},
	// the overview of a project written by the assistant, which only reads; asked again, written anew
	"project.overview": {need: []string{"scope"}, picker: true},
	// which of the owner's notes is the project's own; an empty text lets the app find it
	"project.note": {need: []string{"scope"}, max: 1000},
	// a reply written by the assistant for the owner to edit (text: a hint, optional), and an emoji on the message
	"chat.draft": {need: []string{"id"}, cut: CutMessage, max: MaxBody, picker: true},
	"chat.react": {need: []string{"id", "text"}, special: checkReaction},
	// the owner's reaction taken off the message again
	"chat.unreact": {need: []string{"id"}},
	"chat.hide":    {need: []string{"id"}},
	"chat.unhide":  {need: []string{"id"}},
	"chat.task":    {need: []string{"id", "text"}, max: MaxTitle},
	"thread.skip":  {need: []string{"id"}},
	// a reviewer's comment handed to the assistant of the task: talk it over, fix it quickly, or fix it and check it
	"thread.work":      {need: []string{"id", "mode"}, cut: CutMessage, max: MaxBody, picker: true, special: checkThreadWork},
	"pr.merge":         {need: []string{"pr"}},
	"pr.addReviewers":  {need: []string{"pr", "text"}, max: MaxReviewers},
	"review.start":     {need: []string{"id"}, picker: true},
	"review.ask":       {need: []string{"id", "text"}, cut: CutMessage, max: MaxBody, picker: true, files: true},
	"review.dropDraft": {need: []string{"id", "draft"}},
	"review.comment":   {need: []string{"id", "file", "text"}, cut: CutThreadReply, max: MaxBody, special: checkLine},
	"review.editDraft": {need: []string{"id", "draft", "text"}, cut: CutThreadReply, max: MaxBody},
	"review.submit":    {need: []string{"id", "verdict"}, special: checkVerdict},
	"question.answer":  {need: []string{"id", "answer"}, special: cutAnswer},
	"question.snooze":  {need: []string{"id"}, special: checkSnooze},
	"message.sent":     {need: []string{"id"}},
	"access.signIn":    {need: []string{"id"}},
	"error.mark":       {need: []string{"id"}, special: checkMark},
	// a reply of the owner's in the thread of an error's alert in the team chat
	"error.reply": {need: []string{"id", "text"}, max: CutMessage},
	// the owner's own note on an error, kept only in the app; an empty one takes it away
	"error.note":      {need: []string{"id"}, max: MaxErrorNote},
	"settings.update": {},
	"context.refresh": {},
	"cleanup.run":     {},
	"backup.run":      {},
	"demo.reset":      {},

	// the merge conflict of a pull request no task holds: the assistant fixes it in a folder of its own, the owner pushes the fix
	"pr.fixConflicts": {need: []string{"pr"}, picker: true},
	"pr.pushFix":      {need: []string{"pr"}},
	// the owner closes one of the owner's own pull requests on the code host, saying why: the reason goes to
	// the pull request as the owner's comment first, and the app keeps it; the branch stays
	"pr.close": {need: []string{"pr", "text"}, max: MaxCloseReason},
	// a question about one of the owner's own published pull requests, a line of it most often; read-only, with or without a task
	"pr.ask": {need: []string{"pr", "text"}, cut: CutMessage, max: MaxBody, picker: true},
	// the owner asks the code host to run the failed, cancelled or stale checks of the owner's own pull request again
	"pr.rerunChecks": {need: []string{"pr"}},
	// the assistant runs the tests and lint of a pull request's head (the owner's own, or one the owner reviews) in a folder of its own; it pushes and posts nothing
	"pr.test": {need: []string{"pr"}, picker: true},

	"mode.set":               {need: []string{"mode"}, special: checkMode},
	"setup.engine":           {need: []string{"id"}},
	"setup.finish":           {},
	"setup.repos":            {need: []string{"text"}}, // the folder with the owner's repositories, named on the first start
	"setup.connectors":       {},
	"setup.signin":           {need: []string{"id"}},
	"setup.signin.code":      {need: []string{"secret"}, special: checkCode},
	"setup.signin.cancel":    {},
	"setup.agentkey":         {need: []string{"id", "secret"}, special: checkKey},
	"setup.agentkey.remove":  {need: []string{"id"}},
	"integration.connect":    {need: []string{"id", "secret"}, special: checkSecret},
	"integration.disconnect": {need: []string{"id"}},
	"integration.check":      {},

	"pick.set":    {need: []string{"scope", "id", "mode"}, special: checkPick},
	"pick.list":   {need: []string{"scope"}, special: checkPickScope},
	"pick.search": {need: []string{"scope", "text"}, special: checkPickSearch},
	"repos.get":   {},
}

// checkPickSearch lets a search of the repositories through, short.
func checkPickSearch(a *Action) error {
	if a.Scope != "repo" {
		return errors.New("only repositories are searched on their host")
	}
	if utf8.RuneCountInString(a.Text) > 100 {
		return errors.New("the search is too long")
	}
	return nil
}

// What can be picked, and the states it can be in.
// "shown" is a project as the pages show it: shown, or hidden by the owner.
var pickScopes = set("repo", "project", "shown")
var pickModes = set(model.PickWorking, model.PickOther, model.PickHidden)

func checkPickScope(a *Action) error {
	if !pickScopes[a.Scope] {
		return errors.New("pick a repository or a project")
	}
	return nil
}

func checkPick(a *Action) error {
	if err := checkPickScope(a); err != nil {
		return err
	}
	if !pickModes[a.Mode] {
		return errors.New("a repository or a project is worked on, among the others, or hidden")
	}
	if a.Scope == "shown" && a.Mode == model.PickWorking {
		return errors.New("a project is shown or hidden")
	}
	if utf8.RuneCountInString(a.ID) > MaxName*2 {
		return errors.New("the name is too long")
	}
	return nil
}

// Types lists every known action type.
func Types() []string {
	out := make([]string, 0, len(specs))
	for t := range specs {
		out = append(out, t)
	}
	return out
}

// Parse validates one request body. The error text is safe to show.
func Parse(body []byte) (Action, error) {
	var a Action
	if utf8.RuneCount(body) > MaxBody {
		return a, errors.New("the request is too large")
	}
	trimmed := strings.TrimSpace(string(body))
	if !strings.HasPrefix(trimmed, "{") {
		return a, errors.New("an action must be a JSON object")
	}
	if err := json.Unmarshal(body, &a); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return a, fmt.Errorf("the field %q has the wrong type", te.Field)
		}
		return a, errors.New("the request is not valid JSON")
	}
	sp, ok := specs[a.Type]
	if !ok {
		return a, fmt.Errorf("unknown action %q", a.Type)
	}
	if !sp.files {
		a.Attachments = nil
	}
	if len(a.Attachments) > MaxAttachments {
		return a, fmt.Errorf("a message takes at most %d attachments", MaxAttachments)
	}
	for _, id := range a.Attachments {
		if id == "" || len(id) > maxAttachmentName {
			return a, errors.New("an attachment has no valid name")
		}
	}
	for _, name := range sp.need {
		if name == "text" && len(a.Attachments) > 0 {
			continue // what is attached is the message
		}
		if strings.TrimSpace(a.field(name)) == "" {
			return a, fmt.Errorf("%q is missing", name)
		}
	}
	for _, name := range []string{"task", "pr", "id", "draft", "scope", "page", "about", "file", "answer"} {
		if utf8.RuneCountInString(a.field(name)) > MaxText {
			return a, fmt.Errorf("%q is too long", name)
		}
	}
	max := sp.max
	if max == 0 {
		max = MaxText
	}
	if n := utf8.RuneCountInString(a.Text); n > max {
		return a, fmt.Errorf("the text is too long: %d characters, the limit is %d", n, max)
	}
	if sp.cut > 0 {
		a.Text = Cut(a.Text, sp.cut)
	}
	if !sp.picker {
		a.Model, a.Effort = "", ""
	}
	if a.Type != "ask" {
		a.Skill = ""
	}
	if a.Type != "integration.connect" && a.Type != "setup.signin.code" && a.Type != "setup.agentkey" {
		a.Secret = "" // a secret sent with anything else is dropped at once
	}
	if !models[a.Model] {
		return a, fmt.Errorf("unknown model %q", a.Model)
	}
	if !efforts[a.Effort] {
		return a, fmt.Errorf("unknown effort %q", a.Effort)
	}
	if sp.special != nil {
		if err := sp.special(&a); err != nil {
			return a, err
		}
	}
	if a.Type == "settings.update" {
		patch, err := ParseSettings(body)
		if err != nil {
			return a, err
		}
		a.Settings = patch
	}
	return a, nil
}

func (a *Action) field(name string) string {
	switch name {
	case "task":
		return a.Task
	case "pr":
		return a.PR
	case "id":
		return a.ID
	case "draft":
		return a.Draft
	case "scope":
		return a.Scope
	case "page":
		return a.Page
	case "about":
		return a.About
	case "text":
		return a.Text
	case "file":
		return a.File
	case "answer":
		return a.Answer
	case "verdict":
		return a.Verdict
	case "mode":
		return a.Mode
	case "secret":
		return a.Secret
	}
	return ""
}

// Cut shortens s to at most n characters.
func Cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// checkAsk also looks at the skill a question names: only the general
// conversation uses one, and its name is a plain word.
func checkAsk(a *Action) error {
	if err := checkScope(a); err != nil {
		return err
	}
	if a.Skill == "" {
		return nil
	}
	if a.Scope != "general" {
		return errors.New("a skill is used in the general conversation")
	}
	if len(a.Skill) > MaxSkill || strings.Trim(a.Skill, "abcdefghijklmnopqrstuvwxyz-") != "" {
		return errors.New("unknown skill")
	}
	return nil
}

func checkScope(a *Action) error {
	if a.Scope != "general" && a.Scope != "app" && !strings.HasPrefix(a.Scope, "project:") {
		return errors.New("a question goes to the general conversation, to a project's one, or to the one that changes the app")
	}
	if utf8.RuneCountInString(a.Scope) > MaxName {
		return errors.New("the conversation name is too long")
	}
	return nil
}

// Reactions are the emoji the owner can put on a chat message from the app.
var Reactions = []string{"👍", "✅", "👀", "🙏", "❤️"}

func checkReaction(a *Action) error {
	a.Text = strings.TrimSpace(a.Text)
	if !slices.Contains(Reactions, a.Text) {
		return errors.New("unknown reaction")
	}
	return nil
}

// DocumentKinds are the documents the owner can ask for, with the words used as their titles.
var DocumentKinds = map[string]string{
	"summary":  "Summary",
	"design":   "Design note",
	"release":  "Release notes",
	"handover": "Handover",
	"other":    "Document",
}

func checkDocument(a *Action) error {
	if _, ok := DocumentKinds[a.Mode]; !ok {
		return errors.New("unknown kind of document")
	}
	if a.Mode == "other" && strings.TrimSpace(a.Text) == "" {
		return errors.New("say what the document should be about")
	}
	return nil
}

func checkLine(a *Action) error {
	if a.Line < 0 {
		return errors.New("the line number is wrong")
	}
	if a.Side == "" {
		a.Side = "new"
	}
	if a.Side != "new" && a.Side != "old" {
		return errors.New("the side must be new or old")
	}
	return nil
}

func checkVerdict(a *Action) error {
	if a.Verdict != "approve" && a.Verdict != "changes" && a.Verdict != "comment" {
		return errors.New("a review approves or requests changes, or only comments")
	}
	return nil
}

func cutAnswer(a *Action) error {
	a.Answer = Cut(a.Answer, CutMessage)
	return nil
}

func checkSnooze(a *Action) error {
	if !(a.Days > 0) || a.Days > MaxSnoozeDays {
		return fmt.Errorf("snooze for more than 0 and at most %d days", MaxSnoozeDays)
	}
	return nil
}

func checkThreadWork(a *Action) error {
	if !threadWork[a.Mode] {
		return errors.New("say whether to discuss it, fix it quickly, or fix it and check it")
	}
	return nil
}

// CloseLose is the owner's word that work kept nowhere else may go.
const CloseLose = "lose"

func checkClose(a *Action) error {
	if a.Mode != "" && a.Mode != CloseLose {
		return errors.New("a task is closed, or closed although work would be lost")
	}
	return nil
}

func checkMode(a *Action) error {
	if !modes[a.Mode] {
		return errors.New("the mode is either demo or real")
	}
	return nil
}

// checkCode accepts what the code a sign-in page shows can be: plain
// visible characters without spaces. Its errors never quote the value.
func checkCode(a *Action) error {
	a.Secret = strings.TrimSpace(a.Secret)
	if n := len(a.Secret); n < MinCode || n > MaxSecret {
		return errors.New("this does not look like the code from the sign-in page: copy it whole")
	}
	for _, r := range a.Secret {
		if r <= ' ' || r > '~' {
			return errors.New("this does not look like the code from the sign-in page: it has spaces or unusual characters")
		}
	}
	return nil
}

// checkKey accepts what an agent's key can be: plain visible characters
// without spaces. Its errors never quote the value.
func checkKey(a *Action) error {
	a.Secret = strings.TrimSpace(a.Secret)
	if n := len(a.Secret); n < MinSecret || n > MaxSecret {
		return fmt.Errorf("this does not look like a key: it should have between %d and %d characters", MinSecret, MaxSecret)
	}
	for _, r := range a.Secret {
		if r <= ' ' || r > '~' {
			return errors.New("this does not look like a key: it has spaces or unusual characters")
		}
	}
	return nil
}

// checkSecret accepts what a token can be: plain visible characters without
// spaces. Its errors never quote the value.
func checkSecret(a *Action) error {
	a.Secret = strings.TrimSpace(a.Secret)
	if n := len(a.Secret); n < MinSecret || n > MaxSecret {
		return fmt.Errorf("this does not look like a token: it should have between %d and %d characters", MinSecret, MaxSecret)
	}
	for _, r := range a.Secret {
		if r <= ' ' || r > '~' {
			return errors.New("this does not look like a token: it has spaces or unusual characters")
		}
	}
	if utf8.RuneCountInString(a.ID) > MaxName {
		return errors.New("\"id\" is too long")
	}
	a.Address = strings.TrimSpace(a.Address)
	if len(a.Address) > MaxAddress || strings.ContainsFunc(a.Address, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return errors.New("this does not look like an address")
	}
	return nil
}

// MaxAddress is how long the address of a code host may be.
const MaxAddress = 200

func checkMark(a *Action) error {
	if !marks[a.Mark] {
		return fmt.Errorf("unknown mark %q", a.Mark)
	}
	return nil
}

// ParseSettings validates the settings patch inside a raw action body. It
// is decoded separately because, unlike the rest of an action, unknown keys
// are an error here.
func ParseSettings(body []byte) (*SettingsPatch, error) {
	var raw struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(body, &raw); err != nil || len(raw.Settings) == 0 {
		return nil, errors.New("\"settings\" is missing")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw.Settings)))
	dec.DisallowUnknownFields()
	var p SettingsPatch
	if err := dec.Decode(&p); err != nil {
		if strings.Contains(err.Error(), "unknown field") {
			return nil, errors.New("unknown setting: " + strings.TrimPrefix(err.Error(), "json: unknown field "))
		}
		return nil, errors.New("a setting has the wrong type")
	}
	if p.Theme != nil && !themes[*p.Theme] {
		return nil, fmt.Errorf("unknown theme %q", *p.Theme)
	}
	if p.PingAfterDays != nil && (*p.PingAfterDays < 0 || *p.PingAfterDays > MaxSnoozeDays) {
		return nil, errors.New("\"pingAfterDays\" is out of range")
	}
	if p.Tracker != nil && !trackers[*p.Tracker] {
		return nil, fmt.Errorf("unknown tracker %q", *p.Tracker)
	}
	if err := readsPatch(&p); err != nil {
		return nil, err
	}
	if p.AnswerStyle != nil {
		v := strings.TrimSpace(*p.AnswerStyle)
		if utf8.RuneCountInString(v) > MaxAnswerStyle {
			return nil, fmt.Errorf("how the assistant should talk to you is at most %d characters", MaxAnswerStyle)
		}
		p.AnswerStyle = &v
	}
	if p.MyRules != nil {
		v := strings.TrimSpace(*p.MyRules)
		if utf8.RuneCountInString(v) > MaxMyRules {
			return nil, fmt.Errorf("your rules are at most %d characters", MaxMyRules)
		}
		p.MyRules = &v
	}
	if p.TeamStuckDays != nil && (*p.TeamStuckDays < 0 || *p.TeamStuckDays > MaxTeamStuckDays) {
		return nil, fmt.Errorf("stuck is after 1 to %d days", MaxTeamStuckDays)
	}
	if p.TeamPeople != nil {
		if len(*p.TeamPeople) > MaxTeamPeople {
			return nil, fmt.Errorf("at most %d people in the team view", MaxTeamPeople)
		}
		people := []string{}
		for _, who := range *p.TeamPeople {
			v, err := line(who, MaxName, "a login")
			if err != nil {
				return nil, err
			}
			if v != "" && !slices.Contains(people, v) {
				people = append(people, v)
			}
		}
		p.TeamPeople = &people
	}
	for _, list := range []*[]string{p.DoNotPing, p.Favourites, p.TaskOrder} {
		if list != nil && len(*list) > MaxListEntries {
			return nil, fmt.Errorf("a list has more than %d entries", MaxListEntries)
		}
	}
	return &p, nil
}

// line trims one line the owner wrote and checks its length.
func line(v string, most int, what string) (string, error) {
	v = strings.TrimSpace(v)
	if utf8.RuneCountInString(v) > most || strings.ContainsAny(v, "\n\r\t") {
		return "", fmt.Errorf("%s is one line of at most %d characters", what, most)
	}
	return v, nil
}

// readsPatch checks the settings of what the app reads: the tracker and
// the alert sources.
func readsPatch(p *SettingsPatch) error {
	var err error
	if p.TrackerAbout != nil {
		v := strings.TrimSpace(*p.TrackerAbout)
		if utf8.RuneCountInString(v) > MaxAbout {
			return fmt.Errorf("the tracker in your words is at most %d characters", MaxAbout)
		}
		p.TrackerAbout = &v
	}
	if p.TrackerConnector != nil {
		v, err := line(*p.TrackerConnector, maxConnector, "the connector's name")
		if err != nil {
			return err
		}
		p.TrackerConnector = &v
	}
	if p.TrackerEvery != nil && !slices.Contains(TrackerEvery, *p.TrackerEvery) {
		return errors.New("the tracker is read every 2, 5, 15, 30 or 60 minutes, or only when you ask")
	}
	if sp := p.TrackerStages; sp != nil {
		if !slices.Contains(Trackers, sp.Kind) {
			return fmt.Errorf("unknown tracker %q", sp.Kind)
		}
		if len(sp.Rules) > MaxStageRules {
			return fmt.Errorf("at most %d rules for the stages", MaxStageRules)
		}
		seen := map[string]bool{}
		for i, r := range sp.Rules {
			if r.State, err = line(r.State, 40, "the name of a state"); err != nil {
				return err
			}
			low := strings.ToLower(r.State)
			if r.State == "" || seen[low] {
				return errors.New("each rule names a state of its own")
			}
			if r.Stage < 0 || r.Stage > 5 {
				return errors.New("a stage is 0 to 5")
			}
			seen[low] = true
			sp.Rules[i] = r
		}
	}
	if p.AlertSources == nil {
		return nil
	}
	list := *p.AlertSources
	if len(list) > MaxAlertSources {
		return fmt.Errorf("at most %d places to read errors from", MaxAlertSources)
	}
	for i := range list {
		if list[i], err = alertSource(list[i]); err != nil {
			return err
		}
	}
	return nil
}

// alertSource checks one place errors are read from. Its id is the app's
// to give, so what the page sent is dropped.
func alertSource(s model.AlertSource) (model.AlertSource, error) {
	var err error
	s.ID = ""
	if !alertKinds[s.Kind] {
		return s, fmt.Errorf("unknown kind of error source %q", s.Kind)
	}
	if s.Place, err = line(s.Place, MaxName, "the place"); err != nil {
		return s, err
	}
	if s.Connector, err = line(s.Connector, maxConnector, "the connector's name"); err != nil {
		return s, err
	}
	s.Filter = strings.TrimSpace(s.Filter)
	if utf8.RuneCountInString(s.Filter) > MaxFilter {
		return s, fmt.Errorf("a filter is at most %d characters", MaxFilter)
	}
	s.About = strings.TrimSpace(s.About)
	if utf8.RuneCountInString(s.About) > MaxAbout {
		return s, fmt.Errorf("the source in your words is at most %d characters", MaxAbout)
	}
	if s.Kind != "gcp" {
		s.Filter = ""
	}
	if s.Kind != "other" {
		s.About = ""
	}
	switch s.Kind {
	case "chat":
		if s.Place == "" {
			return s, errors.New("name the channel the alerts are posted in")
		}
	case "sentry":
		s.Place = strings.ToLower(s.Place)
		if !sentryPlace.MatchString(s.Place) {
			return s, errors.New("name the Sentry organization as in its address, or organization/project")
		}
	case "grafana":
		s.Place = strings.TrimRight(strings.ToLower(s.Place), "/")
		if !grafanaPlace.MatchString(s.Place) {
			return s, errors.New("give Grafana's address, starting with https://")
		}
	case "gcp":
		if !gcpProject.MatchString(s.Place) {
			return s, errors.New("give the Google Cloud project's id, such as my-project-123")
		}
	case "other":
		if s.About == "" {
			return s, errors.New("say in your own words where the errors are and how they are read")
		}
	}
	return s, nil
}
