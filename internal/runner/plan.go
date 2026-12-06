// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What keeps an agent from working that only money or waiting fixes. They
// are told apart by the agent's own error text, never by its account.
const (
	// PlanLimit: a usage limit of the plan is reached; it ends at a reset.
	PlanLimit = "limit"
	// PlanEnded: the subscription or plan has ended.
	PlanEnded = "plan"
	// PlanCredit: the credits or balance of the plan are used up.
	PlanCredit = "credit"
	// PlanKey: the API key's account has no credit left.
	PlanKey = "key"
)

// PlanError means the agent's plan keeps it from working: Kind is one of
// the Plan kinds, Until when the limit resets, where the agent said so.
type PlanError struct {
	Kind  string
	Until time.Time
}

func (e *PlanError) Error() string {
	switch e.Kind {
	case PlanLimit:
		if !e.Until.IsZero() {
			return "usage limit until " + e.Until.Local().Format("15:04")
		}
		return "usage limit reached"
	case PlanEnded:
		return "the subscription has ended"
	case PlanCredit:
		return "out of credits"
	default:
		return "the API key has no credit"
	}
}

var (
	limitMarks  = []string{"usage limit", "hit your limit", "limit reached", "limit exceeded", "rate limit", "rate_limit_error", "quota exceeded", "resource_exhausted", "too many requests"}
	keyMarks    = []string{"credit balance is too low", "insufficient_quota", "exceeded your current quota", "check your plan and billing details", "billing_hard_limit"}
	creditMarks = []string{"out of credits", "insufficient credits", "insufficient balance", "no credits left", "credits have run out", "out of extra usage", "balance is too low"}
	endedMarks  = []string{"subscription has expired", "subscription expired", "subscription has ended", "subscription ended", "no active subscription", "plan has expired", "plan has ended", "payment required", "payment_required", "upgrade your plan to continue", "does not include codex", "not included in your plan"}
)

// planTrouble recognises the ways the agents say their plan keeps them
// from working; nil when the text says nothing of it. The limits the run
// read give the reset when the text has none.
func planTrouble(text string, limits []Limit, now time.Time) *PlanError {
	t := strings.ToLower(text)
	has := func(marks []string) bool {
		for _, m := range marks {
			if strings.Contains(t, m) {
				return true
			}
		}
		return false
	}
	switch {
	case t == "":
		return nil
	case has(keyMarks):
		return &PlanError{Kind: PlanKey}
	case has(creditMarks):
		return &PlanError{Kind: PlanCredit}
	case has(endedMarks):
		return &PlanError{Kind: PlanEnded}
	case has(limitMarks) && !strings.Contains(t, "context") && !strings.Contains(t, "too long"):
		until := readReset(text, now)
		if until.IsZero() {
			for _, l := range limits {
				if l.Used >= 100 && l.Resets.After(until) {
					until = l.Resets
				}
			}
		}
		if !until.IsZero() && !until.After(now) {
			until = time.Time{}
		}
		return &PlanError{Kind: PlanLimit, Until: until}
	}
	return nil
}

var (
	resetUnix  = regexp.MustCompile(`\|(\d{10})\b`)
	resetAfter = regexp.MustCompile(`(?i)try again in\s+(?:(\d+)\s*h(?:ours?|rs?)?)?[\s,]*(?:and\s+)?(?:(\d+)\s*m(?:inutes?|ins?)?)?`)
	resetClock = regexp.MustCompile(`(?i)(?:resets|try again at|reset at|available again at)\s+(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)?(?:\s*\(([A-Za-z_]+/[A-Za-z_/]+|UTC)\))?`)
)

// readReset reads when a limit resets from the agent's words: a Unix time
// after a bar ("…limit reached|1760000000"), "try again in 2 hours 5
// minutes", or a clock time ("resets 3pm (Europe/Berlin)", "try again at
// 2:14 PM"), the next one to come.
func readReset(text string, now time.Time) time.Time {
	if m := resetUnix.FindStringSubmatch(text); m != nil {
		sec, _ := strconv.ParseInt(m[1], 10, 64)
		return time.Unix(sec, 0).UTC()
	}
	if m := resetAfter.FindStringSubmatch(text); m != nil && (m[1] != "" || m[2] != "") {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		return now.Add(time.Duration(h)*time.Hour + time.Duration(min)*time.Minute).UTC().Truncate(time.Minute)
	}
	m := resetClock.FindStringSubmatch(text)
	if m == nil {
		return time.Time{}
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	switch strings.ToLower(m[3]) {
	case "pm":
		if h < 12 {
			h += 12
		}
	case "am":
		if h == 12 {
			h = 0
		}
	}
	if h > 23 || min > 59 {
		return time.Time{}
	}
	zone := time.Local
	if m[4] != "" {
		if z, err := time.LoadLocation(m[4]); err == nil {
			zone = z
		}
	}
	at := now.In(zone)
	reset := time.Date(at.Year(), at.Month(), at.Day(), h, min, 0, 0, zone)
	if !reset.After(now) {
		reset = reset.AddDate(0, 0, 1)
	}
	return reset.UTC()
}
