// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package host is what the app needs from a code host, whichever it is:
// the owner's pull requests and the reviews asked of them, and the few
// changes the owner makes there with a click. GitHub and GitLab each answer
// in these words, so the rest of the app does not know which one it talks
// to.
package host

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

// ErrRejected means the code host does not accept the token.
var ErrRejected = errors.New("the code host did not accept this token")

// ErrUnreachable means no answer came, so nothing is known: not about the
// token, and not about whether a change went through.
var ErrUnreachable = errors.New("the code host could not be reached")

// ErrRefused means the code host knows the token and does not let it read
// this.
var ErrRefused = errors.New("the token may not read this")

// ErrNotAllowed means the code host knows the token and does not let it
// change this.
var ErrNotAllowed = errors.New("the token may not change this")

// Refused is the code host's own no to a change, in its words.
type Refused struct{ Reason string }

func (r Refused) Error() string { return "the code host refused: " + r.Reason }

// Account is what a code host says about a token.
type Account struct {
	Login   string
	Expires *time.Time // when the token ends, if it does
}

// Check states.
const (
	CheckOk      = "ok"
	CheckFail    = "fail"
	CheckRunning = "running"
	CheckSkipped = "skipped"
)

// Review states.
const (
	ReviewApproved  = "approved"
	ReviewChanges   = "changes"
	ReviewCommented = "commented"
	// ReviewRequired is a decision only: the branch's rules want a review
	// the pull request does not have yet.
	ReviewRequired = "required"
)

// Holds: what the code host says keeps a pull request from merging when
// the reviews and checks the app reads would let it.
const (
	HoldRights  = "rights"  // the token's account may not merge in this repository
	HoldChecks  = "checks"  // a check the branch's rules require has not passed yet
	HoldBehind  = "behind"  // the branch's rules want it up to date with its base first
	HoldBlocked = "blocked" // the branch's rules block it for another reason
	HoldPending = "pending" // the code host has not worked out yet whether it can merge
)

// MaxText is how much of a description or a comment is kept.
const MaxText = 20_000

// Check is one check or status on a pull request's latest commit.
type Check struct {
	Name   string
	State  string // CheckOk, CheckFail, CheckRunning or CheckSkipped
	Link   string
	Detail string
	// Stale: the check did not run to the end (it was cancelled, or the
	// code host marked it stale), so its state says little.
	Stale bool
}

// Review is the latest review one person gave.
type Review struct {
	Login string
	Bot   bool
	State string // ReviewApproved, ReviewChanges or ReviewCommented
	At    time.Time
	Text  string // the review's summary, where the code host keeps one
	Link  string
}

// Comment is one thing said in a conversation on the code.
type Comment struct {
	Login string
	Bot   bool
	Text  string
	At    time.Time
	Link  string
}

// Commit is one commit of a pull request as the code host keeps it.
type Commit struct {
	Hash   string // shortened
	Title  string
	Author string
	Time   time.Time
	Link   string
}

// MaxHistory is how many of a pull request's latest commits are read.
const MaxHistory = 30

// MaxComments is how many comments of one conversation are read.
const MaxComments = 6

// Asked is one person whose review is asked for and has not come yet.
type Asked struct {
	Login string
	Since time.Time // zero when the code host did not say
}

// Thread is one conversation on the code of a pull request.
type Thread struct {
	ID       string
	Resolved bool
	Outdated bool
	File     string
	Line     int
	Old      bool   // it sits on the old side of the change
	Opener   string // who started it
	Last     string // who spoke last
	Bot      bool   // started or last touched by an automation account
	Text     string // what was said last
	At       time.Time
	Link     string
	// Code is the end of the changes the conversation is on, as the code
	// host shows it above the first comment; empty where it does not say.
	Code string
	// Said is the conversation from its start, MaxComments at most.
	Said []Comment
}

// Pull is one pull request (on GitLab: one merge request) as its code host
// describes it.
type Pull struct {
	Repo          string // owner/name; on GitLab the project's full path
	Number        int
	Title         string
	Body          string
	Link          string
	Author        string
	Draft         bool
	Merged        bool
	Head          string
	Base          string
	HeadCommit    string
	BaseCommit    string // where the change starts; a host that needs it to place a comment fills it
	StartCommit   string // the same, for a host that tells the two apart
	DefaultBranch string
	Conflict      bool
	// Hold is what the code host says keeps it from merging, one of the
	// Hold values; empty when it says nothing does or did not say.
	Hold     string
	Decision string // ReviewApproved, ReviewChanges, ReviewRequired, or empty
	// Ruled: Decision is what the branch's rules say, so an empty one means
	// no rule wants a review. Without it an empty Decision is not known.
	Ruled bool
	CI    string // CheckOk, CheckFail, CheckRunning, or empty for none
	// ChecksHidden: the code host has checks for it and did not let the
	// token read them.
	ChecksHidden bool
	Checks       []Check
	Asked        []Asked
	Reviews      []Review
	Threads      []Thread
	Created      time.Time
	Updated      time.Time
	// Commits are the headlines of its first commits, where the code host
	// gives them with the list.
	Commits []string
	// History is its latest commits, newest first, where the code host
	// gives them; HistoryCount is how many it has in all.
	History      []Commit
	HistoryCount int
	// ForTeam: asked to review only as one of a team, not in person.
	ForTeam bool
}

// Pulls is everything one reading returns.
type Pulls struct {
	Mine   []Pull // open, written by the owner
	Merged []Pull // written by the owner, merged lately
	Asked  []Pull // open, the owner or a team of the owner's is asked to review
	// AskedMissing: the reviews asked of the owner could not be read, though
	// the rest was.
	AskedMissing bool
	// Note says, in the owner's words, what the reading may not have seen
	// and why; empty when nothing is known to be missing.
	Note string
}

// Place is a line of a pull request's changes.
type Place struct {
	File string
	Line int
	Old  bool // the line of the old side
}

// Said is one comment somebody wrote in a review of a repository.
type Said struct {
	Login string
	File  string
	Text  string
	At    time.Time
}

// Remarker is a code host that can tell what people wrote in the reviews of
// one repository lately, newest first. Not every code host is asked yet.
type Remarker interface {
	Remarks(ctx context.Context, token, repo string, limit int) ([]Said, error)
}

// Remark is one comment on a line that goes out with a review.
type Remark struct {
	Place
	Text string
}

// NewReview is the review the owner gives a colleague's pull request.
type NewReview struct {
	Verdict string // ReviewApproved, ReviewChanges or ReviewCommented
	Note    string // words for the author; may be empty
	Remarks []Remark
}

// Client is one code host. Every call carries the owner's token and sends
// it to that host alone; no error a call returns contains the token.
//
// The first three only read. Each of the others is one change the owner
// asked for with a click; a pull request is named by what a reading
// returned, and the change is pinned to the commit that reading saw
// wherever the host can pin it.
type Client interface {
	Whoami(ctx context.Context, token string) (Account, error)
	Pulls(ctx context.Context, token, login string, mergedSince time.Time) (Pulls, error)
	Diff(ctx context.Context, token, repo string, number int) (string, error)

	// Head returns the commit the pull request stands on this moment.
	Head(ctx context.Context, token string, p Pull) (string, error)
	// Reply answers in a conversation on the code.
	Reply(ctx context.Context, token string, p Pull, thread, text string) error
	// Comment starts a conversation on a line.
	Comment(ctx context.Context, token string, p Pull, at Place, text string) error
	// Review posts the owner's review of somebody else's pull request.
	Review(ctx context.Context, token string, p Pull, r NewReview) error
	// Merge merges the pull request the way its repository allows.
	Merge(ctx context.Context, token string, p Pull) error
	// AskReviewers asks these people for a review.
	AskReviewers(ctx context.Context, token string, p Pull, logins []string) error
	// Close posts the reason as the owner's comment on the pull request,
	// then closes it and keeps its branch; it can be reopened on the code
	// host. Nothing is closed when the comment does not go through.
	Close(ctx context.Context, token string, p Pull, reason string) error
	// RerunChecks runs the checks of the pull request's head commit again:
	// what failed or was cancelled, or, when nothing did, the latest runs.
	RerunChecks(ctx context.Context, token string, p Pull) error
}

// Again says whether a check is worth running again: it failed, was
// cancelled or went stale.
func (c Check) Again() bool { return c.State == CheckFail || c.Stale }

// Rerunnable says whether a pull request has checks worth running again.
func (p Pull) Rerunnable() bool {
	if p.Merged {
		return false
	}
	if p.CI == CheckFail {
		return true
	}
	for _, c := range p.Checks {
		if c.Again() {
			return true
		}
	}
	return false
}

// Clip keeps at most max characters and never cuts one in half.
func Clip(text string, max int) string {
	text = strings.ToValidUTF8(text, "")
	if r := []rune(text); len(r) > max {
		return string(r[:max])
	}
	return text
}

// CodeLines is how many lines of code are kept above a comment.
const CodeLines = 4

// CodeAbove keeps the last few lines of the changes a comment is on, the
// line it is on last, as the code host shows them: each line with its mark
// of added, removed or kept.
func CodeAbove(hunk string) string {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(hunk, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(l, "@@") || strings.HasPrefix(l, "\\") {
			continue
		}
		lines = append(lines, Clip(strings.TrimRight(l, " \t"), 200))
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > CodeLines {
		lines = lines[len(lines)-CodeLines:]
	}
	return strings.Join(lines, "\n")
}

// WebLink keeps an address only when it is a plain secure web address.
func WebLink(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(raw) > 2000 {
		return ""
	}
	return raw
}

// Plain turns a code host's words into one short line that is safe to show.
func Plain(text string) string {
	text = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	text = Clip(strings.Join(strings.Fields(text), " "), 300)
	if text == "" {
		return "it gave no reason"
	}
	return text
}

// ValidCommit says whether a text is the name of a commit.
func ValidCommit(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	return strings.Trim(s, "0123456789abcdef") == ""
}

// ShortHash is a commit's hash as a code host gives it, shortened to what
// is shown, or "" when it is not one.
func ShortHash(h string) string {
	if len(h) < 4 || len(h) > 64 {
		return ""
	}
	for _, r := range h {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f') {
			return ""
		}
	}
	return h[:min(len(h), 8)]
}
